package config

import (
	"encoding/base64"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // timezone validation must work in minimal images

	"github.com/shopspring/decimal"
)

const (
	masterKeyBytes = 32
	maxTimeoutMS   = 3_600_000
	maxRetries     = 10
)

var (
	privacyModes   = []string{"monitor", "balanced", "strict"}
	dataClasses    = []string{"public", "internal", "confidential", "restricted"}
	providerKinds  = []string{"openai", "anthropic", "ollama", "openai_compatible"}
	zeroRetentions = []string{"not_set", "enabled", "not_available", "local_only"}
	triStates      = []string{"yes", "no", "unknown"}
	detectorPacks  = []string{"global", "indonesia", "secrets"}
	logLevels      = []string{"debug", "info", "warn", "error"}
	// maxPrice is the first value that does not fit numeric(12,6).
	maxPrice = decimal.New(1, 6)
)

type checker struct{ errs Errors }

func (c *checker) add(ok bool, field, problem string) {
	if !ok {
		c.errs = append(c.errs, field+": "+problem)
	}
}

func (c *checker) oneOf(value string, allowed []string, field string) {
	c.add(slices.Contains(allowed, value), field, "must be one of "+strings.Join(allowed, ", "))
}

func (c *checker) httpURL(value, field string) {
	u, err := url.Parse(value)
	c.add(err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "",
		field, "must be an http or https URL")
}

func (c *checker) price(value, field string) {
	if value == "" {
		return
	}
	d, err := decimal.NewFromString(value)
	c.add(err == nil && !d.IsNegative() && d.LessThan(maxPrice) && d.Equal(d.Truncate(6)),
		field, "must be a decimal from 0 to below 1000000 with at most 6 decimal places")
}

// validate reports every problem, in a stable order.
func (cfg *Config) validate() Errors {
	c := &checker{}

	c.add(cfg.Server.DataPlaneAddr != "", "server.data_plane_addr", "must not be empty")
	c.add(cfg.Server.AdminAddr != "", "server.admin_addr", "must not be empty")
	c.add(cfg.Server.DataPlaneAddr != cfg.Server.AdminAddr, "server.admin_addr", "must differ from data_plane_addr")
	if cfg.Server.PublicBaseURL != "" {
		c.httpURL(cfg.Server.PublicBaseURL, "server.public_base_url")
	}

	c.add(cfg.Organization.Name != "", "organization.name", "must not be empty")
	_, err := time.LoadLocation(cfg.Organization.Timezone)
	c.add(err == nil, "organization.timezone", "must be an IANA timezone")

	c.oneOf(cfg.Privacy.DefaultMode, privacyModes, "privacy.default_mode")
	for _, pack := range cfg.Privacy.DetectorPacks {
		c.oneOf(pack, detectorPacks, "privacy.detector_packs")
	}
	if cfg.Privacy.NER.Enabled {
		c.httpURL(cfg.Privacy.NER.URL, "privacy.ner.url")
		c.add(cfg.Privacy.NER.TimeoutMS > 0, "privacy.ner.timeout_ms", "must be greater than 0")
	}

	for _, name := range slices.Sorted(maps.Keys(cfg.Providers)) {
		p, f := cfg.Providers[name], "providers."+name
		c.oneOf(p.Kind, providerKinds, f+".kind")
		if p.Kind == "ollama" || p.Kind == "openai_compatible" {
			c.add(p.BaseURL != "", f+".base_url", "is required for this kind")
		}
		if p.BaseURL != "" {
			c.httpURL(p.BaseURL, f+".base_url")
		}
		c.oneOf(p.Posture.ZeroRetention, zeroRetentions, f+".posture.zero_retention")
		c.oneOf(p.Posture.TrainingUse, triStates, f+".posture.training_use")
	}

	for _, name := range slices.Sorted(maps.Keys(cfg.Models)) {
		m, f := cfg.Models[name], "models."+name
		_, ok := cfg.Providers[m.Provider]
		c.add(ok, f+".provider", "refers to an unknown provider")
		c.add(m.Model != "", f+".model", "is required")
		c.oneOf(m.MaxClass, dataClasses, f+".max_class")
		c.price(m.PriceInPerMTok, f+".price_in_per_mtok")
		c.price(m.PriceOutPerMTok, f+".price_out_per_mtok")
	}

	for _, name := range slices.Sorted(maps.Keys(cfg.Routes)) {
		r, f := cfg.Routes[name], "routes."+name
		_, ok := cfg.Models[r.Primary]
		c.add(ok, f+".primary", "refers to an unknown model")
		if r.Fallback != "" {
			_, ok = cfg.Models[r.Fallback]
			c.add(ok, f+".fallback", "refers to an unknown model")
		}
		c.add(*r.TimeoutMS > 0 && *r.TimeoutMS <= maxTimeoutMS, f+".timeout_ms", "must be from 1 to 3600000")
		c.add(*r.MaxRetries >= 0 && *r.MaxRetries <= maxRetries, f+".max_retries", "must be from 0 to 10")
	}

	c.add(cfg.Audit.RetentionDays > 0, "audit.retention_days", "must be greater than 0")
	return c.errs
}

func loadEnv(lookup LookupFunc, env *Env) Errors {
	c := &checker{}
	get := func(name string) string {
		v, _ := lookup(name)
		return v
	}
	required := func(name string) string {
		v := get(name)
		c.add(v != "", name, "is required")
		return v
	}

	env.DatabaseURL = Secret(required("WEIR_DATABASE_URL"))

	if v := required("WEIR_REDIS_URL"); v != "" {
		u, err := url.Parse(v)
		c.add(err == nil && (u.Scheme == "redis" || u.Scheme == "rediss"),
			"WEIR_REDIS_URL", "must start with redis:// or rediss://")
		env.RedisURL = Secret(v)
	}

	if v := required("WEIR_MASTER_KEY"); v != "" {
		key, err := base64.StdEncoding.DecodeString(v)
		c.add(err == nil && len(key) == masterKeyBytes, "WEIR_MASTER_KEY", "must be 32 bytes in base64")
		env.MasterKey = Secret(v)
	}

	env.LogLevel = get("WEIR_LOG_LEVEL")
	if env.LogLevel == "" {
		env.LogLevel = "info"
	}
	c.oneOf(env.LogLevel, logLevels, "WEIR_LOG_LEVEL")
	return c.errs
}
