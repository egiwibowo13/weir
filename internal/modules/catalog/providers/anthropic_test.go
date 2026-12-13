package providers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func golden(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func anthropicMock(t *testing.T, handler http.HandlerFunc) Provider {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return NewAnthropic(AnthropicConfig{BaseURL: server.URL + "/", APIKey: "sk-sample"})
}

func chatRequest(t *testing.T, body string) ChatRequest {
	t.Helper()
	var req ChatRequest
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Fatal(err)
	}
	return req
}

func TestAnthropicConversion(t *testing.T) {
	p := anthropicMock(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "sk-sample" ||
			r.Header.Get("anthropic-version") != anthropicVersion || r.Header.Get("Authorization") != "" {
			t.Errorf("%s %v", r.URL.Path, r.Header)
		}
		body, _ := io.ReadAll(r.Body)
		sameJSON(t, body, golden(t, "anthropic_request_want.json"))
		_, _ = io.WriteString(w, golden(t, "anthropic_response_in.json"))
	})
	res, err := p.Chat(context.Background(), chatRequest(t, golden(t, "anthropic_request_in.json")))
	if err != nil {
		t.Fatal(err)
	}
	res.Created = 1000
	out, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, out, golden(t, "anthropic_response_want.json"))
}

func TestAnthropicStream(t *testing.T) {
	p := anthropicMock(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"stream":true`) || !strings.Contains(string(body), `"max_tokens":64000`) {
			t.Errorf("body %s", body)
		}
		sse(golden(t, "anthropic_stream_in.sse"))(w, r)
	})
	for _, includeUsage := range []bool{true, false} {
		req := chatRequest(t, `{"model":"m","messages":[{"role":"user","content":"hi"}]}`)
		req.StreamOptions = &StreamOptions{IncludeUsage: includeUsage}
		stream, err := p.ChatStream(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		want := strings.Split(strings.TrimSpace(golden(t, "anthropic_stream_want.jsonl")), "\n")
		if !includeUsage {
			want = want[:len(want)-1]
		}
		var got []*ChatChunk
		for {
			chunk, err := stream.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			chunk.Created = 1000
			got = append(got, chunk)
		}
		if err := stream.Close(); err != nil {
			t.Error(err)
		}
		if len(got) != len(want) {
			t.Fatalf("usage %v: %d chunks, want %d", includeUsage, len(got), len(want))
		}
		for i := range got {
			out, err := json.Marshal(got[i])
			if err != nil {
				t.Fatal(err)
			}
			sameJSON(t, out, want[i])
		}
	}
}

func TestAnthropicStreamFailures(t *testing.T) {
	overloaded := `data: {"type":"error","error":{"type":"overloaded_error","message":"` + sensitive + `"}}` + "\n\n"
	for name, tt := range map[string]struct {
		body string
		ok   func(error) bool
	}{
		"error event": {overloaded, func(err error) bool {
			var u *UpstreamError
			return errors.As(err, &u) && u.Status == 529 && u.Type == "overloaded_error"
		}},
		"cut":      {`data: {"type":"ping"}` + "\n\n", func(err error) bool { return errors.Is(err, io.ErrUnexpectedEOF) }},
		"bad JSON": {"data: " + sensitive + "\n\n", func(err error) bool { return errors.Is(err, ErrInvalidResponse) }},
		"bad usage": {`data: {"type":"message_delta","usage":"` + sensitive + `"}` + "\n\n",
			func(err error) bool { return errors.Is(err, ErrInvalidResponse) }},
		"empty error": {`data: {"type":"error"}` + "\n\n", func(err error) bool { return errors.Is(err, ErrInvalidResponse) }},
	} {
		t.Run(name, func(t *testing.T) {
			p := anthropicMock(t, sse(tt.body))
			stream, err := p.ChatStream(context.Background(), ChatRequest{})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = stream.Close() }()
			_, err = stream.Next()
			if !tt.ok(err) || strings.Contains(err.Error(), sensitive) {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestAnthropicRejects(t *testing.T) {
	called := false
	p := anthropicMock(t, func(http.ResponseWriter, *http.Request) { called = true })
	user := func(content string) string { return `"messages":[{"role":"user","content":` + content + `}]` }
	ok := user(`"hi"`)
	for _, body := range []string{
		`{` + ok + `,"n":2}`,
		`{` + ok + `,"response_format":{"type":"json_object"}}`,
		`{` + ok + `,"stop":5}`,
		`{` + ok + `,"tools":[{"type":"custom","function":{"name":"f"}}]}`,
		`{` + ok + `,"tools":[{"type":"function","function":{"name":"f"}}],"tool_choice":"maybe"}`,
		`{` + user(`[{"type":"input_audio"}]`) + `}`,
		`{` + user(`[{"type":"image_url","image_url":{"url":"file:///etc/passwd"}}]`) + `}`,
		`{` + user(`[{"type":"image_url"}]`) + `}`,
		`{"messages":[{"role":"function","content":"x"}]}`,
		`{"messages":[{"role":"system","content":[{"type":"image_url","image_url":{"url":"https://x/a.png"}}]}]}`,
		`{"messages":[{"role":"assistant","tool_calls":[{"id":"1","function":{"name":"f","arguments":"` + sensitive + `"}}]}]}`,
	} {
		_, err := p.Chat(context.Background(), chatRequest(t, body))
		var unsupported *UnsupportedError
		if !errors.As(err, &unsupported) || strings.Contains(err.Error(), sensitive) {
			t.Errorf("%s: %v", body, err)
		}
		if _, err := p.ChatStream(context.Background(), chatRequest(t, body)); !errors.As(err, &unsupported) {
			t.Errorf("stream %s: %v", body, err)
		}
	}
	var unsupported *UnsupportedError
	if _, err := p.Embeddings(context.Background(), EmbeddingsRequest{}); !errors.As(err, &unsupported) {
		t.Errorf("embeddings: %v", err)
	}
	if called {
		t.Error("an unsupported request reached the provider")
	}
}

func TestAnthropicOptions(t *testing.T) {
	const tools = `"tools":[{"type":"function","function":{"name":"f"}}]`
	for body, want := range map[string]string{
		`{` + tools + `}`:                                                           ``,
		`{` + tools + `,"tool_choice":"auto"}`:                                      ``,
		`{` + tools + `,"parallel_tool_calls":false}`:                               `{"type":"auto","disable_parallel_tool_use":true}`,
		`{` + tools + `,"tool_choice":"none","parallel_tool_calls":false}`:          `{"type":"none"}`,
		`{` + tools + `,"tool_choice":{"type":"function","function":{"name":"f"}}}`: `{"type":"tool","name":"f"}`,
		`{"tool_choice":"required"}`:                                                ``,
	} {
		out, err := toAnthropic(chatRequest(t, body), false)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if out.ToolChoice != nil {
			data, _ := json.Marshal(out.ToolChoice)
			got = string(data)
		}
		if got != want || out.MaxTokens != defaultMaxTokens {
			t.Errorf("%s: %s", body, got)
		}
	}
	out, err := toAnthropic(chatRequest(t, `{"stop":["a","b"],"max_tokens":9,"response_format":{"type":"text"}}`), false)
	if err != nil || len(out.StopSequences) != 2 || out.MaxTokens != 9 || out.OutputConfig != nil {
		t.Errorf("%+v %v", out, err)
	}
	for stop, want := range map[string]string{
		"end_turn": "stop", "stop_sequence": "stop", "pause_turn": "stop", "max_tokens": "length",
		"model_context_window_exceeded": "length", "tool_use": "tool_calls", "refusal": "content_filter",
	} {
		if got := finishReason(stop); got != want {
			t.Errorf("%s: %s", stop, got)
		}
	}
}

func TestAnthropicErrorsAndHealth(t *testing.T) {
	p := anthropicMock(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			if r.URL.RequestURI() != "/v1/models?limit=1" {
				t.Errorf("uri %s", r.URL.RequestURI())
			}
			_, _ = io.WriteString(w, `{"data":[{"id":"m","type":"model"}],"has_more":true}`)
			return
		}
		w.WriteHeader(529)
		_, _ = io.WriteString(w, `{"type":"error","error":{"type":"overloaded_error","message":"`+sensitive+`"}}`)
	})
	_, err := p.Chat(context.Background(), ChatRequest{})
	if err == nil || err.Error() != "providers: upstream status 529 overloaded_error" {
		t.Errorf("err = %v", err)
	}
	if latency, err := p.Health(context.Background()); err != nil || latency <= 0 {
		t.Errorf("health %v %v", latency, err)
	}
	for in, want := range map[string]string{"": "https://api.anthropic.com/v1", "http://proxy/v1/": "http://proxy/v1"} {
		if got := NewAnthropic(AnthropicConfig{BaseURL: in}).(*anthropic).http.baseURL; got != want {
			t.Errorf("base URL %q: %s", in, got)
		}
	}
}
