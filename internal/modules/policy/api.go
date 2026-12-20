// Package policy validates, versions and evaluates policies.
package policy

import "context"

// The actions of a Decision. Policies cannot set ActionLoggedOnly.
const (
	ActionAllow      = "allow"
	ActionTokenize   = "tokenize"
	ActionMask       = "mask"
	ActionRoute      = "route"
	ActionBlock      = "block"
	ActionLoggedOnly = "logged_only"
)

// The privacy modes of an application. An unknown one is treated as strict.
const (
	ModeMonitor  = "monitor"
	ModeBalanced = "balanced"
	ModeStrict   = "strict"
)

// The directions of a request.
const (
	DirectionInput  = "input"
	DirectionOutput = "output"
)

// The codes of a blocking Decision (plan 7.4).
const (
	CodeBlocked          = "blocked_by_policy"
	CodeModelNotAllowed  = "model_not_allowed_for_data"
	CodeCheckUnavailable = "privacy_check_unavailable"
)

// WarningCheckFailed marks a request that went on although a detector or the
// NER service failed.
const WarningCheckFailed = "privacy_check_unavailable"

// Posture is how the provider of the model handles data.
type Posture struct {
	ZeroRetention string `json:"zero_retention"`
	TrainingUse   string `json:"training_use"`
}

// Input is what a request is judged by. It holds no content, only types.
type Input struct {
	Direction    string   `json:"direction"`
	DataClass    string   `json:"data_class"`
	ProviderKind string   `json:"provider_kind"`
	Provider     string   `json:"provider"`
	Application  string   `json:"application"`
	Mode         string   `json:"mode"`
	Detections   []string `json:"detections"`
	Posture      Posture  `json:"posture"`
	// MaxClass is the highest class the model asked for may receive.
	MaxClass string `json:"max_class"`
	// DeclaredClass is the class the caller asked for at least, or empty. It
	// covers data that no detector found, so tokenizing does not lower it.
	DeclaredClass string `json:"declared_class"`
	// CheckFailed says that a part of the privacy check did not run.
	CheckFailed bool `json:"check_failed"`
}

// Decision is what to do with a request.
//
// A policy that lists detections and only allows, masks or tokenizes governs
// those types alone. Overrides holds what such policies say per type, and Rest
// what happens to the other types, which follow the rules of the mode or a
// policy that is not about one type. Action is then the strongest of them all.
type Decision struct {
	Action       string
	Rest         string            // for the types not in Overrides, empty when it is Action
	Overrides    map[string]string // type to ActionAllow, ActionMask or ActionTokenize
	TargetRoute  string            // for ActionRoute
	Message      string            // for ActionBlock, safe to show the caller
	Code         string            // for ActionBlock
	MatchedRules []string
	Warnings     []string
	Version      int // of the default policy set
}

// Evaluator decides about requests.
type Evaluator interface {
	Evaluate(ctx context.Context, in Input) (Decision, error)
}

// Service is the only surface other modules may use.
type Service interface {
	Evaluator
	// SyncFiles publishes the policy files of weir.yaml. Each element is the
	// content of one file, in config order. A *ValidationError says what is
	// wrong with them.
	SyncFiles(ctx context.Context, sources [][]byte) error
}

// Problem is one mistake in a policy file.
type Problem struct {
	Policy  int    // counted from 1, 0 for the file itself
	Field   string // such as "then.target"
	Message string // never quotes the file
}

// ValidationError lists every mistake found.
type ValidationError struct {
	Problems []Problem
}

// For returns what happens to the values of one detection type.
func (d Decision) For(kind string) string {
	if action, ok := d.Overrides[kind]; ok {
		return action
	}
	if d.Rest != "" {
		return d.Rest
	}
	return d.Action
}

// hidesAll reports whether every one of the types is masked or tokenized.
func (d Decision) hidesAll(kinds []string) bool {
	for _, kind := range kinds {
		if action := d.For(kind); action != ActionMask && action != ActionTokenize {
			return false
		}
	}
	return true
}

// hidesAny reports whether any of the types is masked or tokenized.
func (d Decision) hidesAny(kinds []string) bool {
	for _, kind := range kinds {
		if action := d.For(kind); action == ActionMask || action == ActionTokenize {
			return true
		}
	}
	return false
}
