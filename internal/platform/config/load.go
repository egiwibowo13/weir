package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

const defaultPath = "./weir.yaml"

// LookupFunc returns the value of an environment variable.
type LookupFunc func(name string) (string, bool)

// Errors is the list of problems found in the configuration.
type Errors []string

// Error implements error.
func (e Errors) Error() string { return strings.Join(e, "\n") }

var (
	envRef   = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)
	quotedIn = regexp.MustCompile("(?s)`.*`")
)

// Load reads the file named by WEIR_CONFIG (default ./weir.yaml), substitutes
// ${VAR} references, applies defaults and validates the result. A missing
// default file is allowed because every section is optional. Problems are
// returned as Errors.
func Load(lookup LookupFunc) (*Config, error) {
	var errs Errors
	path, explicit := lookup("WEIR_CONFIG")
	if !explicit || path == "" {
		path, explicit = defaultPath, false
	}

	data, err := os.ReadFile(path)
	if err != nil && (explicit || !errors.Is(err, fs.ErrNotExist)) {
		return nil, Errors{fmt.Sprintf("read config: %v", err)}
	}

	cfg := defaults()
	errs = append(errs, parse(data, lookup, cfg)...)
	if len(errs) == 0 {
		cfg.applyEntryDefaults()
		errs = append(errs, cfg.validate()...)
		errs = append(errs, cfg.resolvePolicyFiles(filepath.Dir(path))...)
	}
	errs = append(errs, loadEnv(lookup, &cfg.Env)...)
	if len(errs) > 0 {
		return nil, errs
	}
	return cfg, nil
}

func defaults() *Config {
	return &Config{
		Server:       Server{DataPlaneAddr: ":8080", AdminAddr: ":8081"},
		Organization: Organization{Name: "Weir", Timezone: "UTC"},
		Privacy: Privacy{
			DefaultMode:   "balanced",
			DetectorPacks: []string{"global", "indonesia", "secrets"},
			NER:           NER{Enabled: true, URL: "http://ner:8000", TimeoutMS: 300},
		},
		Audit: Audit{RetentionDays: 365},
	}
}

func parse(data []byte, lookup LookupFunc, cfg *Config) Errors {
	// First pass on the raw file: reject unknown fields with correct line numbers.
	strict := yaml.NewDecoder(bytes.NewReader(data))
	strict.KnownFields(true)
	if err := strict.Decode(&Config{}); err != nil && !errors.Is(err, io.EOF) {
		var typeErr *yaml.TypeError
		if !errors.As(err, &typeErr) {
			return Errors{sanitize(err.Error())}
		}
		var unknown Errors
		for _, msg := range typeErr.Errors {
			// Type mismatches are judged after substitution.
			if !strings.Contains(msg, "cannot unmarshal") {
				unknown = append(unknown, sanitize(msg))
			}
		}
		if len(unknown) > 0 {
			return unknown
		}
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return Errors{sanitize(err.Error())}
	}
	if doc.Kind == 0 {
		return nil
	}
	var missing []string
	expand(&doc, lookup, &missing)
	if len(missing) > 0 {
		slices.Sort(missing)
		var errs Errors
		for _, name := range slices.Compact(missing) {
			errs = append(errs, "environment variable "+name+" is not set")
		}
		return errs
	}
	cfg.set = map[string]bool{}
	recordKeys(doc.Content[0], "", cfg.set)
	if err := doc.Decode(cfg); err != nil {
		var typeErr *yaml.TypeError
		if !errors.As(err, &typeErr) {
			return Errors{sanitize(err.Error())}
		}
		var errs Errors
		for _, msg := range typeErr.Errors {
			errs = append(errs, sanitize(msg))
		}
		return errs
	}
	return nil
}

func recordKeys(n *yaml.Node, prefix string, set map[string]bool) {
	if n.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key := prefix + n.Content[i].Value
		set[key] = true
		recordKeys(n.Content[i+1], key+".", set)
	}
}

// resolvePolicyFiles makes policy paths relative to the directory of weir.yaml
// and checks that each one is a readable file.
func (c *Config) resolvePolicyFiles(dir string) Errors {
	var errs Errors
	for i, file := range c.Policies.Files {
		if !filepath.IsAbs(file) {
			file = filepath.Join(dir, file)
		}
		c.Policies.Files[i] = file
		if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() {
			errs = append(errs, fmt.Sprintf("policies.files[%d]: cannot read the file", i))
		}
	}
	return errs
}

// sanitize removes the value that yaml quotes in its error messages.
func sanitize(msg string) string { return quotedIn.ReplaceAllString(msg, "value") }

// expand substitutes ${VAR} in scalar values. Keys and comments stay as written,
// and a substituted value can never add YAML structure.
func expand(n *yaml.Node, lookup LookupFunc, missing *[]string) {
	switch n.Kind {
	case yaml.ScalarNode:
		if !envRef.MatchString(n.Value) {
			return
		}
		n.Value = envRef.ReplaceAllStringFunc(n.Value, func(ref string) string {
			name := envRef.FindStringSubmatch(ref)[1]
			v, ok := lookup(name)
			if !ok || v == "" {
				*missing = append(*missing, name)
			}
			return v
		})
		if n.Style == 0 {
			n.Tag = "" // let an unquoted value resolve as number or bool
		}
	case yaml.MappingNode:
		for i := 1; i < len(n.Content); i += 2 {
			expand(n.Content[i], lookup, missing)
		}
	default:
		for _, c := range n.Content {
			expand(c, lookup, missing)
		}
	}
}

func (c *Config) applyEntryDefaults() {
	for name, p := range c.Providers {
		if p.Posture.ZeroRetention == "" {
			p.Posture.ZeroRetention = "not_set"
		}
		if p.Posture.TrainingUse == "" {
			p.Posture.TrainingUse = "unknown"
		}
		c.Providers[name] = p
	}
	for name, m := range c.Models {
		if m.DisplayName == "" {
			m.DisplayName = name
		}
		if m.MaxClass == "" {
			m.MaxClass = "internal"
		}
		c.Models[name] = m
	}
	for name, r := range c.Routes {
		if r.TimeoutMS == nil {
			timeout := 30000
			r.TimeoutMS = &timeout
		}
		if r.MaxRetries == nil {
			retries := 2
			r.MaxRetries = &retries
		}
		c.Routes[name] = r
	}
}
