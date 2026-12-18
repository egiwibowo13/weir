package identity

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/identity/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

const (
	inviteTTL  = 7 * 24 * time.Hour
	invitePath = "/invite/"
)

// Errors of admin management, mapped by fail.
var (
	errInviteGone     = errors.New("identity: invite is unknown, used or cancelled")
	errInviteExpired  = errors.New("identity: invite has expired")
	errRemoveSelf     = errors.New("identity: an admin cannot remove themselves")
	errRemoveOwner    = errors.New("identity: the owner cannot be removed")
	errRemoveLast     = errors.New("identity: the last admin cannot be removed")
	errAccountMissing = errors.New("identity: no such admin or invite")
)

// account is an admin or a pending invite, as listed by GET /admins.
type account struct {
	ID          *uuid.UUID `json:"id,omitempty"`
	InviteID    *uuid.UUID `json:"invite_id,omitempty"`
	Email       string     `json:"email"`
	Name        *string    `json:"name"`
	IsOwner     bool       `json:"is_owner"`
	Status      string     `json:"status"`
	AdminSince  *time.Time `json:"admin_since"`
	LastLoginAt *time.Time `json:"last_login_at"`
	InvitedAt   *time.Time `json:"invited_at"`
}

type invite struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	ExpiresAt time.Time `json:"expires_at"`
	InviteURL string    `json:"invite_url"`
}

func (s *service) recordTarget(actor uuid.UUID, action, targetType string, target uuid.UUID) {
	if s.deps.Audit == nil {
		return
	}
	s.deps.Audit.Write(audit.Event{
		Kind: audit.KindAdmin, AdminID: &actor, Action: action,
		TargetType: targetType, TargetID: target.String(),
	})
}

// accounts lists the active admins, then the pending invites.
func (s *service) accounts(ctx context.Context) ([]account, error) {
	q := s.queries()
	admins, err := q.ListActiveAdmins(ctx)
	if err != nil {
		return nil, fmt.Errorf("identity: list admins: %w", err)
	}
	invites, err := q.ListPendingInvites(ctx, s.deps.Clock.Now())
	if err != nil {
		return nil, fmt.Errorf("identity: list invites: %w", err)
	}
	out := make([]account, 0, len(admins)+len(invites))
	for _, a := range admins {
		out = append(out, account{
			ID: &a.ID, Email: a.Email, Name: &a.Name, IsOwner: a.IsOwner, Status: "active",
			AdminSince: &a.CreatedAt, LastLoginAt: a.LastLoginAt,
		})
	}
	for _, i := range invites {
		out = append(out, account{InviteID: &i.ID, Email: i.Email, Status: "invited", InvitedAt: &i.CreatedAt})
	}
	return out, nil
}

// invite creates a one time invite. The token only leaves here, inside the URL.
func (s *service) invite(ctx context.Context, by Admin, email, baseURL string) (invite, error) {
	email = strings.TrimSpace(email)
	if !validEmail(email) {
		return invite{}, ValidationError{"email": "Enter a valid email address"}
	}
	q := s.queries()
	if _, err := q.GetAdminByEmail(ctx, email); err == nil {
		return invite{}, ErrEmailTaken
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return invite{}, fmt.Errorf("identity: find admin: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return invite{}, fmt.Errorf("identity: new id: %w", err)
	}
	token := crypto.RandomToken("", tokenChars)
	expires := s.deps.Clock.Now().Add(inviteTTL)
	if err := q.CreateInvite(ctx, dbgen.CreateInviteParams{
		ID: id, Email: email, TokenHash: digest(token), InvitedBy: by.ID, ExpiresAt: expires,
	}); err != nil {
		return invite{}, fmt.Errorf("identity: create invite: %w", err)
	}
	s.recordTarget(by.ID, "admin_invited", "admin_invite", id)
	return invite{ID: id, Email: email, ExpiresAt: expires, InviteURL: strings.TrimRight(baseURL, "/") + invitePath + token}, nil
}

func (s *service) cancelInvite(ctx context.Context, by Admin, id uuid.UUID) error {
	now := s.deps.Clock.Now()
	n, err := s.queries().CancelInvite(ctx, dbgen.CancelInviteParams{ID: id, Now: &now})
	if err != nil {
		return fmt.Errorf("identity: cancel invite: %w", err)
	}
	if n == 0 {
		return errAccountMissing
	}
	s.recordTarget(by.ID, "admin_invite_cancelled", "admin_invite", id)
	return nil
}

// removeAdmin disables an admin and signs them out. Their past work stays
// attributed to them.
func (s *service) removeAdmin(ctx context.Context, by Admin, id uuid.UUID) error {
	if id == by.ID {
		return errRemoveSelf
	}
	err := s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		if err := q.LockAdminCreation(ctx); err != nil {
			return err
		}
		target, err := q.GetAdmin(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && target.DisabledAt != nil {
			return errAccountMissing
		}
		if err != nil {
			return err
		}
		if target.IsOwner {
			return errRemoveOwner
		}
		active, err := q.CountActiveAdmins(ctx)
		if err != nil {
			return err
		}
		if active <= 1 {
			return errRemoveLast
		}
		now := s.deps.Clock.Now()
		if _, err := q.DisableAdmin(ctx, dbgen.DisableAdminParams{ID: id, Now: &now}); err != nil {
			return err
		}
		return q.DeleteSessionsByAdmin(ctx, id)
	})
	switch {
	case errors.Is(err, errAccountMissing), errors.Is(err, errRemoveOwner), errors.Is(err, errRemoveLast):
		return err
	case err != nil:
		return fmt.Errorf("identity: remove admin: %w", err)
	}
	s.recordTarget(by.ID, "admin_removed", "admin", id)
	return nil
}

