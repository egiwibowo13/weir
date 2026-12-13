package detectors

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

// nerMock tags every "Budi" it is sent, counting characters as the service does.
func nerMock(t *testing.T, calls *atomic.Int32) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Text string }
		if r.URL.Path != "/analyze" || json.NewDecoder(r.Body).Decode(&req) != nil || utf8.RuneCountInString(req.Text) > nerChunk {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		calls.Add(1)
		entities := []map[string]any{}
		for i := 0; ; {
			j := strings.Index(req.Text[i:], "Budi")
			if j < 0 {
				break
			}
			start := utf8.RuneCountInString(req.Text[:i+j])
			entities = append(entities,
				map[string]any{"type": "PERSON", "start": start, "end": start + 4, "score": 0.85},
				map[string]any{"type": "PERSON", "start": start, "end": start + 4, "score": 0.5}, // under the threshold
				map[string]any{"type": "MISC", "start": start, "end": start + 4, "score": 0.9},
			)
			i += j + 4
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"entities": entities})
	}))
	t.Cleanup(server.Close)
	return server
}

func TestNER(t *testing.T) {
	var calls atomic.Int32
	d := NewNER(nerMock(t, &calls).URL+"/", time.Second)
	if d.ID() != "NER" || d.Pack() != PackNER {
		t.Fatal(d.ID(), d.Pack())
	}
	for name, text := range map[string]string{
		"multibyte": "🙂 é Budi dan Budi",
		"long":      strings.Repeat("é kata lain ", 900) + "Budi " + strings.Repeat("x\n", 4000) + "Budi",
		"no spaces": strings.Repeat("é", nerChunk+10) + "Budi",
	} {
		spans, err := d.Detect(context.Background(), text)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(spans) != strings.Count(text, "Budi") {
			t.Errorf("%s: %d spans", name, len(spans))
		}
		for _, s := range spans {
			if text[s.Start:s.End] != "Budi" || s.Type != "PERSON" || s.Score != scoreNER {
				t.Errorf("%s: %+v", name, s)
			}
		}
	}

	calls.Store(0)
	if spans, err := d.Detect(context.Background(), "  \n "); err != nil || spans != nil || calls.Load() != 0 {
		t.Errorf("blank text: %v %v %d calls", spans, err, calls.Load())
	}
}

func TestNERFailures(t *testing.T) {
	const text = "Budi Santoso rahasia"
	release := make(chan struct{})
	for name, handler := range map[string]http.HandlerFunc{
		"status": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, text)
		},
		"not JSON": func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, text) },
		"no list":  func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{}`) },
		"offsets": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"entities":[{"type":"PERSON","start":0,"end":99,"score":1}]}`)
		},
		"redirect": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://127.0.0.1:1/x", http.StatusTemporaryRedirect)
		},
		"slow": func(http.ResponseWriter, *http.Request) { <-release },
	} {
		server := httptest.NewServer(handler)
		_, err := NewNER(server.URL, 100*time.Millisecond).Detect(context.Background(), text)
		if err == nil || strings.Contains(err.Error(), "Santoso") {
			t.Errorf("%s: %v", name, err)
		}
		if name == "slow" {
			close(release)
		}
		server.Close()
	}
}
