package privacy

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egiwibowo13/weir/internal/modules/privacy/dbgen"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/db"
)

// classTTL is how long the data classes set by an admin are kept in memory, and
// so how long a change takes to apply.
const classTTL = 5 * time.Second

// readTimeout bounds one read of those classes, so that a database that hangs
// does not hold requests. It is shorter than classTTL, so refreshes never
// overlap.
const readTimeout = time.Second

// ranked lists the data classes from the lowest.
var ranked = []DataClass{ClassPublic, ClassInternal, ClassConfidential, ClassRestricted}

// builtinClasses holds the default class of every built in detector (plan 8.1).
var builtinClasses = map[string]DataClass{
	"EMAIL":           ClassConfidential,
	"PHONE":           ClassConfidential,
	"CREDIT_CARD":     ClassRestricted,
	"IBAN":            ClassConfidential,
	"IP_ADDRESS":      ClassInternal,
	"URL_WITH_TOKEN":  ClassConfidential,
	"ID_NIK":          ClassConfidential,
	"ID_NPWP":         ClassConfidential,
	"ID_KK":           ClassConfidential,
	"ID_BPJS":         ClassConfidential,
	"ID_BANK_ACCOUNT": ClassConfidential,
	"ID_PLATE":        ClassInternal,
	"SECRET_API_KEY":  ClassConfidential,
	"PRIVATE_KEY":     ClassConfidential,
	"JWT":             ClassConfidential,
	"DB_CONNECTION":   ClassConfidential,
	"HEALTH_TERMS":    ClassRestricted,
	"PERSON":          ClassConfidential,
	"ORG":             ClassInternal,
	"ADDRESS":         ClassConfidential,
}

// ParseDataClass reads the value of the X-Weir-Data-Class header. An empty
// value is public. The error does not quote the value.
func ParseDataClass(s string) (DataClass, error) {
	class := DataClass(strings.ToLower(strings.TrimSpace(s)))
	if class == "" {
		return ClassPublic, nil
	}
	if !slices.Contains(ranked, class) {
		return "", ErrUnknownDataClass
	}
	return class, nil
}

// Above reports whether c is a higher class than other.
func (c DataClass) Above(other DataClass) bool {
	return slices.Index(ranked, c) > slices.Index(ranked, other)
}

// classStore reads the classes an admin has set.
type classStore interface {
	ListDetectorOverrides(ctx context.Context) ([]dbgen.DetectorOverride, error)
	ListCustomDetectors(ctx context.Context) ([]dbgen.CustomDetector, error)
}

// dbStore reaches for the pool only when asked, as the module is also built
// without a database.
type dbStore struct{ db *db.DB }

func (s dbStore) ListDetectorOverrides(ctx context.Context) ([]dbgen.DetectorOverride, error) {
	if s.db == nil {
		return nil, nil // without a database no admin has set anything
	}
	return dbgen.New(s.db.Pool).ListDetectorOverrides(ctx)
}

func (s dbStore) ListCustomDetectors(ctx context.Context) ([]dbgen.CustomDetector, error) {
	if s.db == nil {
		return nil, nil
	}
	return dbgen.New(s.db.Pool).ListCustomDetectors(ctx)
}

// classifier maps detections to a data class.
type classifier struct {
	store classStore
	clock clock.Clock

	mu      sync.Mutex
	current *snapshot // never changed once set
	expires time.Time
}

// snapshot is what an admin has set, read at one moment.
type snapshot struct {
	classes map[string]DataClass // every known type
	off     map[string]bool      // built in types that are turned off
	custom  []Detector           // enabled custom detectors
}

// invalidate makes the next read of the admin settings go to the database. A
// change made here is then seen at once, and by other servers within classTTL.
func (c *classifier) invalidate() {
	c.mu.Lock()
	c.expires = time.Time{}
	c.mu.Unlock()
}

// Classify implements Classifier.
func (c *classifier) Classify(ctx context.Context, result ScanResult, floor DataClass) (Classification, error) {
	snap, err := c.load(ctx)
	if err != nil {
		return Classification{}, err
	}
	classes := snap.classes

	found := map[string]bool{}
	for _, group := range [][][]Span{result.Texts, result.Nested} {
		for _, spans := range group {
			for _, s := range spans {
				found[s.Type] = true
			}
		}
	}

	out := Classification{Class: ClassPublic, Types: slices.Sorted(maps.Keys(found))}
	raise := func(class DataClass) {
		if class.Above(out.Class) {
			out.Class = class
		}
	}
	raise(floor)
	for _, t := range out.Types {
		class, ok := classes[t]
		if !ok {
			class = ClassConfidential // a type with no class is never let through as public
		}
		raise(class)
	}
	// A name with an identity number or address and a way to reach the person
	// identifies them fully (plan 8.2).
	if found["PERSON"] && (found["ID_NIK"] || found["ADDRESS"]) && (found["EMAIL"] || found["PHONE"]) {
		raise(ClassRestricted)
	}
	return out, nil
}

// Types implements Classifier.
func (c *classifier) Types(ctx context.Context) ([]string, error) {
	snap, err := c.load(ctx)
	if err != nil {
		return nil, err
	}
	return slices.Sorted(maps.Keys(snap.classes)), nil
}

// load returns the settings of the admin. Once they are read, one request at a
// time refreshes them while the others go on with what is there, and they stay
// in use when the database cannot be read.
func (c *classifier) load(ctx context.Context) (*snapshot, error) {
	now := c.clock.Now()
	c.mu.Lock()
	current := c.current
	if current != nil {
		if now.Before(c.expires) {
			c.mu.Unlock()
			return current, nil
		}
		c.expires = now.Add(classTTL) // claims the refresh, also if it fails
	}
	c.mu.Unlock()

	// A refresh serves all requests, so it does not end with the one that
	// happens to run it.
	readCtx := ctx
	if current != nil {
		readCtx = context.WithoutCancel(ctx)
	}
	readCtx, cancel := context.WithTimeout(readCtx, readTimeout)
	defer cancel()
	fresh, err := c.read(readCtx)
	if err != nil {
		if current != nil {
			return current, nil
		}
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.current, c.expires = fresh, now.Add(classTTL)
	return fresh, nil
}

func (c *classifier) read(ctx context.Context) (*snapshot, error) {
	overrides, err := c.store.ListDetectorOverrides(ctx)
	if err != nil {
		return nil, fmt.Errorf("privacy: list detector overrides: %w", err)
	}
	custom, err := c.store.ListCustomDetectors(ctx)
	if err != nil {
		return nil, fmt.Errorf("privacy: list custom detectors: %w", err)
	}
	snap := &snapshot{classes: maps.Clone(builtinClasses), off: map[string]bool{}}
	for _, d := range custom {
		snap.classes[d.DetectorID] = DataClass(d.DataClass)
		if !d.Enabled {
			continue
		}
		if detector, err := customDetector(d); err == nil {
			snap.custom = append(snap.custom, detector)
		}
		// A stored detector that cannot be built is left out. Saving checks it.
	}
	for _, o := range overrides {
		if o.DataClass != nil {
			snap.classes[o.DetectorID] = DataClass(*o.DataClass)
		}
		if !o.Enabled && !alwaysOn(o.DetectorID) {
			snap.off[o.DetectorID] = true
		}
	}
	return snap, nil
}
