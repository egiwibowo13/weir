package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	openai "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/modules/policy"
	"github.com/egiwibowo13/weir/internal/modules/privacy"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/config"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
	"github.com/egiwibowo13/weir/internal/platform/db"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

const sensitive = "SENSITIVE-prompt-text"

type fixedProject uuid.UUID

func (p fixedProject) DefaultProjectID(context.Context) (uuid.UUID, error) { return uuid.UUID(p), nil }

// upstream is a mock provider. A prompt of "fail:<status>" makes it fail.
type upstream struct {
	mu   sync.Mutex
	auth string
	body string
}

func (u *upstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	data, _ := io.ReadAll(r.Body)
	u.mu.Lock()
	u.auth, u.body = r.Header.Get("Authorization"), string(data)
	u.mu.Unlock()
	var req struct {
		Stream   bool `json:"stream"`
		Messages []struct {
			Content string `json:"content"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(data, &req)
	prompt := ""
	if len(req.Messages) > 0 {
		prompt = req.Messages[0].Content
	}

	failure := func(status int) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"error":{"message":"provider says `+sensitive+`","type":"some_error"}}`)
	}
	switch {
	case prompt == "fail:400":
		failure(400)
	case prompt == "fail:401":
		failure(401)
	case prompt == "fail:429":
		failure(429)
	case prompt == "fail:500":
		failure(500)
	case r.URL.Path == "/embeddings":
		_, _ = io.WriteString(w, `{"object":"list","model":"vendor","data":[{"object":"embedding","index":0,"embedding":[0.5,1]}],"usage":{"prompt_tokens":1,"completion_tokens":0,"total_tokens":1}}`)
	case req.Stream:
		for _, part := range []string{"hel", "lo"} {
			_, _ = io.WriteString(w, `data: {"id":"r","object":"chat.completion.chunk","created":1,"model":"vendor","choices":[{"index":0,"delta":{"content":"`+part+`"},"finish_reason":null}]}`+"\n\n")
			w.(http.Flusher).Flush()
		}
		if prompt == "cut" {
			return
		}
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	default:
		_, _ = io.WriteString(w, `{"id":"r","object":"chat.completion","created":1,"model":"vendor","choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"hello"}}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`)
	}
}

type env struct {
	db   *db.DB
	url  string
	key  string
	mock *upstream
	logs *strings.Builder
}

type syncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

