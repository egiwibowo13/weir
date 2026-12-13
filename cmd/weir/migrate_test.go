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
		if code := run([]string{"migrate", step.action}, env, &out, &errOut); code != 0 {
			t.Fatalf("%s: code %d: %s", step.action, code, errOut.String())
		}
		if !strings.Contains(out.String(), step.want) {
			t.Errorf("%s: output %q, want %q", step.action, out.String(), step.want)
		}
	}
}
