package detectors

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestCustomPattern(t *testing.T) {
	tests := []struct {
		name, pattern, text string
		want                [][2]int
		err                 error
	}{
		{"member number", `MBR\d{8}`, "Please check member MBR20481937 for renewal", [][2]int{{20, 31}}, nil},
		{"two matches", `MBR\d{8}`, "MBR20481937 and MBR11112222", [][2]int{{0, 11}, {16, 27}}, nil},
		{"no match", `MBR\d{8}`, "MBR123 is too short", nil, nil},
		{"indonesian text", `KTR-\d+`, "Kantor Jakarta: KTR-77 ditutup", [][2]int{{16, 22}}, nil},
		{"empty", ``, "x", nil, ErrPatternEmpty},
		{"blank", `   `, "x", nil, ErrPatternEmpty},
		{"lookahead is not RE2", `a(?=b)`, "ab", nil, ErrPatternInvalid},
		{"backreference is not RE2", `(a)\1`, "aa", nil, ErrPatternInvalid},
		{"unbalanced", `(abc`, "abc", nil, ErrPatternInvalid},
		{"matches empty", `a*`, "b", nil, ErrPatternMatchesE},
		{"at the limit", strings.Repeat("a", MaxPatternLength), "x", nil, nil},
		{"over the limit", strings.Repeat("a", MaxPatternLength+1), "x", nil, ErrPatternTooLong},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := NewPattern("CUSTOM_X", tt.pattern)
			if !errors.Is(err, tt.err) {
				t.Fatalf("error %v, want %v", err, tt.err)
			}
			if err != nil {
				return
			}
			spans, err := d.Detect(context.Background(), tt.text)
			if err != nil {
				t.Fatal(err)
			}
			if len(spans) != len(tt.want) {
				t.Fatalf("got %v, want %v", spans, tt.want)
			}
			for i, s := range spans {
				if s.Type != "CUSTOM_X" || s.Start != tt.want[i][0] || s.End != tt.want[i][1] {
					t.Errorf("span %d: %+v, want %v", i, s, tt.want[i])
				}
			}
			if d.Pack() != PackCustom {
				t.Errorf("pack %q", d.Pack())
			}
		})
	}
}

func TestPatternErrorsDoNotQuote(t *testing.T) {
	_, err := NewPattern("CUSTOM_X", `secret-value(`)
	if err == nil || strings.Contains(err.Error(), "secret-value") {
		t.Errorf("error %v", err)
	}
}

func TestCustomWords(t *testing.T) {
	tests := []struct {
		name  string
		words []string
		text  string
		count int
		err   error
	}{
		{"one word", []string{"Project Falcon"}, "the project falcon launch", 1, nil},
		{"case", []string{"acme"}, "ACME and Acme", 2, nil},
		{"several", []string{"alpha", "beta"}, "alpha, beta, gamma", 2, nil},
		{"none", []string{"alpha"}, "nothing here", 0, nil},
		{"empty list", nil, "x", 0, ErrWordsEmpty},
		{"blank word", []string{"alpha", "  "}, "x", 0, ErrWordInvalid},
		{"punctuation only", []string{"---"}, "x", 0, ErrWordInvalid},
		{"too long", []string{strings.Repeat("a", MaxWordLength+1)}, "x", 0, ErrWordInvalid},
		{"too many", make([]string, MaxWords+1), "x", 0, ErrWordsTooMany},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := NewWords("CUSTOM_W", tt.words)
			if !errors.Is(err, tt.err) {
				t.Fatalf("error %v, want %v", err, tt.err)
			}
			if err != nil {
				return
			}
			spans, err := d.Detect(context.Background(), tt.text)
			if err != nil || len(spans) != tt.count {
				t.Errorf("got %v, %v, want %d", spans, err, tt.count)
			}
		})
	}
}
