package main

import (
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	env := func(name string) (string, bool) {
		v, ok := map[string]string{
			"WEIR_DATABASE_URL": "postgres://db/weir",
			"WEIR_REDIS_URL":    "redis://redis:6379/0",
			"WEIR_MASTER_KEY":   "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		}[name]
		return v, ok
	}
	tests := []struct {
		name string
		args []string
		code int
		out  string
	}{
		{"version", []string{"version"}, 0, "weir dev\n"},
		{"no args", nil, 2, ""},
		{"unknown", []string{"nope"}, 2, ""},
		{"verify without a database", []string{"verify-audit"}, 1, ""},
		{"admin without action", []string{"admin"}, 2, ""},
		{"admin without email", []string{"admin", "reset"}, 2, ""},
		{"migrate without action", []string{"migrate"}, 2, ""},
		{"migrate unknown action", []string{"migrate", "down"}, 2, ""},
		{"check config", []string{"serve", "--check-config"}, 0, "Config OK\n"},
		{"serve bad flag", []string{"serve", "--nope"}, 2, ""},
		{"serve bad mode", []string{"serve", "--mode=gateway"}, 2, ""},
		{"check config in privacy mode", []string{"serve", "--mode=privacy", "--check-config"}, 0, "Config OK\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut strings.Builder
			if code := run(tt.args, env, strings.NewReader(""), &out, &errOut); code != tt.code {
				t.Errorf("code = %d, want %d", code, tt.code)
			}
			if out.String() != tt.out {
				t.Errorf("stdout = %q, want %q", out.String(), tt.out)
			}
		})
	}
}
