package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

const sensitive = "SENSITIVE-prompt"

// mock serves handler and returns an OpenAI provider pointed at it.
func mock(t *testing.T, handler http.HandlerFunc) Provider {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	p, err := NewOpenAI(OpenAIConfig{Kind: KindOpenAICompatible, BaseURL: server.URL + "/v1/", APIKey: "sk-sample"})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func sameJSON(t *testing.T, got []byte, want string) {
	t.Helper()
	var a, b any
	if err := json.Unmarshal(got, &a); err != nil {
		t.Fatalf("%v: %s", err, got)
	}
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Errorf("JSON differs\n got: %s\nwant: %s", got, want)
	}
}

const request = `{
  "model": "m1", "temperature": 0.2, "max_tokens": 0, "stop": ["x"], "user": "u",
  "seed": 12345678901234567, "metadata": {"a": "b"},
  "messages": [
    {"role": "system", "content": "be brief"},
    {"role": "user", "content": [{"type": "text", "text": ""}, {"type": "image_url", "image_url": {"url": "data:x"}}]},
    {"role": "assistant", "content": null, "tool_calls": [{"id": "c1", "type": "function", "function": {"name": "f", "arguments": "{}"}}]},
    {"role": "tool", "tool_call_id": "c1", "content": "ok", "cache_control": {"type": "ephemeral"}},
    {"role": "assistant"}
  ],
  "tools": [{"type": "function", "function": {"name": "f", "description": "d", "parameters": {"type": "object"}, "strict": true}}],
  "tool_choice": "auto", "response_format": {"type": "json_object"}
}`

const response = `{
  "id": "r1", "object": "chat.completion", "created": 5, "model": "m1", "system_fingerprint": "fp",
  "choices": [{"index": 0, "finish_reason": "stop", "logprobs": null, "message": {"role": "assistant", "content": "hi"}}],
  "usage": {"prompt_tokens": 3, "completion_tokens": 1, "total_tokens": 4, "prompt_tokens_details": {"cached_tokens": 2}}
}`

func TestChatPassesThroughEveryField(t *testing.T) {
	p := mock(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer sk-sample" {
			t.Errorf("%s %s", r.URL.Path, r.Header.Get("Authorization"))
		}
		body, _ := io.ReadAll(r.Body)
		sameJSON(t, body, request)
		if !strings.Contains(string(body), "12345678901234567") {
			t.Error("large number lost precision")
		}
		_, _ = io.WriteString(w, response)
	})
	var req ChatRequest
	if err := json.Unmarshal([]byte(request), &req); err != nil {
		t.Fatal(err)
	}
	req.Stream = true // Chat never streams
	res, err := p.Chat(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Usage.TotalTokens != 4 || *res.Choices[0].Message.Content.Text != "hi" {
		t.Errorf("parsed %+v", res)
	}
	out, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, out, response)
}

// Keys that differ only in case must not reach the typed fields or the provider.
func TestCaseVariantKeysAreDropped(t *testing.T) {
	var req ChatRequest
	in := `{"model": "m", "Model": "other", "messages": [{"role": "user", "content": "clean", "CONTENT": "` + sensitive + `"}],
		"MESSAGES": [{"role": "user", "content": "` + sensitive + `"}], "Temperature": 1}`
	if err := json.Unmarshal([]byte(in), &req); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, out, `{"model": "m", "messages": [{"role": "user", "content": "clean"}]}`)
}

func TestDecodeErrors(t *testing.T) {
	for _, in := range []string{
		`[]`, `{"messages": "x"}`, `{"messages": [{"content": 5}]}`, `{"messages": [{"content": [1]}]}`, `{"model": 1}`,
	} {
		var req ChatRequest
		if err := json.Unmarshal([]byte(in), &req); err == nil {
			t.Errorf("%s accepted", in)
		}
	}
}

func TestEmbeddings(t *testing.T) {
	const answer = `{"object":"list","model":"e","data":[{"object":"embedding","index":0,"embedding":[0.5,-1]}],
		"usage":{"prompt_tokens":2,"completion_tokens":0,"total_tokens":2}}`
	var got []byte
	p := mock(t, func(w http.ResponseWriter, r *http.Request) {
		got, _ = io.ReadAll(r.Body)
		_, _ = io.WriteString(w, answer)
	})
	for _, input := range []string{`"a"`, `["a","b"]`, `[1,2]`, `[[1],[2]]`} {
		body := `{"model":"e","input":` + input + `,"encoding_format":"float"}`
		var req EmbeddingsRequest
		if err := json.Unmarshal([]byte(body), &req); err != nil {
			t.Fatal(err)
		}
		res, err := p.Embeddings(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		sameJSON(t, got, body)
		out, err := json.Marshal(res)
		if err != nil {
			t.Fatal(err)
		}
		sameJSON(t, out, answer)
	}
	for _, input := range []string{`5`, `[1,"a"]`, `{}`} {
		var in EmbeddingInput
		if err := json.Unmarshal([]byte(input), &in); err == nil {
			t.Errorf("%s accepted", input)
		}
	}
}

func chunk(content string) string {
	return fmt.Sprintf(`{"id":"r","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"content":%q},"finish_reason":null}]}`, content)
}

const usageChunk = `{"id":"r","object":"chat.completion.chunk","created":1,"model":"m","choices":[],"usage":{"prompt_tokens":1,"completion_tokens":2,"total_tokens":3}}`

func sse(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, body)
	}
}

