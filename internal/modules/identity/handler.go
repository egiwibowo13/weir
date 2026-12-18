package identity

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"

	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

const (
	sessionCookie = "weir_session"
	csrfHeader    = "X-CSRF-Token"
)

// sessionResponse is returned by setup, login and me. The dashboard sends
// csrf_token back in the X-CSRF-Token header.
type sessionResponse struct {
	Admin
	CSRFToken string `json:"csrf_token"`
}

func (s *service) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	count, err := s.queries().CountAdmins(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]bool{"needs_setup": count == 0})
}

func (s *service) handleSetup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SetupToken string `json:"setup_token"`
		Email      string `json:"email"`
		Name       string `json:"name"`
		Password   string `json:"password"`
	}
	if apiErr := httpx.DecodeJSON(w, r, &body); apiErr != nil {
		apierror.WriteAdmin(w, apiErr)
		return
	}
	in, err := s.setup(r.Context(), body.SetupToken, NewAdmin{Email: body.Email, Name: body.Name, Password: body.Password})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeSignIn(w, r, http.StatusCreated, in)
}

func (s *service) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if apiErr := httpx.DecodeJSON(w, r, &body); apiErr != nil {
		apierror.WriteAdmin(w, apiErr)
		return
	}
	in, err := s.login(r.Context(), body.Email, body.Password)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeSignIn(w, r, http.StatusOK, in)
}

func (s *service) handleLogout(w http.ResponseWriter, r *http.Request) {
	current, _ := r.Context().Value(sessionKey{}).(session)
	if err := s.logout(r.Context(), current); err != nil {
		s.fail(w, r, err)
		return
	}
	cookie := newCookie(r, "")
	cookie.MaxAge = -1
	http.SetCookie(w, cookie)
	w.WriteHeader(http.StatusNoContent)
}

func (s *service) handleMe(w http.ResponseWriter, r *http.Request) {
	current, _ := r.Context().Value(sessionKey{}).(session)
	httpx.JSON(w, http.StatusOK, sessionResponse{Admin: current.admin, CSRFToken: current.csrf})
}

func newCookie(r *http.Request, value string) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // Secure depends on how the dashboard is reached (plan 7.3)
		Name: sessionCookie, Value: value, Path: "/",
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	}
}

func (s *service) writeSignIn(w http.ResponseWriter, r *http.Request, status int, in signIn) {
	cookie := newCookie(r, in.token)
	cookie.Expires = in.expires
	http.SetCookie(w, cookie)
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, status, sessionResponse{Admin: in.admin, CSRFToken: in.csrf})
}

// RequireAdmin implements Service.
func (s *service) RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		unauthorized := &apierror.Error{Status: http.StatusUnauthorized, Code: "unauthorized", Message: "Sign in to continue"}
		cookie, err := r.Cookie(sessionCookie)
		if err != nil || cookie.Value == "" {
			apierror.WriteAdmin(w, unauthorized)
			return
		}
		current, ok, err := s.lookup(r.Context(), cookie.Value)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if !ok {
			apierror.WriteAdmin(w, unauthorized)
			return
		}
		safe := r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions
		if !safe && subtle.ConstantTimeCompare([]byte(r.Header.Get(csrfHeader)), []byte(current.csrf)) != 1 {
			apierror.WriteAdmin(w, &apierror.Error{Status: http.StatusForbidden, Code: "invalid_csrf_token", Message: "Reload the page and try again"})
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionKey{}, current)))
	})
}

// fail maps an error to the admin format. Unknown errors are logged and hidden.
func (s *service) fail(w http.ResponseWriter, r *http.Request, err error) {
	var invalid ValidationError
	var locked lockedError
	out := &apierror.Error{}
	switch {
	case errors.As(err, &invalid):
		out.Status, out.Code, out.Message, out.Fields = http.StatusBadRequest, "validation_failed", "Check the fields", invalid
	case errors.As(err, &locked):
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(locked.retryAfter.Seconds()))))
		out.Status, out.Code, out.Message = http.StatusTooManyRequests, "login_locked", "Too many failed sign ins. Try again later"
	case errors.Is(err, errCredentials):
		out.Status, out.Code, out.Message = http.StatusUnauthorized, "invalid_credentials", "Wrong email or password"
	case errors.Is(err, errBadToken):
		out.Status, out.Code, out.Message = http.StatusForbidden, "invalid_setup_token", "Wrong setup token"
	case errors.Is(err, errSetupDone):
		out.Status, out.Code, out.Message = http.StatusConflict, "setup_done", "Setup is already done"
	case errors.Is(err, ErrEmailTaken):
		out.Status, out.Code, out.Message = http.StatusConflict, "email_taken", "An admin with this email already exists"
	case errors.Is(err, errInviteGone):
		out.Status, out.Code, out.Message = http.StatusNotFound, "invite_not_found", "This invite link is not valid. Ask for a new one"
	case errors.Is(err, errInviteExpired):
		out.Status, out.Code, out.Message = http.StatusGone, "invite_expired", "This invite link has expired. Ask for a new one"
	case errors.Is(err, errAccountMissing):
		out.Status, out.Code, out.Message = http.StatusNotFound, "not_found", "Not found"
	case errors.Is(err, errRemoveSelf):
		out.Status, out.Code, out.Message = http.StatusConflict, "cannot_remove_self", "You cannot remove yourself"
	case errors.Is(err, errRemoveOwner):
		out.Status, out.Code, out.Message = http.StatusConflict, "cannot_remove_owner", "The owner cannot be removed"
	case errors.Is(err, errRemoveLast):
		out.Status, out.Code, out.Message = http.StatusConflict, "last_admin", "The last admin cannot be removed"
	default:
		s.deps.Logger.ErrorContext(r.Context(), "admin request failed",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.String("error", err.Error()))
		out.Status, out.Code, out.Message = http.StatusInternalServerError, "internal_error", "Internal error"
	}
	apierror.WriteAdmin(w, out)
}
