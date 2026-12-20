package apps

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/egiwibowo13/weir/internal/modules/apps/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/cache"
)

const (
	cacheTTL      = 30 * time.Second
	touchInterval = time.Minute
	publishWait   = time.Second
)

var keyFormat = regexp.MustCompile(`^wr_(live|test)_[0-9A-Za-z]{32}$`)

// entry is a cached, valid key.
type entry struct {
	principal Principal
	expiresAt *time.Time // of the key
	loadedAt  time.Time
}

// Verify implements Service. Valid keys are cached for 30 seconds. Unknown keys
// are not cached, so guessing cannot grow memory.
func (s *service) Verify(ctx context.Context, key string) (Principal, error) {
	if !keyFormat.MatchString(key) {
		return Principal{}, ErrInvalidKey
	}
	hash := sha256.Sum256([]byte(key))
	now := s.deps.Clock.Now()

	s.mu.Lock()
	cached, ok := s.entries[hash]
	generation := s.generation
	s.mu.Unlock()

	if !ok || now.Sub(cached.loadedAt) >= cacheTTL {
		loaded, err := s.load(ctx, hash[:], now)
		if err != nil {
			if errors.Is(err, ErrInvalidKey) {
				s.mu.Lock()
				delete(s.entries, hash)
				s.mu.Unlock()
			}
			return Principal{}, err
		}
		cached = loaded
		s.mu.Lock()
		// Do not cache a row that may have been read before a revocation.
		if s.generation == generation {
			s.entries[hash] = cached
		}
		s.mu.Unlock()
	}
	if cached.expiresAt != nil && !cached.expiresAt.After(now) {
		return Principal{}, ErrInvalidKey
	}
	s.touch(ctx, cached.principal.APIKeyID, now)
	return cached.principal, nil
}

func (s *service) load(ctx context.Context, hash []byte, now time.Time) (entry, error) {
	row, err := s.queries().GetKeyForAuth(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return entry{}, ErrInvalidKey
	}
	if err != nil {
		return entry{}, fmt.Errorf("apps: find key: %w", err)
	}
	secret, err := s.deps.Crypto.Decrypt(row.Application.TokenSecretEnc)
	if err != nil {
		return entry{}, fmt.Errorf("apps: token secret: %w", err)
	}
	app, key := row.Application, row.ApiKey
	modelIDs, err := s.queries().ListApplicationModelIDs(ctx, app.ID)
	if err != nil {
		return entry{}, fmt.Errorf("apps: list models: %w", err)
	}
	return entry{
		principal: Principal{
			ApplicationID: app.ID, ProjectID: app.ProjectID, APIKeyID: key.ID, Application: app.Name,
			Mode: string(app.Mode), DefaultRouteID: app.DefaultRouteID, ModelIDs: modelIDs, AppRPMLimit: app.RpmLimit,
			AppTPMLimit: app.TpmLimit, KeyRPMLimit: key.RpmLimit, TokenSecret: secret,
		},
		expiresAt: key.ExpiresAt, loadedAt: now,
	}, nil
}

// touch records the last use at most once a minute. A failure only affects the
// "last used" column, so it does not fail the request.
func (s *service) touch(ctx context.Context, keyID uuid.UUID, now time.Time) {
	s.mu.Lock()
	due := now.Sub(s.touched[keyID]) >= touchInterval
	if due {
		s.touched[keyID] = now
	}
	s.mu.Unlock()
	if !due {
		return
	}
	if err := s.queries().TouchAPIKey(ctx, dbgen.TouchAPIKeyParams{ID: keyID, Now: now}); err != nil {
		s.deps.Logger.WarnContext(ctx, "cannot record key use", slog.String("error", err.Error()))
	}
}

func (s *service) forget(keyIDs map[uuid.UUID]bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.generation++
	for hash, e := range s.entries {
		if keyIDs[e.principal.APIKeyID] {
			delete(s.entries, hash)
		}
	}
}

// invalidate drops keys here and tells the other instances. The key_revoked
// event only means "drop it from the cache": a key that is still valid is simply
// loaded again. If Redis is down the cache expires within 30 seconds.
func (s *service) invalidate(ctx context.Context, keyIDs ...uuid.UUID) {
	ids := map[uuid.UUID]bool{}
	for _, id := range keyIDs {
		ids[id] = true
	}
	s.forget(ids)
	if s.deps.Cache == nil {
		return
	}
	// The change is committed, so publish even if the client has gone.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), publishWait)
	defer cancel()
	for id := range ids {
		if err := s.deps.Cache.Publish(ctx, cache.Event{Type: cache.EventKeyRevoked, ID: id.String()}); err != nil {
			s.deps.Logger.WarnContext(ctx, "cannot publish key change", slog.String("error", err.Error()))
			return
		}
	}
}

// Listen implements Service.
func (s *service) Listen(ctx context.Context) {
	s.deps.Cache.Listen(ctx, func(event cache.Event) {
		if event.Type != cache.EventKeyRevoked {
			return
		}
		if id, err := uuid.Parse(event.ID); err == nil {
			s.forget(map[uuid.UUID]bool{id: true})
		}
	})
}

// Authenticate implements Service.
func (s *service) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, key, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		err := ErrInvalidKey
		var principal Principal
		if strings.EqualFold(scheme, "Bearer") {
			principal, err = s.Verify(r.Context(), strings.TrimSpace(key))
		}
		switch {
		case errors.Is(err, ErrInvalidKey):
			apierror.WriteOpenAI(w, &apierror.Error{
				Status: http.StatusUnauthorized, Code: "invalid_api_key",
				Type: "invalid_request_error", Message: "Invalid API key",
			})
		case err != nil:
			s.deps.Logger.ErrorContext(r.Context(), "key check failed", slog.String("error", err.Error()))
			apierror.WriteOpenAI(w, &apierror.Error{
				Status: http.StatusInternalServerError, Code: "internal_error",
				Type: "weir_error", Message: "Internal error",
			})
		default:
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, principal)))
		}
	})
}
