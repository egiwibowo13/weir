// Package config loads and validates weir.yaml and environment variables.
//
// Errors never contain configuration values, because any value may come from an
// environment variable that holds a credential.
package config

// Secret is a credential. It is redacted when printed or logged.
type Secret string

// String implements fmt.Stringer.
func (Secret) String() string { return "[redacted]" }

// GoString implements fmt.GoStringer.
func (Secret) GoString() string { return "[redacted]" }

// MarshalText implements encoding.TextMarshaler for JSON logs.
func (Secret) MarshalText() ([]byte, error) { return []byte("[redacted]"), nil }

// Reveal returns the secret value.
func (s Secret) Reveal() string { return string(s) }

// Config is the whole runtime configuration.
type Config struct {
	Server       Server              `yaml:"server"`
	Organization Organization        `yaml:"organization"`
	Privacy      Privacy             `yaml:"privacy"`
	Providers    map[string]Provider `yaml:"providers"`
	Models       map[string]Model    `yaml:"models"`
	Routes       map[string]Route    `yaml:"routes"`
	Policies     Policies            `yaml:"policies"`
	Audit        Audit               `yaml:"audit"`

	// Env holds settings that only come from the environment.
	Env Env `yaml:"-"`
	// set lists the dotted keys present in the file, for example "organization.name".
	set map[string]bool
}

// Has reports whether the file sets the key. Only those keys override values
// changed in the dashboard.
func (c *Config) Has(key string) bool { return c.set[key] }

// Env holds the WEIR_* environment variables.
type Env struct {
	DatabaseURL Secret
	RedisURL    Secret
	MasterKey   Secret // base64, decodes to 32 bytes
	LogLevel    string
}

// Server holds listener settings.
type Server struct {
	DataPlaneAddr string `yaml:"data_plane_addr"`
	AdminAddr     string `yaml:"admin_addr"`
	PublicBaseURL string `yaml:"public_base_url"`
}

// Organization holds organization settings.
type Organization struct {
	Name     string `yaml:"name"`
	Timezone string `yaml:"timezone"`
}

// Privacy holds privacy engine settings.
type Privacy struct {
	DefaultMode   string   `yaml:"default_mode"`
	DetectorPacks []string `yaml:"detector_packs"`
	NER           NER      `yaml:"ner"`
	StandaloneAPI bool     `yaml:"standalone_api"`
}

// NER holds the settings of the NER container.
type NER struct {
	Enabled   bool   `yaml:"enabled"`
	URL       string `yaml:"url"`
	TimeoutMS int    `yaml:"timeout_ms"`
}

// Provider is an upstream model provider.
type Provider struct {
	Kind    string  `yaml:"kind"`
	BaseURL string  `yaml:"base_url"`
	APIKey  Secret  `yaml:"api_key"`
	Posture Posture `yaml:"posture"`
}

// Posture is the declared data policy of a provider.
type Posture struct {
	Location      string `yaml:"location"`
	ZeroRetention string `yaml:"zero_retention"`
	TrainingUse   string `yaml:"training_use"`
	SourceURL     string `yaml:"source_url"`
}

// Model is a model offered by a provider. An empty price means unknown.
type Model struct {
	Provider        string `yaml:"provider"`
	Model           string `yaml:"model"`
	DisplayName     string `yaml:"display_name"`
	MaxClass        string `yaml:"max_class"`
	PriceInPerMTok  string `yaml:"price_in_per_mtok"`
	PriceOutPerMTok string `yaml:"price_out_per_mtok"`
}

// Route maps a client facing name to models.
type Route struct {
	Primary    string `yaml:"primary"`
	Fallback   string `yaml:"fallback"`
	TimeoutMS  *int   `yaml:"timeout_ms"`
	MaxRetries *int   `yaml:"max_retries"`
}

// Policies lists policy files.
type Policies struct {
	Files []string `yaml:"files"`
}

// Audit holds audit settings.
type Audit struct {
	RetentionDays int `yaml:"retention_days"`
}
