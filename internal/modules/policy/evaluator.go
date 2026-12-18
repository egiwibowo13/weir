package policy

import (
	"context"
	_ "embed" // the Rego module
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/open-policy-agent/opa/v1/rego"
	"github.com/open-policy-agent/opa/v1/storage/inmem"

	"github.com/egiwibowo13/weir/internal/modules/policy/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/cache"
)

//go:embed rego/weir.rego
var module string

const (
	// reloadEvery catches a publish event that was missed (plan 8.7).
	reloadEvery = time.Minute
	loadTimeout = 2 * time.Second
)

// compiled is one set of active policies, ready to evaluate.
type compiled struct {
	rules   []rule
	query   rego.PreparedEvalQuery
	version int
	stamp   string // tells whether the active versions changed
}

func compile(ctx context.Context, rules []rule) (*compiled, error) {
	data, err := json.Marshal(map[string]any{"weir": map[string]any{"policies": rules}})
	if err != nil {
		return nil, fmt.Errorf("policy: encode: %w", err)
	}
	var object map[string]any
	if err := json.Unmarshal(data, &object); err != nil {
		return nil, fmt.Errorf("policy: decode: %w", err)
	}
	if len(rules) == 0 {
		object["weir"] = map[string]any{"policies": []any{}}
	}
	query, err := rego.New(
		rego.Query("data.weir.matches"),
		rego.Module("weir.rego", module),
		rego.Store(inmem.NewFromObjectWithOpts(object, inmem.OptReturnASTValuesOnRead(true))),
	).PrepareForEval(ctx)
	if err != nil {
		return nil, fmt.Errorf("policy: prepare: %w", err)
	}
	return &compiled{rules: rules, query: query}, nil
}

// matching returns the policies that match, in file order.
func (c *compiled) matching(ctx context.Context, in Input) ([]rule, error) {
	if in.Detections == nil {
		in.Detections = []string{}
	}
	if in.Direction == "" {
		in.Direction = DirectionInput
	}
	results, err := c.query.Eval(ctx, rego.EvalInput(in))
	if err != nil {
		return nil, fmt.Errorf("policy: evaluate: %w", err)
	}
	if len(results) != 1 || len(results[0].Expressions) != 1 {
		return nil, fmt.Errorf("policy: evaluate: no result")
	}
	values, ok := results[0].Expressions[0].Value.([]any)
	if !ok {
		return nil, fmt.Errorf("policy: evaluate: unexpected result")
	}
	indexes := make([]int, 0, len(values))
	for _, v := range values {
		number, ok := v.(json.Number)
		if !ok {
			return nil, fmt.Errorf("policy: evaluate: unexpected result")
		}
		i, err := number.Int64()
		if err != nil || i < 0 || int(i) >= len(c.rules) {
			return nil, fmt.Errorf("policy: evaluate: unexpected result")
		}
		indexes = append(indexes, int(i))
	}
	slices.Sort(indexes)
	out := make([]rule, len(indexes))
	for i, index := range indexes {
		out[i] = c.rules[index]
	}
	return out, nil
}

// store keeps the active policies in memory.
type store struct {
	load    func(ctx context.Context) ([]dbgen.ListActivePoliciesRow, error)
	current atomic.Pointer[compiled]
	mu      sync.Mutex // one reload at a time
}

// active returns the policies, reading them first if that never worked.
func (s *store) active(ctx context.Context) (*compiled, error) {
	if c := s.current.Load(); c != nil {
		return c, nil
	}
	ctx, cancel := context.WithTimeout(ctx, loadTimeout)
	defer cancel()
	return s.reload(ctx)
}

// forget makes the next request read the policies again. It waits for a reload
// that is running, which may hold older versions.
func (s *store) forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current.Store(nil)
}

// reload reads the active versions. On failure what was read before stays.
func (s *store) reload(ctx context.Context) (*compiled, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.load(ctx)
	if err != nil {
		return nil, fmt.Errorf("policy: load: %w", err)
	}
	stamp, version := "", 0
	for i, row := range rows {
		stamp += fmt.Sprintf("%q:%d;", row.Name, row.Version)
		if i == 0 {
			version = int(row.Version) // the default set sorts first
		}
	}
	if c := s.current.Load(); c != nil && c.stamp == stamp {
		return c, nil
	}
	var rules []rule
	for _, row := range rows {
		doc, problems := parse([]byte(row.SourceYaml))
		if len(problems) > 0 {
			return nil, &ValidationError{problems}
		}
		rules = append(rules, doc.Policies...)
	}
	next, err := compile(ctx, rules)
	if err != nil {
		return nil, err
	}
	next.stamp, next.version = stamp, version
	s.current.Store(next)
	return next, nil
}

// listen reloads when a policy is published and on a timer, until ctx ends.
func (s *store) listen(ctx context.Context, events *cache.Client, failed func(error)) {
	reload := func() {
		loadCtx, cancel := context.WithTimeout(ctx, loadTimeout)
		defer cancel()
		if _, err := s.reload(loadCtx); err != nil && ctx.Err() == nil {
			failed(err)
		}
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		events.Listen(ctx, func(event cache.Event) {
			if event.Type == cache.EventPolicyPublished {
				reload()
			}
		})
	})
	wg.Go(func() {
		ticker := time.NewTicker(reloadEvery)
		defer ticker.Stop()
		for reload(); ; reload() {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	})
	wg.Wait()
}
