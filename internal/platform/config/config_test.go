package config

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const secretValue = "sk-test-SENSITIVE-value"

func environ(t *testing.T, yamlText string, override map[string]string) LookupFunc {
	t.Helper()
	path := filepath.Join(t.TempDir(), "weir.yaml")
	if err := os.WriteFile(path, []byte(yamlText), 0o600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{
		"WEIR_CONFIG":       path,
		"WEIR_DATABASE_URL": "postgres://u:p@db/weir",
		"WEIR_REDIS_URL":    "redis://redis:6379/0",
		"WEIR_MASTER_KEY":   base64.StdEncoding.EncodeToString(make([]byte, 32)),
		"API_KEY":           secretValue,
		"TIMEOUT":           "1500",
	}
	for k, v := range override {
		env[k] = v
	}
	return func(name string) (string, bool) {
		v, ok := env[name]
		return v, ok
	}
}

const valid = `
server: { public_base_url: "https://weir.example.com" }
organization: { name: "Acme", timezone: "Asia/Jakarta" }
privacy:
  default_mode: strict
  ner: { timeout_ms: 500 }
# ${NOT_SET_IN_A_COMMENT}
providers:
  openai:
    kind: openai
    api_key: ${API_KEY}
  local:
    kind: ollama
    base_url: "http://ollama:11434"
    posture: { location: "Local", zero_retention: local_only, training_use: no }
models:
  big: { provider: openai, model: "m1", price_in_per_mtok: "3.00", max_class: confidential }
  small: { provider: local, model: "m2" }
routes:
  chat: { primary: big, fallback: small, max_retries: 0 }
  timed:
    primary: small
    timeout_ms: ${TIMEOUT}
`

func TestLoadValid(t *testing.T) {
	cfg, err := Load(environ(t, valid, nil))
	if err != nil {
		t.Fatal(err)
	}
	checks := []struct {
		name      string
		got, want any
	}{
		{"api key substituted", cfg.Providers["openai"].APIKey.Reveal(), secretValue},
		{"data plane default", cfg.Server.DataPlaneAddr, ":8080"},
		{"ner stays enabled", cfg.Privacy.NER.Enabled, true},
		{"ner url default", cfg.Privacy.NER.URL, "http://ner:8000"},
		{"ner timeout", cfg.Privacy.NER.TimeoutMS, 500},
		{"posture default", cfg.Providers["openai"].Posture.ZeroRetention, "not_set"},
		{"max class default", cfg.Models["small"].MaxClass, "internal"},
		{"display name default", cfg.Models["small"].DisplayName, "small"},
		{"explicit zero retries", *cfg.Routes["chat"].MaxRetries, 0},
		{"timeout default", *cfg.Routes["chat"].TimeoutMS, 30000},
		{"timeout from env", *cfg.Routes["timed"].TimeoutMS, 1500},
		{"retention default", cfg.Audit.RetentionDays, 365},
		{"log level default", cfg.Env.LogLevel, "info"},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, c.got, c.want)
		}
	}

	out, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	printed := string(out) + fmt.Sprintf("%v %+v %#v", cfg, *cfg, cfg.Providers)
	for _, s := range []string{secretValue, "u:p@db", cfg.Env.MasterKey.Reveal()} {
		if strings.Contains(printed, s) {
			t.Error("printed config contains a secret")
		}
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		env  map[string]string
		want []string
	}{
		{"missing env", "providers: {a: {kind: openai, api_key: \"${NOPE}\"}}", nil,
			[]string{"environment variable NOPE is not set"}},
		{"empty env", "organization: {name: \"${EMPTY}\"}", map[string]string{"EMPTY": ""},
			[]string{"environment variable EMPTY is not set"}},
		{"unknown field", "server:\n  port: 1\n", nil, []string{"line 2: field port not found"}},
		{"unknown section", "nope: 1", nil, []string{"field nope not found"}},
		{"syntax", "server: [", nil, []string{"yaml:"}},
		{"secret in number field", "audit: {retention_days: \"${API_KEY}\"}", nil, []string{"cannot unmarshal"}},
		{"secret in unquoted number field", "audit:\n  retention_days: ${API_KEY}", nil, []string{"cannot unmarshal"}},
		{"secret in enum field", "privacy:\n  default_mode: ${API_KEY}", nil, []string{"privacy.default_mode"}},
		{"bad references", `
models: { m: { provider: ghost, model: x } }
routes: { r: { primary: ghost, fallback: ghost2 } }`, nil,
			[]string{"models.m.provider", "routes.r.primary", "routes.r.fallback"}},
		{"bad values", `
server: { admin_addr: ":8080" }
organization: { timezone: "Mars/Base" }
privacy: { detector_packs: [ghost], ner: { url: "nope", timeout_ms: 0 } }
providers: { p: { kind: ollama, posture: { zero_retention: maybe, training_use: perhaps } } }
models: { m: { provider: p, max_class: secret, price_in_per_mtok: "-1", price_out_per_mtok: "0.0000001" } }
routes: { r: { primary: m, timeout_ms: 0, max_retries: -1 } }
audit: { retention_days: 0 }`, nil,
			[]string{"server.admin_addr", "organization.timezone", "privacy.detector_packs", "privacy.ner.url",
				"privacy.ner.timeout_ms", "providers.p.base_url", "posture.zero_retention", "posture.training_use",
				"models.m.model", "models.m.max_class", "price_in_per_mtok", "price_out_per_mtok",
				"routes.r.timeout_ms", "routes.r.max_retries", "audit.retention_days"}},
		{"required env", "", map[string]string{"WEIR_DATABASE_URL": "", "WEIR_REDIS_URL": "", "WEIR_MASTER_KEY": ""},
			[]string{"WEIR_DATABASE_URL", "WEIR_REDIS_URL", "WEIR_MASTER_KEY"}},
		{"bad env", "", map[string]string{
			"WEIR_REDIS_URL": "http://x", "WEIR_MASTER_KEY": base64.StdEncoding.EncodeToString([]byte("short")), "WEIR_LOG_LEVEL": "loud"},
			[]string{"WEIR_REDIS_URL", "WEIR_MASTER_KEY", "WEIR_LOG_LEVEL"}},
		{"missing explicit file", "", map[string]string{"WEIR_CONFIG": "/nonexistent/weir.yaml"}, []string{"read config"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Load(environ(t, tt.yaml, tt.env))
			if err == nil || cfg != nil {
				t.Fatal("expected an error")
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %q", err, want)
				}
			}
			// yaml shortens quoted values, so check the prefix too.
			if strings.Contains(err.Error(), secretValue[:7]) {
				t.Error("error message leaks a value")
			}
		})
	}
}

