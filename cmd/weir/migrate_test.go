package main

import (
	"strings"
	"testing"

	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

func TestMigrateCommand(t *testing.T) {
	database := dbtest.Start(t)
	url := database.Pool.Config().ConnString()
	env := func(name string) (string, bool) { return url, name == "WEIR_DATABASE_URL" }

	for _, step := range []struct{ action, want string }{
		{"status", "pending  0001_init.sql"},
		{"up", "Applied 3 migration(s)"},
		{"up", "Applied 0 migration(s)"},
		{"status", "applied  0001_init.sql"},
	} {
		var out, errOut strings.Builder
		if code := run([]string{"migrate", step.action}, env, strings.NewReader(""), &out, &errOut); code != 0 {
			t.Fatalf("%s: code %d: %s", step.action, code, errOut.String())
		}
		if !strings.Contains(out.String(), step.want) {
			t.Errorf("%s: output %q, want %q", step.action, out.String(), step.want)
		}
	}
}

func TestAdminCommand(t *testing.T) {
	database := dbtest.Start(t)
	url := database.Pool.Config().ConnString()
	env := func(name string) (string, bool) { return url, name == "WEIR_DATABASE_URL" }
	if _, err := database.MigrateUp(t.Context()); err != nil {
		t.Fatal(err)
	}

	const password = "a-long-sample-password"
	create := []string{"admin", "create", "--email", "a@example.com", "--name", "A"}
	reset := []string{"admin", "reset", "--email", "a@example.com"}
	for _, step := range []struct {
		args  []string
		input string
		code  int
		want  string
	}{
		{create, "short\n", 1, "password"},
		{create, password + "\n", 0, "Admin created"},
		{create, password + "\n", 1, "already exists"},
		{reset, password + "2\n", 0, "Password changed"},
		{[]string{"admin", "reset", "--email", "b@example.com"}, password, 1, "no admin"},
	} {
		var out, errOut strings.Builder
		code := run(step.args, env, strings.NewReader(step.input), &out, &errOut)
		output := out.String() + errOut.String()
		if code != step.code || !strings.Contains(output, step.want) {
			t.Errorf("%v: code %d, output %q", step.args, code, output)
		}
		if strings.Contains(output, password) {
			t.Error("password printed")
		}
	}
}

func TestVerifyAuditCommand(t *testing.T) {
	database := dbtest.Start(t)
	url := database.Pool.Config().ConnString()
	env := func(name string) (string, bool) { return url, name == "WEIR_DATABASE_URL" }
	if _, err := database.MigrateUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	command := func(input string, args ...string) (int, string) {
		var out, errOut strings.Builder
		code := run(args, env, strings.NewReader(input), &out, &errOut)
		return code, out.String() + errOut.String()
	}
	// Accounts managed from the command line are audited too.
	if code, out := command("a-long-sample-password\n", "admin", "create", "--email", "a@example.com", "--name", "A"); code != 0 {
		t.Fatal(out)
	}
	if code, out := command("", "verify-audit"); code != 0 || !strings.Contains(out, "Audit chain OK (1 events)") {
		t.Errorf("%d %q", code, out)
	}
	if _, err := database.Pool.Exec(t.Context(), `update audit_events set action = 'login'`); err != nil {
		t.Fatal(err)
	}
	if code, out := command("", "verify-audit"); code != 1 || !strings.Contains(out, "broken at event 1") {
		t.Errorf("%d %q", code, out)
	}
}
