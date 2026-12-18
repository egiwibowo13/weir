package settings

// The settings API. Values that weir.yaml sets are read only here (plan 5.2).
// A change applies at once: the hooks reload what depends on it, here and on
// the other instances.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/identity"
	"github.com/egiwibowo13/weir/internal/modules/settings/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/cache"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

const (
	maxNameChars  = 200
	maxRetention  = 36500
	reloadTimeout = 30 * time.Second
)

var (
	modes = []string{"monitor", "balanced", "strict"}
	packs = []string{"global", "indonesia", "secrets"}
)

var errManaged = errors.New("settings: set in weir.yaml")

// validationError lists invalid fields without their values.
type validationError map[string]string

func (validationError) Error() string { return "settings: invalid fields" }

type settingsView struct {
	Name          string   `json:"name"`
	Timezone      string   `json:"timezone"`
	DefaultMode   string   `json:"default_mode"`
	DetectorPacks []string `json:"detector_packs"`
	NEREnabled    bool     `json:"ner_enabled"`
	RetentionDays int      `json:"retention_days"`
	ManagedByFile []string `json:"managed_by_file"`
}

type settingsPatch struct {
	Name          *string  `json:"name"`
	Timezone      *string  `json:"timezone"`
	DefaultMode   *string  `json:"default_mode"`
	DetectorPacks []string `json:"detector_packs"`
	NEREnabled    *bool    `json:"ner_enabled"`
	RetentionDays *int     `json:"retention_days"`
}

// changed lists the keys the patch sets, in the order of the API.
func (p settingsPatch) changed() []string {
	var keys []string
	for _, f := range []struct {
		key string
		set bool
	}{
		{"name", p.Name != nil}, {"timezone", p.Timezone != nil}, {"default_mode", p.DefaultMode != nil},
		{"detector_packs", p.DetectorPacks != nil}, {"ner_enabled", p.NEREnabled != nil}, {"retention_days", p.RetentionDays != nil},
	} {
		if f.set {
			keys = append(keys, f.key)
		}
	}
	return keys
}

func (p settingsPatch) validate() validationError {
	invalid := validationError{}
	if p.Name != nil {
		if n := strings.TrimSpace(*p.Name); n == "" || utf8.RuneCountInString(n) > maxNameChars {
			invalid["name"] = "Enter a name of up to 200 characters"
		}
	}
	if p.Timezone != nil {
		if _, err := time.LoadLocation(*p.Timezone); err != nil || *p.Timezone == "" || *p.Timezone == "Local" {
			invalid["timezone"] = "Use an IANA timezone such as Asia/Jakarta"
		}
	}
	if p.DefaultMode != nil && !slices.Contains(modes, *p.DefaultMode) {
		invalid["default_mode"] = "Use monitor, balanced or strict"
	}
	for _, pack := range p.DetectorPacks {
		if !slices.Contains(packs, pack) {
			invalid["detector_packs"] = "Use global, indonesia or secrets"
		}
	}
	if p.RetentionDays != nil && (*p.RetentionDays < 0 || *p.RetentionDays > maxRetention) {
		invalid["retention_days"] = "Enter 0 to keep everything, or a number of days"
	}
	return invalid
}

func (s *service) view(ctx context.Context) (settingsView, error) {
	org, err := dbgen.New(s.deps.DB.Pool).GetOrganization(ctx)
	if err != nil {
		return settingsView{}, fmt.Errorf("settings: read organization: %w", err)
	}
	return s.viewOf(org)
}

func (s *service) viewOf(org dbgen.Organization) (settingsView, error) {
	var stored storedSettings
	if err := json.Unmarshal(org.Settings, &stored); err != nil {
		return settingsView{}, fmt.Errorf("settings: decode settings: %w", err)
	}
	managed := []string{}
	if m := s.managed.Load(); m != nil {
		managed = slices.Clone(*m)
	}
	if stored.DetectorPacks == nil {
		stored.DetectorPacks = []string{}
	}
	return settingsView{
		Name: org.Name, Timezone: org.Timezone, DefaultMode: stored.DefaultMode, DetectorPacks: stored.DetectorPacks,
		NEREnabled: stored.NEREnabled, RetentionDays: stored.RetentionDays, ManagedByFile: managed,
	}, nil
}

