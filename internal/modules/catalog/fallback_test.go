package catalog

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/modules/catalog/providers"
)

func TestFallback(t *testing.T) {
	for _, tt := range []struct {
		name                      string
		status                    int
		down, allowed, noFallback bool
		wantPrimary, wantFallback int32
		wantUsedFallback, wantErr bool
	}{
		{name: "primary fails then fallback", status: 500, allowed: true, wantPrimary: 3, wantFallback: 1, wantUsedFallback: true},
		{name: "rate limited", status: 429, allowed: true, wantPrimary: 1, wantFallback: 1, wantUsedFallback: true},
		{name: "client error stays", status: 400, allowed: true, wantPrimary: 1, wantErr: true},
		{name: "not allowed", status: 500, allowed: false, wantPrimary: 3, wantErr: true},
		{name: "no fallback", status: 500, allowed: true, noFallback: true, wantPrimary: 3, wantErr: true},
		{name: "primary down is skipped", status: 500, down: true, allowed: true, wantFallback: 1, wantUsedFallback: true},
		{name: "primary down but fallback not allowed", status: 500, down: true, allowed: false, wantPrimary: 3, wantErr: true},
		{name: "primary healthy", status: 200, allowed: true, wantPrimary: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var primaryCalls, fallbackCalls atomic.Int32
			target, _ := fake(t, 2, time.Second, func(w http.ResponseWriter, _ *http.Request) {
				primaryCalls.Add(1)
				if tt.status != 200 {
					w.WriteHeader(tt.status)
					return
				}
				_, _ = io.WriteString(w, answer)
			})
			backup, _ := fake(t, 2, time.Second, func(w http.ResponseWriter, _ *http.Request) {
				fallbackCalls.Add(1)
				_, _ = io.WriteString(w, answer)
			})
			fallbackID := uuid.New()
			target.Primary.Down = tt.down
			if !tt.noFallback {
				fb := backup.Primary
				fb.ModelID = fallbackID
				target.Fallback = &fb
			}
			target.FallbackAllowed = func(m ModelTarget) bool { return tt.allowed && m.ModelID == fallbackID }

			_, err := target.Chat(context.Background(), providers.ChatRequest{})
			if (err != nil) != tt.wantErr {
				t.Fatalf("err %v", err)
			}
			if primaryCalls.Load() != tt.wantPrimary || fallbackCalls.Load() != tt.wantFallback {
				t.Errorf("calls %d/%d, want %d/%d", primaryCalls.Load(), fallbackCalls.Load(), tt.wantPrimary, tt.wantFallback)
			}
			if target.UsedFallback() != tt.wantUsedFallback {
				t.Errorf("used fallback %v", target.UsedFallback())
			}
			if tt.wantUsedFallback && target.Used().ModelID != fallbackID {
				t.Error("Used is not the fallback")
			}
		})
	}
}

func TestFallbackStopsWhenCallerLeaves(t *testing.T) {
	target, _ := fake(t, 0, time.Second, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) })
	var calls atomic.Int32
	backup, _ := fake(t, 0, time.Second, func(w http.ResponseWriter, _ *http.Request) { calls.Add(1) })
	target.Fallback = &backup.Primary
	target.FallbackAllowed = func(ModelTarget) bool { return true }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := target.Chat(ctx, providers.ChatRequest{}); err == nil || calls.Load() != 0 {
		t.Errorf("calls %d, err %v", calls.Load(), err)
	}
}

func TestFallbackStream(t *testing.T) {
	target, _ := fake(t, 0, time.Second, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) })
	backup, _ := fake(t, 0, time.Second, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, chunkData+"data: [DONE]\n\n")
	})
	target.Fallback = &backup.Primary
	target.FallbackAllowed = func(ModelTarget) bool { return true }
	stream, err := target.ChatStream(context.Background(), providers.ChatRequest{Stream: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stream.Close() }()
	if chunk, err := stream.Next(); err != nil || chunk == nil {
		t.Errorf("chunk %v, err %v", chunk, err)
	}
	if !target.UsedFallback() {
		t.Error("fallback not used")
	}
	var upstream *providers.UpstreamError
	plain, _ := fake(t, 0, time.Second, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) })
	if _, err := plain.ChatStream(context.Background(), providers.ChatRequest{}); !errors.As(err, &upstream) {
		t.Errorf("err %v", err)
	}
}
