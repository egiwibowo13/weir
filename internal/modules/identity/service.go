package identity

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/identity/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
)

const (
	sessionTTL          = 12 * time.Hour
	tokenChars          = 43 // about 256 bits
	minPasswordChars    = 12
	maxPasswordChars    = 128
	maxNameChars        = 100
	maxEmailBytes       = 254
	maxConcurrentHashes = 4 // each argon2id hash uses 19 MiB
	uniqueViolation     = "23505"
)

var (
	errSetupDone   = errors.New("identity: setup is already done")
	errBadToken    = errors.New("identity: wrong setup token")
	errCredentials = errors.New("identity: wrong email or password")
)

type lockedError struct{ retryAfter time.Duration }

func (lockedError) Error() string { return "identity: too many failed sign ins" }

type service struct {
	deps      Deps
	throttle  *throttle
	hashing   chan struct{}
	dummyHash func() string

	mu        sync.Mutex
	setupHash []byte
}

type session struct {
	id    uuid.UUID
	csrf  string
	admin Admin
}

// signIn is a new session and the secret for its cookie.
type signIn struct {
	session
	token   string
	expires time.Time
}

func (s *service) queries() *dbgen.Queries { return dbgen.New(s.deps.DB.Pool) }

func (s *service) record(adminID uuid.UUID, action string) {
	if s.deps.Audit == nil {
		return
	}
	s.deps.Audit.Write(audit.Event{
		Kind: audit.KindAdmin, AdminID: &adminID, Action: action,
		TargetType: "admin", TargetID: adminID.String(),
	})
}

// limitHashing bounds memory used by parallel password hashing.
func (s *service) limitHashing(ctx context.Context) (release func(), err error) {
	select {
	case s.hashing <- struct{}{}:
		return func() { <-s.hashing }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("identity: waiting to hash: %w", ctx.Err())
	}
}

func digest(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// StartSetup implements Service.
func (s *service) StartSetup(ctx context.Context) (string, bool, error) {
	count, err := s.queries().CountAdmins(ctx)
	if err != nil {
		return "", false, fmt.Errorf("identity: count admins: %w", err)
	}
	if count > 0 {
		return "", false, nil
	}
	token := crypto.RandomToken("", tokenChars)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setupHash = digest(token)
	return token, true, nil
}

func (s *service) checkSetupToken(token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.setupHash) > 0 && subtle.ConstantTimeCompare(s.setupHash, digest(token)) == 1
}

// setup creates the owner with the setup token. It works once.
func (s *service) setup(ctx context.Context, token string, in NewAdmin) (signIn, error) {
	count, err := s.queries().CountAdmins(ctx)
	if err != nil {
		return signIn{}, fmt.Errorf("identity: count admins: %w", err)
	}
	if count > 0 {
		return signIn{}, errSetupDone
	}
	if !s.checkSetupToken(token) {
		return signIn{}, errBadToken
	}
	admin, err := s.create(ctx, in, true)
	if err != nil {
		return signIn{}, err
	}
	s.mu.Lock()
	s.setupHash = nil
	s.mu.Unlock()
	s.record(admin.ID, "setup")
	return s.startSession(ctx, admin)
}

// CreateAdmin implements Service.
func (s *service) CreateAdmin(ctx context.Context, in NewAdmin) (Admin, error) {
	admin, err := s.create(ctx, in, false)
	if err != nil {
		return Admin{}, err
	}
	s.record(admin.ID, "admin_created")
	return admin, nil
}

func validEmail(email string) bool {
	address, err := mail.ParseAddress(email)
	return err == nil && address.Address == email && len(email) <= maxEmailBytes
}

func (s *service) create(ctx context.Context, in NewAdmin, onlyFirst bool) (Admin, error) {
	in, err := checkNewAdmin(in)
	if err != nil {
		return Admin{}, err
	}

	release, err := s.limitHashing(ctx)
	if err != nil {
		return Admin{}, err
	}
	hash := crypto.HashPassword(in.Password)
	release()

	id, err := uuid.NewV7()
	if err != nil {
		return Admin{}, fmt.Errorf("identity: new id: %w", err)
	}
	var row dbgen.Admin
	err = s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		var err error
		row, err = insertAdmin(ctx, dbgen.New(tx), id, in, hash, onlyFirst)
		return err
	})
	if err != nil {
		return Admin{}, adminError(err)
	}
	return Admin{ID: row.ID, Email: row.Email, Name: row.Name, IsOwner: row.IsOwner}, nil
}

// checkNewAdmin trims and validates the fields of a new admin.
func checkNewAdmin(in NewAdmin) (NewAdmin, error) {
	in.Email, in.Name = strings.TrimSpace(in.Email), strings.TrimSpace(in.Name)
	invalid := ValidationError{}
	if !validEmail(in.Email) {
		invalid["email"] = "Enter a valid email address"
	}
	if n := utf8.RuneCountInString(in.Name); n == 0 || n > maxNameChars {
		invalid["name"] = "Required, at most 100 characters"
	}
	checkPassword(in.Password, invalid)
	if len(invalid) > 0 {
		return in, invalid
	}
	return in, nil
}

