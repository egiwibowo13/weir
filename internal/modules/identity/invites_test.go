package identity

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

func TestInvitesAndAdmins(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	clk := &fakeClock{now: time.Now().UTC()}
	audited := &recorder{}
	var logs strings.Builder
	m := New(Deps{DB: database, Clock: clk, Audit: audited, Logger: slog.New(slog.NewTextHandler(&logs, nil))})
	h := router(m)

	token, _, err := m.Service().StartSetup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cookie, csrf := signedIn(t, do(h, request{method: "POST", path: "/setup", body: setupBody(token, "owner@example.com", password)}))
	owner := func(method, path, body string) *httptest.ResponseRecorder {
		return do(h, request{method: method, path: path, body: body, cookie: cookie.Value, csrf: csrf})
	}
	invite := func(email string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"email": email})
		return owner("POST", "/admins/invites", string(body))
	}
	accept := func(token, name, pass string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"name": name, "password": pass})
		return do(h, request{method: "POST", path: "/admins/invites/" + token + "/accept", body: string(body)})
	}

	// Who may call what.
	expect(t, do(h, request{method: "GET", path: "/admins"}), 401, "unauthorized")
	expect(t, do(h, request{method: "POST", path: "/admins/invites", body: `{"email":"a@example.com"}`, cookie: cookie.Value}), 403, "invalid_csrf_token")
	expect(t, invite("not an email"), 400, `"email"`)
	expect(t, invite("owner@example.com"), 409, "email_taken")

	// The link has the form <base>/invite/<token>, and only the hash is stored.
	rec := invite("andi@example.com")
	expect(t, rec, 201, `"invite_url"`)
	var created struct {
		ID        string `json:"id"`
		InviteURL string `json:"invite_url"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	prefix := "http://example.com/invite/"
	if !strings.HasPrefix(created.InviteURL, prefix) {
		t.Fatalf("invite_url %q does not start with %q", created.InviteURL, prefix)
	}
	inviteToken := strings.TrimPrefix(created.InviteURL, prefix)
	if len(inviteToken) != tokenChars {
		t.Errorf("token length %d", len(inviteToken))
	}
	var stored int
	if err := database.Pool.QueryRow(ctx, `select count(*) from admin_invites where token_hash = $1`, digest(inviteToken)).Scan(&stored); err != nil || stored != 1 {
		t.Errorf("hash stored: %d %v", stored, err)
	}

	list := owner("GET", "/admins", "")
	expect(t, list, 200, `"status":"invited"`)
	expect(t, list, 200, `"status":"active"`)
	expect(t, list, 200, `"next_cursor":null`)
	if strings.Contains(list.Body.String(), inviteToken) {
		t.Error("the list shows the token")
	}

	// A bad password leaves the invite usable.
	expect(t, accept(inviteToken, "Andi", "short"), 400, `"password"`)
	expect(t, accept("unknown-token", "Andi", password), 404, "invite_not_found")
	rec = accept(inviteToken, "Andi", password)
	expect(t, rec, 201, `"email":"andi@example.com"`)
	andi, andiCSRF := signedIn(t, rec)
	expect(t, accept(inviteToken, "Andi", password), 404, "invite_not_found")
	expect(t, login(h, "andi@example.com", password), 200, `"is_owner":false`)

	// Invites expire and can be cancelled.
	rec = invite("sari@example.com")
	expect(t, rec, 201, "invite_url")
	var second struct {
		ID        string `json:"id"`
		InviteURL string `json:"invite_url"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &second)
	clk.advance(inviteTTL + time.Minute)
	expect(t, accept(strings.TrimPrefix(second.InviteURL, prefix), "Sari", password), 410, "invite_expired")
	clk.advance(-inviteTTL)

	rec = invite("budi@example.com")
	var third struct {
		ID        string `json:"id"`
		InviteURL string `json:"invite_url"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &third)
	expect(t, owner("DELETE", "/admins/invites/"+third.ID, ""), 204, "")
	expect(t, owner("DELETE", "/admins/invites/"+third.ID, ""), 404, "not_found")
	expect(t, accept(strings.TrimPrefix(third.InviteURL, prefix), "Budi", password), 404, "invite_not_found")
	expect(t, owner("DELETE", "/admins/invites/not-a-uuid", ""), 400, "invalid_id")

	// Removing admins.
	var admins struct {
		Data []struct {
			ID      string `json:"id"`
			Email   string `json:"email"`
			IsOwner bool   `json:"is_owner"`
		} `json:"data"`
	}
	if err := json.Unmarshal(owner("GET", "/admins", "").Body.Bytes(), &admins); err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, a := range admins.Data {
		ids[a.Email] = a.ID
	}
	expect(t, owner("DELETE", "/admins/"+ids["owner@example.com"], ""), 409, "cannot_remove_self")
	expect(t, do(h, request{method: "DELETE", path: "/admins/" + ids["owner@example.com"], cookie: andi.Value, csrf: andiCSRF}), 409, "cannot_remove_owner")
	expect(t, owner("DELETE", "/admins/00000000-0000-0000-0000-000000000000", ""), 404, "not_found")
	expect(t, owner("DELETE", "/admins/"+ids["andi@example.com"], ""), 204, "")
	expect(t, do(h, request{method: "GET", path: "/auth/me", cookie: andi.Value}), 401, "unauthorized")
	expect(t, login(h, "andi@example.com", password), 401, "invalid_credentials")
	expect(t, owner("DELETE", "/admins/"+ids["andi@example.com"], ""), 404, "not_found")
	if strings.Contains(owner("GET", "/admins", "").Body.String(), "andi@example.com") {
		t.Error("a removed admin is still listed")
	}

	for _, want := range []string{"admin_invited", "admin_invite_accepted", "admin_invite_cancelled", "admin_removed"} {
		found := false
		for _, action := range audited.actions {
			found = found || action == want
		}
		if !found {
			t.Errorf("no audit event %q in %v", want, audited.actions)
		}
	}
	if strings.Contains(logs.String(), inviteToken) {
		t.Error("a log holds an invite token")
	}
}

func TestInviteURLUsesBaseURL(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	m := New(Deps{DB: database, BaseURL: "https://weir.example.org/"})
	h := router(m)
	token, _, _ := m.Service().StartSetup(ctx)
	cookie, csrf := signedIn(t, do(h, request{method: "POST", path: "/setup", body: setupBody(token, "owner@example.com", password)}))
	rec := do(h, request{method: "POST", path: "/admins/invites", body: `{"email":"x@example.com"}`, cookie: cookie.Value, csrf: csrf})
	var out struct {
		InviteURL string `json:"invite_url"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if !strings.HasPrefix(out.InviteURL, "https://weir.example.org/invite/") || strings.Contains(out.InviteURL, "//invite") {
		t.Errorf("invite_url %q", out.InviteURL)
	}
}