func read(t *testing.T, p Provider) (chunks []*ChatChunk, err error) {
	t.Helper()
	stream, err := p.ChatStream(context.Background(), ChatRequest{Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := stream.Close(); err != nil {
			t.Error(err)
		}
	}()
	for {
		c, err := stream.Next()
		if err != nil {
			return chunks, err
		}
		chunks = append(chunks, c)
	}
}

func TestStream(t *testing.T) {
	long := strings.Repeat("x", 100_000) // longer than the read buffer
	p := mock(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"stream":true`) {
			t.Errorf("body %s", body)
		}
		multi := strings.Replace(chunk("b"), `"choices"`, "\ndata: \"choices\"", 1)
		sse(": keep alive\n\nevent: message\ndata: "+chunk("a")+"\r\n\r\n\ndata: "+multi+"\n\ndata:"+chunk(long)+
			"\n\ndata: "+usageChunk+"\n\ndata: [DONE]\n\n")(w, r)
	})
	chunks, err := read(t, p)
	if !errors.Is(err, io.EOF) || len(chunks) != 4 {
		t.Fatalf("%d chunks, err %v", len(chunks), err)
	}
	if *chunks[0].Choices[0].Delta.Content != "a" || *chunks[2].Choices[0].Delta.Content != long {
		t.Error("wrong content")
	}
	if chunks[3].Usage.TotalTokens != 3 || len(chunks[3].Choices) != 0 {
		t.Errorf("usage chunk %+v", chunks[3])
	}
	out, err := json.Marshal(chunks[3])
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, out, usageChunk)
}

func TestStreamFailures(t *testing.T) {
	upstream := `data: {"error":{"message":"bad ` + sensitive + `","type":"server_error","code":"overloaded"}}` + "\n\n"
	tests := map[string]struct {
		body string
		ok   func(error) bool
	}{
		"cut without done": {"data: " + chunk("a") + "\n\n", func(err error) bool { return errors.Is(err, io.ErrUnexpectedEOF) }},
		"cut inside event": {"data: " + chunk("a"), func(err error) bool { return errors.Is(err, io.ErrUnexpectedEOF) }},
		"error event": {upstream, func(err error) bool {
			var u *UpstreamError
			return errors.As(err, &u) && u.Code == "overloaded" && strings.Contains(u.Message, sensitive)
		}},
		"bad JSON":   {"data: " + sensitive + "\n\n", func(err error) bool { return errors.Is(err, ErrInvalidResponse) }},
		"huge event": {"data: " + strings.Repeat("x", maxEventBytes+1) + "\n\n", func(err error) bool { return errors.Is(err, ErrInvalidResponse) }},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := read(t, mock(t, sse(tt.body)))
			if !tt.ok(err) || strings.Contains(err.Error(), sensitive) {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestErrors(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		want    string
	}{
		{"error body", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(429)
			_, _ = io.WriteString(w, `{"error":{"message":"`+sensitive+`","type":"rate_limit_error","code":"rate_limit_exceeded"}}`)
		}, "providers: upstream status 429 rate_limit_error rate_limit_exceeded"},
		{"content in code", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(400)
			_, _ = io.WriteString(w, `{"error":{"code":"`+sensitive+`","type":1}}`)
		}, "providers: upstream status 400"},
		{"plain body", func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, sensitive, http.StatusBadGateway)
		}, "providers: upstream status 502"},
		{"redirect is not followed", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://127.0.0.1:1/"+sensitive, http.StatusTemporaryRedirect)
		}, "providers: upstream status 307"},
		{"bad success body", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"created":`+`"`+sensitive+`"}`)
		}, "providers: invalid response from provider"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := mock(t, tt.handler)
			_, err := p.Chat(context.Background(), ChatRequest{})
			if err == nil || err.Error() != tt.want {
				t.Errorf("err = %v, want %s", err, tt.want)
			}
			if _, err := p.ChatStream(context.Background(), ChatRequest{}); tt.name != "bad success body" && err == nil {
				t.Error("stream accepted an error answer")
			}
		})
	}
}

func TestDeadline(t *testing.T) {
	release := make(chan struct{})
	p := mock(t, func(http.ResponseWriter, *http.Request) { <-release })
	defer close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := p.Chat(ctx, ChatRequest{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v", err)
	}
}

func TestHealth(t *testing.T) {
	p := mock(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/models" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"object":"list","data":[{"id":"m","object":"model","created":1,"owned_by":"x"}]}`)
	})
	if latency, err := p.Health(context.Background()); err != nil || latency <= 0 {
		t.Errorf("latency %v, err %v", latency, err)
	}
}

func TestNewOpenAI(t *testing.T) {
	for _, tt := range []struct{ kind, base, want string }{
		{KindOpenAI, "", "https://api.openai.com/v1"},
		{KindOpenAI, "http://proxy/v1", "http://proxy/v1"},
		{KindOllama, "http://ollama:11434/", "http://ollama:11434/v1"},
		{KindOpenAICompatible, "http://vllm/v1", "http://vllm/v1"},
		{KindOllama, "", ""},
		{KindOpenAICompatible, "", ""},
		{"anthropic", "http://x", ""},
	} {
		p, err := NewOpenAI(OpenAIConfig{Kind: tt.kind, BaseURL: tt.base})
		switch {
		case tt.want == "" && err == nil:
			t.Errorf("%s %q accepted", tt.kind, tt.base)
		case tt.want != "" && (err != nil || p.(*openAI).baseURL != tt.want || p.Kind() != tt.kind):
			t.Errorf("%s %q: %v %v", tt.kind, tt.base, p, err)
		}
	}
}