// insertAdmin adds an admin inside a transaction. The first one is the owner.
func insertAdmin(ctx context.Context, q *dbgen.Queries, id uuid.UUID, in NewAdmin, hash string, onlyFirst bool) (dbgen.Admin, error) {
	if err := q.LockAdminCreation(ctx); err != nil {
		return dbgen.Admin{}, err
	}
	count, err := q.CountAdmins(ctx)
	if err != nil {
		return dbgen.Admin{}, err
	}
	if onlyFirst && count > 0 {
		return dbgen.Admin{}, errSetupDone
	}
	return q.CreateAdmin(ctx, dbgen.CreateAdminParams{
		ID: id, Email: in.Email, Name: in.Name, PasswordHash: hash, IsOwner: count == 0,
	})
}

// adminError names the failure of a write that creates an admin.
func adminError(err error) error {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, errSetupDone):
		return err
	case errors.As(err, &pgErr) && pgErr.Code == uniqueViolation:
		return ErrEmailTaken
	default:
		return fmt.Errorf("identity: create admin: %w", err)
	}
}

func checkPassword(password string, invalid ValidationError) {
	if n := utf8.RuneCountInString(password); n < minPasswordChars || n > maxPasswordChars {
		invalid["password"] = "Use 12 to 128 characters"
	}
}

// ResetPassword implements Service.
func (s *service) ResetPassword(ctx context.Context, email, password string) error {
	invalid := ValidationError{}
	checkPassword(password, invalid)
	if len(invalid) > 0 {
		return invalid
	}
	release, err := s.limitHashing(ctx)
	if err != nil {
		return err
	}
	hash := crypto.HashPassword(password)
	release()

	var adminID uuid.UUID
	err = s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		admin, err := q.GetAdminByEmail(ctx, strings.TrimSpace(email))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		adminID = admin.ID
		if err := q.SetAdminPassword(ctx, dbgen.SetAdminPasswordParams{ID: admin.ID, PasswordHash: hash}); err != nil {
			return err
		}
		return q.DeleteSessionsByAdmin(ctx, admin.ID)
	})
	if errors.Is(err, ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("identity: reset password: %w", err)
	}
	s.record(adminID, "password_reset")
	return nil
}

// login checks the password. Attempts are counted before the check, so parallel
// guesses cannot pass the limit, and unknown emails are treated like known ones.
func (s *service) login(ctx context.Context, email, password string) (signIn, error) {
	email = strings.TrimSpace(email)
	if email == "" || len(email) > maxEmailBytes || len(password) > maxPasswordChars*utf8.UTFMax {
		return signIn{}, errCredentials
	}
	if retryAfter, locked := s.throttle.attempt(ctx, email); locked {
		return signIn{}, lockedError{retryAfter}
	}

	row, err := s.queries().GetAdminByEmail(ctx, email)
	found := err == nil && row.DisabledAt == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return signIn{}, fmt.Errorf("identity: find admin: %w", err)
	}

	release, err := s.limitHashing(ctx)
	if err != nil {
		return signIn{}, err
	}
	defer release()
	hash := s.dummyHash()
	if found {
		hash = row.PasswordHash
	}
	ok, err := crypto.VerifyPassword(password, hash)
	if err != nil {
		return signIn{}, fmt.Errorf("identity: verify password: %w", err)
	}
	if !ok || !found {
		return signIn{}, errCredentials
	}

	s.throttle.reset(ctx, email)
	now := s.deps.Clock.Now()
	if err := s.queries().TouchAdminLogin(ctx, dbgen.TouchAdminLoginParams{ID: row.ID, LastLoginAt: &now}); err != nil {
		return signIn{}, fmt.Errorf("identity: record login: %w", err)
	}
	s.record(row.ID, "login")
	return s.startSession(ctx, Admin{ID: row.ID, Email: row.Email, Name: row.Name, IsOwner: row.IsOwner})
}

func (s *service) startSession(ctx context.Context, admin Admin) (signIn, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return signIn{}, fmt.Errorf("identity: new id: %w", err)
	}
	out := signIn{
		session: session{id: id, csrf: crypto.RandomToken("", tokenChars), admin: admin},
		token:   crypto.RandomToken("", tokenChars),
		expires: s.deps.Clock.Now().Add(sessionTTL),
	}
	err = s.queries().CreateSession(ctx, dbgen.CreateSessionParams{
		ID: id, AdminID: admin.ID, TokenHash: digest(out.token), CsrfToken: out.csrf, ExpiresAt: out.expires,
	})
	if err != nil {
		return signIn{}, fmt.Errorf("identity: create session: %w", err)
	}
	return out, nil
}

// lookup returns the session of a cookie value, or ok false when there is none
// or it has expired.
func (s *service) lookup(ctx context.Context, token string) (session, bool, error) {
	row, err := s.queries().GetSessionByTokenHash(ctx, dbgen.GetSessionByTokenHashParams{
		TokenHash: digest(token), Now: s.deps.Clock.Now(),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return session{}, false, nil
	}
	if err != nil {
		return session{}, false, fmt.Errorf("identity: find session: %w", err)
	}
	return session{id: row.ID, csrf: row.CsrfToken, admin: Admin{
		ID: row.AdminID, Email: row.Email, Name: row.Name, IsOwner: row.IsOwner,
	}}, true, nil
}

func (s *service) logout(ctx context.Context, current session) error {
	if err := s.queries().DeleteSession(ctx, current.id); err != nil {
		return fmt.Errorf("identity: delete session: %w", err)
	}
	s.record(current.admin.ID, "logout")
	return nil
}