func (s *service) patch(ctx context.Context, in settingsPatch) (settingsView, error) {
	keys := in.changed()
	if m := s.managed.Load(); m != nil {
		for _, k := range keys {
			if slices.Contains(*m, k) {
				return settingsView{}, errManaged
			}
		}
	}
	if invalid := in.validate(); len(invalid) > 0 {
		return settingsView{}, invalid
	}

	var out settingsView
	err := s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		if err := q.LockSettings(ctx); err != nil {
			return err
		}
		org, err := q.GetOrganization(ctx)
		if err != nil {
			return err
		}
		stored := map[string]any{}
		if err := json.Unmarshal(org.Settings, &stored); err != nil {
			return fmt.Errorf("decode settings: %w", err)
		}
		update := dbgen.UpdateOrganizationParams{ID: org.ID, Name: org.Name, Timezone: org.Timezone}
		if in.Name != nil {
			update.Name = strings.TrimSpace(*in.Name)
		}
		if in.Timezone != nil {
			update.Timezone = *in.Timezone
		}
		if in.DefaultMode != nil {
			stored["default_mode"] = *in.DefaultMode
			projects, err := q.ListProjects(ctx)
			if err != nil {
				return err
			}
			if len(projects) > 0 {
				mode := dbgen.PrivacyMode(*in.DefaultMode)
				if err := q.SetProjectMode(ctx, dbgen.SetProjectModeParams{ID: projects[0].ID, DefaultMode: mode}); err != nil {
					return err
				}
			}
		}
		if in.DetectorPacks != nil {
			stored["detector_packs"] = slices.Compact(slices.Sorted(slices.Values(in.DetectorPacks)))
		}
		if in.NEREnabled != nil {
			stored["ner_enabled"] = *in.NEREnabled
		}
		if in.RetentionDays != nil {
			stored["retention_days"] = *in.RetentionDays
		}
		if update.Settings, err = json.Marshal(stored); err != nil {
			return fmt.Errorf("encode settings: %w", err)
		}
		if err := q.UpdateOrganization(ctx, update); err != nil {
			return err
		}
		org.Name, org.Timezone, org.Settings = update.Name, update.Timezone, update.Settings
		out, err = s.viewOf(org)
		return err
	})
	if err != nil {
		return settingsView{}, err
	}
	s.record(ctx, keys)
	s.changed(ctx)
	return out, nil
}

// record writes the audit event. It holds the keys that changed, never values.
func (s *service) record(ctx context.Context, keys []string) {
	if s.deps.Audit == nil {
		return
	}
	ev := audit.Event{Kind: audit.KindAdmin, Action: "settings_update", TargetType: "settings", Details: map[string]any{"keys": keys}}
	if admin, ok := identity.AdminFrom(ctx); ok {
		ev.AdminID = &admin.ID
	}
	s.deps.Audit.Write(ev)
}

func (s *service) onChange(fn func(context.Context)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hooks = append(s.hooks, fn)
}

// runHooks reloads what depends on the settings. It does not end with the request.
func (s *service) runHooks(ctx context.Context) {
	s.mu.Lock()
	hooks := slices.Clone(s.hooks)
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), reloadTimeout)
	defer cancel()
	for _, h := range hooks {
		h(ctx)
	}
}

// changed applies a change here, and has the other instances do the same.
func (s *service) changed(ctx context.Context) {
	if s.deps.Cache != nil {
		err := s.deps.Cache.Publish(ctx, cache.Event{Type: cache.EventSettingsChanged, ID: s.instance})
		if err != nil {
			s.deps.Logger.WarnContext(ctx, "settings change was not sent to the other instances", slog.String("error", err.Error()))
		}
	}
	// The packs also refresh on a timer, so a slow reload is not waited for.
	go s.runHooks(ctx)
}

func (s *service) listen(ctx context.Context) {
	if s.deps.Cache == nil {
		return
	}
	s.deps.Cache.Listen(ctx, func(event cache.Event) {
		if event.Type == cache.EventSettingsChanged && event.ID != s.instance {
			go s.runHooks(ctx)
		}
	})
}

func (s *service) fail(w http.ResponseWriter, r *http.Request, err error) {
	var invalid validationError
	out := &apierror.Error{}
	switch {
	case errors.As(err, &invalid):
		out.Status, out.Code, out.Message, out.Fields = http.StatusBadRequest, "validation_failed", "Check the fields", invalid
	case errors.Is(err, errManaged):
		out.Status, out.Code, out.Message = http.StatusConflict, "managed_by_file", "Set in weir.yaml. Change the file to edit it"
	default:
		s.deps.Logger.ErrorContext(r.Context(), "admin request failed",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.String("error", err.Error()))
		out.Status, out.Code, out.Message = http.StatusInternalServerError, "internal_error", "Internal error"
	}
	apierror.WriteAdmin(w, out)
}

func (s *service) routes(r chi.Router) {
	r.Get("/settings", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.view(r.Context())
		if err != nil {
			s.fail(w, r, err)
			return
		}
		httpx.JSON(w, http.StatusOK, v)
	})
	r.Patch("/settings", func(w http.ResponseWriter, r *http.Request) {
		var in settingsPatch
		if apiErr := httpx.DecodeJSON(w, r, &in); apiErr != nil {
			apierror.WriteAdmin(w, apiErr)
			return
		}
		v, err := s.patch(r.Context(), in)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		httpx.JSON(w, http.StatusOK, v)
	})
}