func TestLoadWithoutDefaultFile(t *testing.T) {
	t.Chdir(t.TempDir())
	base := environ(t, "", nil)
	cfg, err := Load(func(name string) (string, bool) {
		if name == "WEIR_CONFIG" {
			return "", false
		}
		return base(name)
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Privacy.DefaultMode != "balanced" {
		t.Errorf("mode = %q", cfg.Privacy.DefaultMode)
	}
}

func TestPolicyFilesAndKeys(t *testing.T) {
	lookup := environ(t, "organization: { name: Acme }\npolicies: { files: [\"./p.yaml\"] }\n", nil)
	if _, err := Load(lookup); err == nil || !strings.Contains(err.Error(), "policies.files[0]") {
		t.Fatalf("missing policy file: %v", err)
	}
	path, _ := lookup("WEIR_CONFIG")
	policy := filepath.Join(filepath.Dir(path), "p.yaml")
	if err := os.WriteFile(policy, []byte("policy_set: default"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(lookup)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Policies.Files[0] != policy {
		t.Errorf("path = %q, want %q", cfg.Policies.Files[0], policy)
	}
	if !cfg.Has("organization.name") || cfg.Has("organization.timezone") || cfg.Has("audit.retention_days") {
		t.Error("wrong set of keys")
	}
}