func setup(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	project := uuid.Must(uuid.NewV7())
	if _, err := database.Pool.Exec(ctx, `insert into projects (id, name) values ($1, 'default')`, project); err != nil {
		t.Fatal(err)
	}
	cipher, err := crypto.NewCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}

	mock := &upstream{}
	provider := httptest.NewServer(mock)
	t.Cleanup(provider.Close)
	catalogModule := catalog.New(catalog.Deps{DB: database, Crypto: cipher})
	timeout, retries := 5000, 0
	err = catalogModule.Service().SyncFile(ctx, catalog.FileCatalog{
		Providers: map[string]config.Provider{
			"mock": {Kind: "openai_compatible", BaseURL: provider.URL, APIKey: "sk-provider", Posture: config.Posture{ZeroRetention: "not_set", TrainingUse: "unknown"}},
			"dead": {Kind: "openai_compatible", BaseURL: "http://127.0.0.1:1", Posture: config.Posture{ZeroRetention: "not_set", TrainingUse: "unknown"}},
		},
		Models: map[string]config.Model{
			"m":     {Provider: "mock", Model: "vendor-model", DisplayName: "M", MaxClass: "internal"},
			"gone":  {Provider: "dead", Model: "x", DisplayName: "Gone", MaxClass: "internal"},
			"extra": {Provider: "mock", Model: "extra-model", DisplayName: "Extra", MaxClass: "internal"},
		},
		Routes: map[string]config.Route{
			"chat_default": {Primary: "m", TimeoutMS: &timeout, MaxRetries: &retries},
			"chat_dead":    {Primary: "gone", TimeoutMS: &timeout, MaxRetries: &retries},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	appsModule := apps.New(apps.Deps{DB: database, Crypto: cipher, Projects: fixedProject(project)})
	admin := chi.NewRouter()
	appsModule.Routes(admin)
	create := func(path, body string) map[string]any {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		admin.ServeHTTP(rec, req)
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != 201 {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
		}
		return out
	}
	app := create("/applications", `{"name":"App","mode":"balanced"}`)
	key := create("/applications/"+app["id"].(string)+"/keys", `{"name":"k","kind":"test"}`)

	logs := &strings.Builder{}
	logger := slog.New(slog.NewJSONHandler(&syncWriter{w: logs}, nil))
	privacyModule := privacy.New(privacy.Deps{DB: database, Clock: clock.System{}})
	policyModule := policy.New(policy.Deps{DB: database, Clock: clock.System{}, Catalog: catalogModule.Service(), Privacy: privacyModule.Service()})
	g := New(Deps{Apps: appsModule.Service(), Catalog: catalogModule.Service(), Privacy: privacyModule.Service(), Policy: policyModule.Service(), Logger: logger})
	r := chi.NewRouter()
	r.Use(httpx.RequestID, httpx.Log(logger))
	r.Route("/v1", g.Routes)
	server := httptest.NewServer(r)
	t.Cleanup(server.Close)
	return &env{db: database, url: server.URL + "/v1", key: key["key"].(string), mock: mock, logs: logs}
}

func (e *env) client() openai.Client {
	return openai.NewClient(option.WithBaseURL(e.url), option.WithAPIKey(e.key), option.WithMaxRetries(0))
}

func params(model, prompt string) openai.ChatCompletionNewParams {
	return openai.ChatCompletionNewParams{Model: model, Messages: []openai.ChatCompletionMessageParamUnion{openai.UserMessage(prompt)}}
}

func apiError(t *testing.T, err error, status int, code string) *openai.Error {
	t.Helper()
	var apiErr *openai.Error
	if !errors.As(err, &apiErr) || apiErr.StatusCode != status || apiErr.Code != code {
		t.Errorf("err = %v, want %d %s", err, status, code)
		return &openai.Error{}
	}
	return apiErr
}

func TestEndToEnd(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	client := e.client()

	t.Run("chat", func(t *testing.T) {
		var res *http.Response
		out, err := client.Chat.Completions.New(ctx, params("chat_default", sensitive), option.WithResponseInto(&res))
		if err != nil {
			t.Fatal(err)
		}
		if out.Choices[0].Message.Content != "hello" || out.Usage.TotalTokens != 2 {
			t.Errorf("response %+v", out)
		}
		if res.Header.Get("X-Weir-Decision") != "allowed" || len(res.Header.Get("X-Weir-Request-Id")) != 26 || res.Header.Get("X-Weir-Data-Class") != "public" {
			t.Errorf("headers %v", res.Header)
		}
		// The provider gets its own key and model name, never the Weir key.
		if e.mock.auth != "Bearer sk-provider" || !strings.Contains(e.mock.body, `"model":"vendor-model"`) || strings.Contains(e.mock.body, e.key) {
			t.Errorf("upstream got %s %s", e.mock.auth, e.mock.body)
		}
	})

	stream := func(prompt string) (string, error) {
		s := client.Chat.Completions.NewStreaming(ctx, params("chat_default", prompt))
		defer func() { _ = s.Close() }()
		text := ""
		for s.Next() {
			if choices := s.Current().Choices; len(choices) > 0 {
				text += choices[0].Delta.Content
			}
		}
		return text, s.Err()
	}

	t.Run("stream", func(t *testing.T) {
		if text, err := stream("hi"); err != nil || text != "hello" {
			t.Errorf("%q %v", text, err)
		}
	})

	t.Run("stream cut by the provider raises an error", func(t *testing.T) {
		// Balanced mode holds the answer until it is checked, so none of it was sent.
		if text, err := stream("cut"); err == nil || text != "" {
			t.Errorf("%q %v", text, err)
		}
	})

	t.Run("embeddings", func(t *testing.T) {
		out, err := client.Embeddings.New(ctx, openai.EmbeddingNewParams{
			Model: "chat_default", Input: openai.EmbeddingNewParamsInputUnion{OfString: openai.String("hi")},
		})
		if err != nil || len(out.Data) != 1 || out.Data[0].Embedding[1] != 1 {
			t.Errorf("%+v %v", out, err)
		}
	})

	t.Run("models", func(t *testing.T) {
		page, err := client.Models.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, m := range page.Data {
			ids = append(ids, m.ID)
		}
		if strings.Join(ids, ",") != "chat_dead,chat_default" {
			t.Errorf("models %v", ids)
		}
	})

	t.Run("a model the application was not given", func(t *testing.T) {
		// No default route and no models: auto and every model name are refused.
		for _, name := range []string{"auto", "m", "vendor-model", "extra", "extra-model"} {
			_, err := client.Chat.Completions.New(ctx, params(name, "hi"))
			_ = apiError(t, err, 404, "route_not_found")
		}
		// A route name still works, as before.
		if _, err := client.Chat.Completions.New(ctx, params("chat_default", "hi")); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("auto and the models of an application", func(t *testing.T) {
		// A new environment, because the key of the first one is cached.
		other := setup(t)
		if _, err := other.db.Pool.Exec(ctx, `update applications set default_route_id = (select id from routes where name = 'chat_default')`); err != nil {
			t.Fatal(err)
		}
		client := other.client()
		sends := map[string]string{
			"auto": "vendor-model", "chat_default": "vendor-model", // the default route
			"m": "vendor-model", "vendor-model": "vendor-model", // its model, without being given
		}
		for name, want := range sends {
			other.mock.body = ""
			if _, err := client.Chat.Completions.New(ctx, params(name, "hi")); err != nil {
				t.Fatalf("model %q: %v", name, err)
			}
			if !strings.Contains(other.mock.body, `"model":"`+want+`"`) {
				t.Errorf("model %q: upstream got %s", name, other.mock.body)
			}
		}
		// Another model is refused until it is given, and a typo never matches.
		for _, name := range []string{"extra", "extra-model", "autoo"} {
			_, err := client.Chat.Completions.New(ctx, params(name, "hi"))
			_ = apiError(t, err, 404, "route_not_found")
		}
	})

	t.Run("a model that was given", func(t *testing.T) {
		given := setup(t)
		if _, err := given.db.Pool.Exec(ctx, `insert into application_models (application_id, model_id) select a.id, m.id from applications a, models m where m.slug = 'extra'`); err != nil {
			t.Fatal(err)
		}
		givenClient := given.client()
		for _, name := range []string{"extra", "extra-model"} {
			given.mock.body = ""
			if _, err := givenClient.Chat.Completions.New(ctx, params(name, "hi")); err != nil {
				t.Fatalf("model %q: %v", name, err)
			}
			if !strings.Contains(given.mock.body, `"model":"extra-model"`) {
				t.Errorf("model %q: upstream got %s", name, given.mock.body)
			}
		}
		// A model that was not given stays out of reach.
		_, err := givenClient.Chat.Completions.New(ctx, params("vendor-model", "hi"))
		_ = apiError(t, err, 404, "route_not_found")
	})

	t.Run("errors", func(t *testing.T) {
		_, err := client.Chat.Completions.New(ctx, params("nope", "hi"))
		_ = apiError(t, err, 404, "route_not_found")

		_, err = client.Chat.Completions.New(ctx, params("chat_default", "fail:400"))
		if got := apiError(t, err, 400, "upstream_rejected"); !strings.Contains(got.Message, "provider says") {
			t.Errorf("message %q", got.Message)
		}
		for prompt, want := range map[string]struct {
			status int
			code   string
		}{"fail:401": {502, "upstream_unavailable"}, "fail:429": {429, "rate_limited"}, "fail:500": {502, "upstream_unavailable"}} {
			_, err := client.Chat.Completions.New(ctx, params("chat_default", prompt))
			if got := apiError(t, err, want.status, want.code); strings.Contains(got.Message, sensitive) {
				t.Errorf("%s: provider message passed on", prompt)
			}
		}
		_, err = client.Chat.Completions.New(ctx, params("chat_dead", "hi"))
		_ = apiError(t, err, 502, "upstream_unavailable")
		_, err = stream("fail:500")
		_ = apiError(t, err, 502, "upstream_unavailable")

		bad := openai.NewClient(option.WithBaseURL(e.url), option.WithAPIKey("wr_test_"+strings.Repeat("0", 32)), option.WithMaxRetries(0))
		_, err = bad.Chat.Completions.New(ctx, params("chat_default", "hi"))
		_ = apiError(t, err, 401, "invalid_api_key")
		_, err = bad.Models.List(ctx)
		_ = apiError(t, err, 401, "invalid_api_key")
	})

	t.Run("bad requests", func(t *testing.T) {
		send := func(method, path, body string) (int, string) {
			req, err := http.NewRequest(method, e.url+path, strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+e.key)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = res.Body.Close() }()
			data, _ := io.ReadAll(res.Body)
			return res.StatusCode, string(data)
		}
		for _, tt := range []struct {
			method, path, body string
			status             int
			code               string
		}{
			{"POST", "/chat/completions", sensitive, 400, "invalid_request"},
			{"POST", "/chat/completions", `{"messages":[{"role":"user","content":"x"}]}`, 400, "invalid_request"},
			{"POST", "/chat/completions", `{"model":"m","messages":[]}`, 400, "invalid_request"},
			{"POST", "/embeddings", `{"model":"m"}`, 400, "invalid_request"},
			{"POST", "/embeddings", `{"input":"x"}`, 400, "invalid_request"},
			{"POST", "/embeddings", `{`, 400, "invalid_request"},
			{"POST", "/embeddings", `{"model":"nope","input":"x"}`, 404, "route_not_found"},
			{"POST", "/chat/completions", strings.Repeat(" ", maxBody+1), 413, "request_too_large"},
			{"GET", "/chat/completions", "", 405, "method_not_allowed"},
			{"GET", "/nothing", "", 404, "not_found"},
		} {
			status, body := send(tt.method, tt.path, tt.body)
			if status != tt.status || !strings.Contains(body, `"code":"`+tt.code+`"`) || strings.Contains(body, sensitive) {
				t.Errorf("%s %s: %d %.200s", tt.method, tt.path, status, body)
			}
		}
	})

	// Neither prompts, provider messages nor keys may be logged.
	logs := e.logs.String()
	for _, secret := range []string{sensitive, e.key, "sk-provider"} {
		if strings.Contains(logs, secret) {
			t.Errorf("logs contain %q", secret)
		}
	}
	if !strings.Contains(logs, "data plane request failed") {
		t.Error("failures are not logged")
	}
}
