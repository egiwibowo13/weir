package policy

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Error implements error.
func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Problems))
	for i, p := range e.Problems {
		parts[i] = fmt.Sprintf("policy %d: %s: %s", p.Policy, p.Field, p.Message)
	}
	return "policy: " + strings.Join(parts, "; ")
}

type document struct {
	PolicySet string `yaml:"policy_set"`
	Policies  []rule `yaml:"policies"`
}

type rule struct {
	Name        string    `yaml:"name" json:"name"`
	Description string    `yaml:"description" json:"-"`
	When        condition `yaml:"when" json:"when"`
	Then        outcome   `yaml:"then" json:"then"`
}

type condition struct {
	Direction        string   `yaml:"direction" json:"direction,omitempty"`
	Detection        []string `yaml:"detection" json:"detection,omitempty"`
	DataClass        []string `yaml:"data_class" json:"data_class,omitempty"`
	ProviderKind     []string `yaml:"provider_kind" json:"provider_kind,omitempty"`
	Provider         []string `yaml:"provider" json:"provider,omitempty"`
	ProviderPosture  *posture `yaml:"provider_posture" json:"provider_posture,omitempty"`
	ApplicationNames []string `yaml:"application" json:"application,omitempty"`
}

type posture struct {
	ZeroRetention []string `yaml:"zero_retention" json:"zero_retention,omitempty"`
	TrainingUse   []string `yaml:"training_use" json:"training_use,omitempty"`
}

type outcome struct {
	Action  string `yaml:"action" json:"action"`
	Target  string `yaml:"target" json:"target,omitempty"`
	Message string `yaml:"message" json:"message,omitempty"`
}

var (
	ruleName = regexp.MustCompile(`^[a-z0-9_]+$`)

	directions     = []string{DirectionInput, DirectionOutput}
	dataClasses    = []string{"public", "internal", "confidential", "restricted"}
	providerKinds  = []string{"openai", "anthropic", "ollama", "openai_compatible"}
	zeroRetentions = []string{"enabled", "not_set", "not_available", "local_only"}
	trainingUses   = []string{"no", "yes", "unknown"}
	// Higher actions win over lower ones (plan 8.3).
	actions = []string{ActionAllow, ActionMask, ActionTokenize, ActionRoute, ActionBlock}
)

// parse reads one file and checks what can be checked without the rest of the
// system. Errors never quote the file.
func parse(source []byte) (document, []Problem) {
	var doc document
	decoder := yaml.NewDecoder(bytes.NewReader(source))
	decoder.KnownFields(true)
	if err := decoder.Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
		return doc, []Problem{{Field: "file", Message: "not valid YAML, or it has an unknown field"}}
	}
	if err := decoder.Decode(new(document)); !errors.Is(err, io.EOF) {
		return doc, []Problem{{Field: "file", Message: "holds more than one document"}}
	}
	if doc.PolicySet == "" {
		doc.PolicySet = defaultSet
	}

	problems := emptyConditions(source)
	seen := map[string]bool{}
	for i, r := range doc.Policies {
		add := func(field, message string) {
			problems = append(problems, Problem{Policy: i + 1, Field: field, Message: message})
		}
		switch {
		case !ruleName.MatchString(r.Name):
			add("name", "is required, in lower case letters, digits and underscores")
		case seen[r.Name]:
			add("name", "is used by an earlier policy")
		}
		seen[r.Name] = true

		known := func(field string, values, allowed []string) {
			// An empty list would match nothing, which is never meant.
			if values != nil && len(values) == 0 {
				add(field, "must not be empty")
			}
			for _, v := range values {
				if !slices.Contains(allowed, v) {
					add(field, "allows only "+strings.Join(allowed, ", "))
					return
				}
			}
		}
		filled := func(field string, values []string) {
			if values != nil && (len(values) == 0 || slices.Contains(values, "")) {
				add(field, "must not be empty")
			}
		}
		w := r.When
		if w.Direction != "" && !slices.Contains(directions, w.Direction) {
			add("when.direction", "allows only input, output")
		}
		known("when.data_class", w.DataClass, dataClasses)
		known("when.provider_kind", w.ProviderKind, providerKinds)
		filled("when.detection", w.Detection)
		filled("when.provider", w.Provider)
		filled("when.application", w.ApplicationNames)
		if p := w.ProviderPosture; p != nil {
			known("when.provider_posture.zero_retention", p.ZeroRetention, zeroRetentions)
			known("when.provider_posture.training_use", p.TrainingUse, trainingUses)
		}
		switch {
		case !slices.Contains(actions, r.Then.Action):
			add("then.action", "allows only "+strings.Join(actions, ", "))
		case r.Then.Action == ActionRoute && r.Then.Target == "":
			add("then.target", "is required for route")
		case r.Then.Action != ActionRoute && r.Then.Target != "":
			add("then.target", "is only for route")
		}
	}
	return doc, problems
}

// emptyConditions finds conditions that are written without a value, such as a
// list with all its items commented out. They would be read as not written, and
// the policy would match far more than meant.
func emptyConditions(source []byte) []Problem {
	var raw struct {
		Policies []map[string]any `yaml:"policies"`
	}
	if err := yaml.Unmarshal(source, &raw); err != nil {
		return []Problem{{Field: "file", Message: "not valid YAML"}}
	}
	var problems []Problem
	for i, policy := range raw.Policies {
		add := func(field string) {
			problems = append(problems, Problem{Policy: i + 1, Field: field, Message: "must not be empty"})
		}
		when, written := policy["when"]
		if !written {
			continue
		}
		conditions, ok := when.(map[string]any)
		if !ok {
			add("when")
			continue
		}
		for _, name := range slices.Sorted(maps.Keys(conditions)) {
			value := conditions[name]
			if value == nil {
				add("when." + name)
				continue
			}
			if name != "provider_posture" {
				continue
			}
			posture, ok := value.(map[string]any)
			if !ok || len(posture) == 0 {
				add("when.provider_posture")
			}
			for _, key := range slices.Sorted(maps.Keys(posture)) {
				if posture[key] == nil {
					add("when.provider_posture." + key)
				}
			}
		}
	}
	return problems
}

// check verifies the names a document refers to.
func check(doc document, detectors, routes []string) []Problem {
	var problems []Problem
	for i, r := range doc.Policies {
		for _, d := range r.When.Detection {
			if !slices.Contains(detectors, d) {
				problems = append(problems, Problem{Policy: i + 1, Field: "when.detection", Message: "names an unknown detector"})
				break
			}
		}
		if r.Then.Action == ActionRoute && r.Then.Target != "" && !slices.Contains(routes, r.Then.Target) {
			problems = append(problems, Problem{Policy: i + 1, Field: "then.target", Message: "names a route that does not exist or cannot be served"})
		}
	}
	return problems
}