// acceptInvite turns an invite into an admin. The token works once.
func (s *service) acceptInvite(ctx context.Context, token string, in NewAdmin) (signIn, error) {
	if token == "" || len(token) > 200 {
		return signIn{}, errInviteGone
	}
	// The email comes from the invite, not from the caller.
	in.Email = "invited@invalid.example"
	in, err := checkNewAdmin(in)
	if err != nil {
		return signIn{}, err
	}
	release, err := s.limitHashing(ctx)
	if err != nil {
		return signIn{}, err
	}
	hash := crypto.HashPassword(in.Password)
	release()

	id, err := uuid.NewV7()
	if err != nil {
		return signIn{}, fmt.Errorf("identity: new id: %w", err)
	}
	var row dbgen.Admin
	var invitedBy uuid.UUID
	err = s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		found, err := q.GetInviteByTokenHash(ctx, digest(token))
		if errors.Is(err, pgx.ErrNoRows) {
			return errInviteGone
		}
		if err != nil {
			return err
		}
		now := s.deps.Clock.Now()
		if found.AcceptedAt != nil || found.CancelledAt != nil {
			return errInviteGone
		}
		if !found.ExpiresAt.After(now) {
			return errInviteExpired
		}
		invitedBy = found.InvitedBy
		in.Email = found.Email
		if err := q.AcceptInvite(ctx, dbgen.AcceptInviteParams{ID: found.ID, Now: &now}); err != nil {
			return err
		}
		row, err = insertAdmin(ctx, q, id, in, hash, false)
		return err
	})
	switch {
	case errors.Is(err, errInviteGone), errors.Is(err, errInviteExpired):
		return signIn{}, err
	case err != nil:
		return signIn{}, adminError(err)
	}
	s.recordTarget(invitedBy, "admin_invite_accepted", "admin", row.ID)
	return s.startSession(ctx, Admin{ID: row.ID, Email: row.Email, Name: row.Name, IsOwner: row.IsOwner})
}

// baseURL is where the dashboard is reached, for invite links.
func (s *service) baseURL(r *http.Request) string {
	if s.deps.BaseURL != "" {
		return s.deps.BaseURL
	}
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func (s *service) handleListAdmins(w http.ResponseWriter, r *http.Request) {
	list, err := s.accounts(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": list, "next_cursor": nil})
}

func (s *service) handleInvite(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email string `json:"email"`
	}
	if apiErr := httpx.DecodeJSON(w, r, &body); apiErr != nil {
		apierror.WriteAdmin(w, apiErr)
		return
	}
	current, _ := AdminFrom(r.Context())
	out, err := s.invite(r.Context(), current, body.Email, s.baseURL(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusCreated, out)
}

func (s *service) handleCancelInvite(w http.ResponseWriter, r *http.Request) {
	s.handleByID(w, r, s.cancelInvite)
}

func (s *service) handleRemoveAdmin(w http.ResponseWriter, r *http.Request) {
	s.handleByID(w, r, s.removeAdmin)
}

func (s *service) handleByID(w http.ResponseWriter, r *http.Request, do func(context.Context, Admin, uuid.UUID) error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		apierror.WriteAdmin(w, &apierror.Error{Status: http.StatusBadRequest, Code: "invalid_id", Message: "The ID is not valid"})
		return
	}
	current, _ := AdminFrom(r.Context())
	if err := do(r.Context(), current, id); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *service) handleAcceptInvite(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if apiErr := httpx.DecodeJSON(w, r, &body); apiErr != nil {
		apierror.WriteAdmin(w, apiErr)
		return
	}
	in, err := s.acceptInvite(r.Context(), chi.URLParam(r, "token"), NewAdmin{Name: body.Name, Password: body.Password})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeSignIn(w, r, http.StatusCreated, in)
}
