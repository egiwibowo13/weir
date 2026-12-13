package cache

import (
	"context"
	"log/slog"
	"strings"
	"testing"
)

func TestLibraryLogger(t *testing.T) {
	var out strings.Builder
	libraryLogger{slog.New(slog.NewJSONHandler(&out, nil))}.Printf(context.Background(), "failed after %d attempts", 5)
	if !strings.Contains(out.String(), `"detail":"failed after 5 attempts"`) {
		t.Errorf("got %s", out.String())
	}
}
