package connect

import "testing"

func TestSlugOf(t *testing.T) {
	tests := []struct {
		name, in, fallback string
		limit              int
		want               string
	}{
		{"plain", "gpt-4o", "model", 100, "gpt-4o"},
		{"upper and space", "Support Bot", "app", 100, "support-bot"},
		{"vendor path", "meta/Llama 3.1", "model", 100, "meta-llama-3.1"},
		{"leading symbols", "--Chat", "app", 100, "chat"},
		{"only symbols", "!!!", "app", 100, "app"},
		{"limit", "abcdefgh", "app", 4, "abcd"},
		{"keeps colon", "llama3:8b", "model", 100, "llama3:8b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := slugOf(tt.in, tt.fallback, tt.limit); got != tt.want {
				t.Fatalf("slugOf(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
