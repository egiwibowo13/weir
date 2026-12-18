package main

import (
	"context"
	"strings"
	"testing"

	"github.com/egiwibowo13/weir/pkg/privacy"
)

// TestStructuredRecall keeps the target of blueprint section 10.
func TestStructuredRecall(t *testing.T) {
	r, err := measure(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range kinds {
		if k.name == "PERSON" || k.name == "ADDRESS" {
			continue // TestNamesAndAddresses
		}
		s := r.of(k.name)
		if s.values < perType || float64(s.found) < 0.98*float64(s.values) {
			t.Errorf("%s: %d of %d found", k.name, s.found, s.values)
		}
	}
}

func TestScoring(t *testing.T) {
	engine, err := privacy.NewEngine(privacy.Options{})
	if err != nil {
		t.Fatal(err)
	}
	email := privacy.Span{Type: "EMAIL", Start: 0, End: 9}
	r, err := evaluate(context.Background(), engine, []sample{
		{"rina@x.io", []privacy.Span{email}},
		{"not found", []privacy.Span{email}},
		{text: "budi@x.io"},
		{text: "nothing"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := score{values: 2, found: 1, hidden: 1, reported: 2, confirmed: 1, stray: 1}
	if got := *r.of("EMAIL"); got != want || r.negatives != 2 || r.alarmed != 1 || r.alarms["EMAIL"] != 1 {
		t.Errorf("%+v, %d of %d", got, r.alarmed, r.negatives)
	}
	text := report(r, false)
	if !strings.Contains(text, "| `EMAIL` | 2 | 50.0% | 0.0% | 50.0% | 2 | 50.0% | 1 |") {
		t.Errorf("report:\n%s", text)
	}
}

func TestSameSeedSameData(t *testing.T) {
	first, second := newGenerator(seed), newGenerator(seed)
	for _, k := range kinds {
		a, b := first.positives(k, 4), second.positives(k, 4)
		for i := range a {
			if a[i].text != b[i].text {
				t.Fatalf("%s differs", k.name)
			}
		}
	}
	if first.negative() != second.negative() {
		t.Error("negatives differ")
	}
}

// TestNamesAndAddresses keeps the targets of plan T22b that hold without the
// NER service.
func TestNamesAndAddresses(t *testing.T) {
	r, err := measure(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	for name, least := range map[string]float64{"PERSON": 0.95, "ADDRESS": 0.90} {
		s := r.of(name)
		if float64(s.found) < least*float64(s.values) || float64(s.confirmed) < 0.8*float64(s.reported) {
			t.Errorf("%s: %+v", name, *s)
		}
	}
	if float64(r.alarmed) > 0.03*float64(r.negatives) || r.alarms["CREDIT_CARD"] > 5 {
		t.Errorf("false alarms: %d of %d, %v", r.alarmed, r.negatives, r.alarms)
	}
}
