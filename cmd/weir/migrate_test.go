package main

import (
	"strings"
	"testing"

	"github.com/weirhq/weir/internal/platform/db/dbtest"
)

func TestMigrateCommand(t *testing.T) {
	database := dbtest.Start(t)
	url := database.Pool.Config().ConnString()
	env := func(name string) (string, bool) { return url, name == "WEIR_DATABASE_URL" }

	for _, step := range []struct{ action, want string }{
		{"status", "pending  0001_init.sql"},
		{"up", "Applied 2 migration(s)"},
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
