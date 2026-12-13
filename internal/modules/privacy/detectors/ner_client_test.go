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

func TestNERPacksTexts(t *testing.T) {
	var calls atomic.Int32
	d := NewNER(nerMock(t, &calls).URL, time.Second).(*ner)
	texts := make([]string, 300)
	for i := range texts {
		texts[i] = "é halo Budi"
	}
	texts[7], texts[8] = "", "  "
	texts[299] = strings.Repeat("kata ", 2000) + "Budi" // two chunks
	got, err := d.DetectAll(context.Background(), texts)
	if err != nil || len(got) != len(texts) {
		t.Fatal(len(got), err)
	}
	for i, spans := range got {
		want := 1
		if i == 7 || i == 8 {
			want = 0
		}
		if len(spans) != want || (want == 1 && texts[i][spans[0].Start:spans[0].End] != "Budi") {
			t.Fatalf("text %d: %+v", i, spans)
		}
	}
	if n := calls.Load(); n > 4 {
		t.Errorf("%d calls for 300 texts", n)
	}
	if got := d.Budget(texts); got != time.Duration(calls.Load()+1)*time.Second {
		t.Errorf("budget %v for %d calls", got, calls.Load())
	}
}

// An entity that the model stretches over two packed texts is cut between them.
func TestNEREntityOverSeparator(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"entities":[{"type":"PERSON","start":0,"end":10,"score":0.9}]}`)
	}))
	t.Cleanup(server.Close)
	texts := []string{"Budi", "Santoso"} // sent as "Budi\n\nSantoso"
	got, err := NewNER(server.URL, time.Second).(*ner).DetectAll(context.Background(), texts)
	if err != nil || len(got[0]) != 1 || len(got[1]) != 1 {
		t.Fatal(got, err)
	}
	if a, b := texts[0][got[0][0].Start:got[0][0].End], texts[1][got[1][0].Start:got[1][0].End]; a != "Budi" || b != "Sant" {
		t.Errorf("%q %q", a, b)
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

// A proxy set for provider traffic must not see the raw text.
func TestNERIgnoresProxy(t *testing.T) {
	transport, ok := NewNER("http://ner:8000", time.Second).(*ner).client.Transport.(*http.Transport)
	if !ok || transport.Proxy != nil {
		t.Error("the NER client may use a proxy")
	}
}

func TestNERKeepsPartialResults(t *testing.T) {
	var calls atomic.Int32
	mock := nerMock(t, new(atomic.Int32))
	failing := map[int32]bool{2: true}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failing[calls.Add(1)] {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		mock.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	text := "Budi " + strings.Repeat("x", nerChunk-10)
	texts := []string{text, text, text, text}
	d := NewNER(server.URL, time.Second).(*ner)

	got, err := d.DetectAll(context.Background(), texts)
	if err == nil || len(got[0]) != 1 || len(got[1]) != 0 || len(got[2]) != 1 || len(got[3]) != 1 {
		t.Fatalf("one failed call: %v %v", got, err)
	}

	calls.Store(0)
	failing = map[int32]bool{2: true, 3: true}
	got, err = d.DetectAll(context.Background(), texts)
	if err == nil || len(got[0]) != 1 || len(got[3]) != 0 || calls.Load() != 3 {
		t.Fatalf("two failed calls in a row: %v %v, %d calls", got, err, calls.Load())
	}
}

// A name at the cut between two chunks is seen whole in the second one.
func TestNERChunksOverlap(t *testing.T) {
	text := strings.Repeat("a", nerChunk-13) + " Budi Santoso " + strings.Repeat("b ", 100)
	calls := pack([]string{text})
	whole := false
	for _, call := range calls {
		for _, p := range call {
			whole = whole || strings.Contains(text[p.from:p.to], "Budi Santoso")
		}
	}
	if len(calls) != 2 || !whole {
		t.Errorf("%d calls, name whole: %v", len(calls), whole)
	}
	if got := union([]Span{{Type: "PERSON", Start: 5, End: 9}, {Type: "PERSON", Start: 0, End: 6}, {Type: "ORG", Start: 1, End: 3}}); len(got) != 2 ||
		got[0].Start != 0 || got[0].End != 9 {
		t.Errorf("%+v", got)
	}
}
