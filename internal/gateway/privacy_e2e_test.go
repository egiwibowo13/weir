package gateway

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/modules/policy"
	"github.com/egiwibowo13/weir/internal/modules/privacy"
	"github.com/egiwibowo13/weir/internal/modules/usage"
	"github.com/egiwibowo13/weir/internal/platform/cache"
	"github.com/egiwibowo13/weir/internal/platform/clock"
	"github.com/egiwibowo13/weir/internal/platform/config"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
	"github.com/egiwibowo13/weir/internal/platform/db"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

var anyToken = regexp.MustCompile(`<<[A-Z_]+_[0-9a-f]{8}>>`)

// echo is a provider that answers with what it received, so that a restored
// answer shows the tokens were put back.
type echo struct {
	mu      sync.Mutex
	body    string
	usage   string // added to answers, when set
	fail    int    // status to answer with instead, when set
	say     string // added to the text of answers, when set
	sayArgs string // an extra value in the arguments of the call, when set
	// noStreamOptions refuses stream_options, as some compatible servers do.
	noStreamOptions bool
}

func (e *echo) failWith(status int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.fail = status
}

func (e *echo) refuseStreamOptions() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.noStreamOptions = true
}

func (e *echo) received() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := e.body
	e.body = ""
	return out
}

func (e *echo) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	data, _ := io.ReadAll(r.Body)
	e.mu.Lock()
	e.body = string(data)
	fail := e.fail
	if e.noStreamOptions && strings.Contains(e.body, `"stream_options"`) {
		fail = http.StatusBadRequest
	}
	e.mu.Unlock()
	if fail != 0 {
		w.WriteHeader(fail)
		_, _ = io.WriteString(w, `{"error":{"message":"down","type":"server_error"}}`)
		return
	}
	if r.URL.Path == "/embeddings" {
		_, _ = io.WriteString(w, `{"object":"list","model":"v","data":[{"object":"embedding","index":0,"embedding":[1]}]}`)
		return
	}
	var req struct {
		Stream        bool `json:"stream"`
		StreamOptions struct {
			IncludeUsage bool `json:"include_usage"`
		} `json:"stream_options"`
		Messages []struct {
			Content any `json:"content"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(data, &req)
	text, _ := req.Messages[len(req.Messages)-1].Content.(string)
	e.mu.Lock()
	text += e.say
	more := ""
	if e.sayArgs != "" {
		more = `,"cc":"` + e.sayArgs + `"`
	}
	e.mu.Unlock()
	token := anyToken.FindString(text)
	args, _ := json.Marshal(`{"to":"` + token + `"` + more + `}`)
	content, _ := json.Marshal(text)
	if !req.Stream {
		_, _ = io.WriteString(w, `{"id":"r","object":"chat.completion","created":1,"model":"v","choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":`+
			string(content)+`,"tool_calls":[{"id":"c1","type":"function","function":{"name":"send","arguments":`+string(args)+`}}]}}]`+e.usage+`}`)
		return
	}
	send := func(delta any, finish string) {
		chunk, _ := json.Marshal(map[string]any{"id": "r", "object": "chat.completion.chunk", "created": 1, "model": "v",
			"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": nil}}})
		_, _ = io.WriteString(w, "data: "+string(chunk)+"\n\n")
	}
	// Both texts are cut every 5 bytes, which splits every token. The stream
	// never says it finished, so the end of it has to flush what is held.
	for i := 0; i < len(text); i += 5 {
		send(map[string]any{"content": text[i:min(i+5, len(text))]}, "")
	}
	arguments := `{"to":"` + token + `"` + more + `}`
	for i := 0; i < len(arguments); i += 5 {
		send(map[string]any{"tool_calls": []any{map[string]any{"index": 0, "function": map[string]any{"arguments": arguments[i:min(i+5, len(arguments))]}}}}, "")
	}
	send(map[string]any{"content": " <<EMA"}, "")
	if req.StreamOptions.IncludeUsage && e.usage != "" {
		_, _ = io.WriteString(w, `data: {"id":"r","object":"chat.completion.chunk","created":1,"model":"v","choices":[]`+e.usage+"}\n\n")
	}
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
}

type privacyEnv struct {
	url          string
	keys         map[string]string // by mode
	cloud, local *echo
	spare        *echo // a second cloud provider, used as fallback
	logs         *strings.Builder
	registry     *prometheus.Registry
	database     *db.DB
	serve        func(usage.Limiter) string
	recorder     usage.Recorder // of the instances started next
	budgets      usage.Budgets  // of the instances started next
	// wrap changes the privacy service of the instances started next.
	wrap func(privacy.Service) privacy.Service
	// flush stops the audit writer once all queued events are stored.
	flush func()
}

type reply struct {
	status int
	header http.Header
	body   string
}

func privacySetup(t *testing.T, ner config.NER) *privacyEnv {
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
	e := &privacyEnv{keys: map[string]string{}, cloud: &echo{}, local: &echo{}, spare: &echo{}, logs: &strings.Builder{}, registry: prometheus.NewRegistry()}
	cloud, local, spare := httptest.NewServer(e.cloud), httptest.NewServer(e.local), httptest.NewServer(e.spare)
	t.Cleanup(cloud.Close)
	t.Cleanup(spare.Close)
	t.Cleanup(local.Close)

	catalogModule := catalog.New(catalog.Deps{DB: database, Crypto: cipher})
	timeout, retries := 5000, 0
	err = catalogModule.Service().SyncFile(ctx, catalog.FileCatalog{
		Providers: map[string]config.Provider{
			"cloud": {Kind: "openai_compatible", BaseURL: cloud.URL, Posture: config.Posture{ZeroRetention: "not_set", TrainingUse: "unknown"}},
			"home":  {Kind: "openai_compatible", BaseURL: local.URL, Posture: config.Posture{ZeroRetention: "local_only", TrainingUse: "no"}},
			"spare": {Kind: "openai_compatible", BaseURL: spare.URL, Posture: config.Posture{ZeroRetention: "not_set", TrainingUse: "unknown"}},
		},
		Models: map[string]config.Model{
			"big":    {Provider: "cloud", Model: "v", DisplayName: "Big", MaxClass: "confidential", PriceInPerMTok: "10", PriceOutPerMTok: "30"},
			"llama":  {Provider: "home", Model: "v", DisplayName: "Llama", MaxClass: "restricted"},
			"backup": {Provider: "spare", Model: "v", DisplayName: "Backup", MaxClass: "confidential"},
			"tiny":   {Provider: "spare", Model: "v", DisplayName: "Tiny", MaxClass: "public"},
		},
		Routes: map[string]config.Route{
			"chat":       {Primary: "big", TimeoutMS: &timeout, MaxRetries: &retries},
			"private":    {Primary: "llama", TimeoutMS: &timeout, MaxRetries: &retries},
			"chat_fb":    {Primary: "big", Fallback: "backup", TimeoutMS: &timeout, MaxRetries: &retries},
			"tight_fb":   {Primary: "big", Fallback: "tiny", TimeoutMS: &timeout, MaxRetries: &retries},
			"private_fb": {Primary: "llama", Fallback: "backup", TimeoutMS: &timeout, MaxRetries: &retries},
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
	for _, mode := range []string{"monitor", "balanced", "strict"} {
		app := create("/applications", `{"name":"`+mode+`","mode":"`+mode+`"}`)
		e.keys[mode] = create("/applications/"+app["id"].(string)+"/keys", `{"name":"k","kind":"test"}`)["key"].(string)
	}

	auditModule := audit.New(audit.Deps{DB: database, Registry: e.registry})
	auditCtx, stopAudit := context.WithCancel(ctx)
	audited := make(chan struct{})
	go func() {
		defer close(audited)
		auditModule.Run(auditCtx)
	}()
	e.database, e.flush = database, func() { stopAudit(); <-audited }
	t.Cleanup(e.flush)
	privacyModule := privacy.New(privacy.Deps{DB: database, Clock: clock.System{}, NER: ner})
	var policyModule *policy.Module
	// Publishing needs Redis only to tell other instances.
	noRedis, err := cache.Open("redis://127.0.0.1:1", prometheus.NewRegistry())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = noRedis.Close() })
	policyModule = policy.New(policy.Deps{DB: database, Cache: noRedis, Clock: clock.System{}, Catalog: catalogModule.Service(), Privacy: privacyModule.Service()})
	blockKeys := "policies: [{name: block_keys, when: {detection: [SECRET_API_KEY]}, then: {action: block, message: Request contains credentials}}]"
	if err := policyModule.Service().SyncFiles(ctx, [][]byte{[]byte(blockKeys)}); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewJSONHandler(&syncWriter{w: e.logs}, nil))
	// serve starts one instance of the gateway on the shared database.
	e.serve = func(limiter usage.Limiter) string {
		g := New(Deps{Apps: appsModule.Service(), Catalog: catalogModule.Service(), Privacy: e.privacy(privacyModule.Service()), Policy: policyModule.Service(), Audit: auditModule.Service(), Limiter: limiter, Usage: e.recorder, Budgets: e.budgets, Logger: logger})
		r := chi.NewRouter()
		r.Use(httpx.RequestID, httpx.Log(logger))
		r.Route("/v1", g.Routes)
		server := httptest.NewServer(r)
		t.Cleanup(server.Close)
		return server.URL + "/v1"
	}
	e.url = e.serve(nil)
	return e
}

func (e *privacyEnv) post(t *testing.T, mode, path, body, class string) reply {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, e.url+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+e.keys[mode])
	if class != "" {
		req.Header.Set(classHeader, class)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return reply{res.StatusCode, res.Header, string(data)}
}

func chat(model, content string) string {
	text, _ := json.Marshal(content)
	return `{"model":"` + model + `","messages":[{"role":"user","content":` + string(text) + `}]}`
}

type answer struct {
	Choices []struct {
		Message, Delta struct {
			Content   string
			ToolCalls []struct {
				Function struct{ Arguments string }
			} `json:"tool_calls"`
		}
	}
}

// read joins the texts of a response, streamed or not.
func read(t *testing.T, body string) (content, arguments string) {
	t.Helper()
	lines := []string{body}
	if strings.HasPrefix(body, "data: ") {
		lines = strings.Split(body, "\n")
	}
	for _, line := range lines {
		line = strings.TrimPrefix(line, "data: ")
		if line == "" || line == "[DONE]" {
			continue
		}
		var a answer
		if err := json.Unmarshal([]byte(line), &a); err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		for _, c := range a.Choices {
			content += c.Message.Content + c.Delta.Content
			for _, call := range append(c.Message.ToolCalls, c.Delta.ToolCalls...) {
				arguments += call.Function.Arguments
			}
		}
	}
	return content, arguments
}

func TestPrivacyEndToEnd(t *testing.T) {
	e := privacySetup(t, config.NER{})
	const (
		email = "rina@contoh.co.id"
		card  = "5500005555555559"
		key   = "AKIAABCDEFGHIJKLMNOP"
	)
	clean := func(t *testing.T, provider string, values ...string) {
		t.Helper()
		for _, v := range values {
			if strings.Contains(provider, v) {
				t.Errorf("the provider got %q in %s", v, provider)
			}
		}
	}
	expect := func(t *testing.T, r reply, status int, decision, class string) {
		t.Helper()
		if r.status != status || r.header.Get(decisionHeader) != decision || r.header.Get(classHeader) != class {
			t.Errorf("%d %q %q %s, want %d %q %q", r.status, r.header.Get(decisionHeader), r.header.Get(classHeader), r.body, status, decision, class)
		}
	}

	t.Run("tokenized there, restored here", func(t *testing.T) {
		for _, stream := range []string{"false", "true"} {
			body := strings.Replace(chat("chat", "mail "+email+" now"), `{`, `{"stream":`+stream+`,`, 1)
			r := e.post(t, "balanced", "/chat/completions", body, "")
			expect(t, r, 200, "masked", "confidential")
			sent := e.cloud.received()
			clean(t, sent, email)
			if !strings.Contains(sent, "EMAIL_") {
				t.Errorf("no token in %s", sent)
			}
			content, arguments := read(t, r.body)
			want := "mail " + email + " now"
			if stream == "true" {
				want += " <<EMA"
			}
			if content != want || arguments != `{"to":"`+email+`"}` {
				t.Errorf("stream %s: %q %q", stream, content, arguments)
			}
		}
	})

	t.Run("every field is read", func(t *testing.T) {
		args, _ := json.Marshal(`{"rekening":"1234567890","note":"line\nbudi@x.io","n":3171014101900001}`)
		body := `{"model":"chat","user":"end-user-7","metadata":{"owner":"a@x.io","nik":3171014101900001,"b@x.io":true},
			"stop":["c@x.io"],"seed":4111111111111,
			"tools":[{"type":"function","function":{"name":"send","description":"mail d@x.io","parameters":{"type":"object","properties":{"to":{"type":"string","enum":["f@x.io"]}},"required":["to"]}}}],
			"messages":[{"role":"system","name":"g@x.io","content":[{"type":"text","text":"h@x.io"}]},
				{"role":"assistant","content":null,"tool_calls":[{"id":"c1","type":"function","function":{"name":"send","arguments":` + string(args) + `}}]},
				{"role":"tool","tool_call_id":"c1","content":"i@x.io"}]}`
		r := e.post(t, "balanced", "/chat/completions", body, "")
		expect(t, r, 200, "masked", "confidential")
		sent := e.cloud.received()
		clean(t, sent, "@x.io", "1234567890", "3171014101900001", "end-user-7", `"name":"g`)
		var forwarded struct {
			Seed     json.Number
			Messages []struct {
				ToolCalls []struct {
					Function struct{ Name, Arguments string }
				} `json:"tool_calls"`
			}
		}
		if err := json.Unmarshal([]byte(sent), &forwarded); err != nil {
			t.Fatalf("%v in %s", err, sent)
		}
		call := forwarded.Messages[1].ToolCalls[0].Function
		if forwarded.Seed != "4111111111111" || call.Name != "send" || !json.Valid([]byte(call.Arguments)) {
			t.Errorf("seed %s, call %+v", forwarded.Seed, call)
		}
	})

	// Ways to carry data in places that look like part of the API.
	t.Run("nothing hides behind the shape of the request", func(t *testing.T) {
		nested, _ := json.Marshal(`{"arguments":"{\"to\":\"n@x.io\"}"}`)
		escaped, _ := json.Marshal(`"a\u0040x.io"`)
		calls := `{"id":"c1","type":"function","function":{"name":"send","arguments":` + string(nested) + `}},` +
			`{"id":"p@x.io","type":"q@x.io","function":{"name":"r@x.io","arguments":` + string(escaped) + `}}`
		body := `{"model":"chat","messages.[].role":"b@x.io","c@x.io":true,"card":3171014101900001,"encoding_format":"d@x.io",
			"tool_choice":"e@x.io","response_format":{"type":"json_schema","json_schema":{"name":"s","schema":{"default":{"type":"f@x.io"},"const":3171014101900001}}},
			"tools":[{"type":"function","function":{"name":"send","parameters":{"properties":{"g@x.io":{"type":"string"}},"required":["g@x.io"]}}}],
			"messages":[{"role":"h@x.io","meta":{"i@x.io":true},"card":3171014101900001,"content":[
				{"type":"text","text":"a","image_url":{"url":"data:text/plain,j@x.io"}},
				{"type":"text","text":"a","file":{"file_data":"k@x.io"},"input_audio":{"data":"l@x.io"}}]},
				{"role":"assistant","tool_calls":[` + calls + `]},
				{"role":"tool","tool_call_id":"m@x.io","content":"ok"}]}`
		r := e.post(t, "balanced", "/chat/completions", body, "")
		expect(t, r, 200, "masked", "confidential")
		sent := e.cloud.received()
		clean(t, sent, "@x.io", "3171014101900001", `\u0040x.io`)
		for _, kept := range []string{`"name":"send"`, `"type":"function"`, `"type":"json_schema"`} {
			if !strings.Contains(sent, kept) {
				t.Errorf("%s is gone from %s", kept, sent)
			}
		}
	})

	t.Run("a long field name is not repeated", func(t *testing.T) {
		name := strings.Repeat("k", 1<<20)
		var c collector
		c.walk(map[string]any{name: []any{"a", "b", "c"}}, "", func(any) {}, nil)
		size := 0
		for _, text := range c.texts() {
			size += len(text)
		}
		if size > 2<<20 {
			t.Errorf("%d bytes to scan", size)
		}
	})

	t.Run("names of functions stay", func(t *testing.T) {
		var c collector
		tree, err := decodeTree([]byte(`{"tools":[{"type":"function","function":{"name":"get_weather"}}]}`))
		if err != nil {
			t.Fatal(err)
		}
		c.walk(tree, "", func(any) {}, nil)
		if len(c.leaves) != 1 || !c.leaves[0].identifier ||
			c.leaves[0].detections([]privacy.Span{{Type: "PERSON", End: 3}}) != nil ||
			c.leaves[0].detections([]privacy.Span{{Type: "PHONE", End: 3}}) == nil {
			t.Errorf("%+v", c.leaves)
		}
	})

	t.Run("equal names after masking keep every value", func(t *testing.T) {
		object := map[string]any{"a": 1, "b": 2, "c": 3}
		next := map[string]int{}
		for _, key := range []string{"a", "b", "c"} {
			rename(object, next, key, "[EMAIL]")
		}
		if len(object) != 3 || object["[EMAIL]"] != 1 || object["[EMAIL] 3"] != 3 {
			t.Errorf("%v", object)
		}
	})

	t.Run("restricted goes to the local model", func(t *testing.T) {
		r := e.post(t, "balanced", "/chat/completions", chat("chat", "card "+card), "")
		expect(t, r, 200, "kept_local", "restricted")
		if e.cloud.received() != "" || !strings.Contains(e.local.received(), card) {
			t.Error("restricted data did not stay local")
		}
		r = e.post(t, "strict", "/chat/completions", chat("chat", "mail "+email), "")
		expect(t, r, 200, "kept_local", "confidential")
		if e.cloud.received() != "" || e.local.received() == "" {
			t.Error("strict sent confidential data to the cloud")
		}
		r = e.post(t, "balanced", "/chat/completions", chat("chat", "hello"), "restricted")
		expect(t, r, 200, "kept_local", "restricted")
		e.local.received()
	})

	t.Run("monitor only logs", func(t *testing.T) {
		r := e.post(t, "monitor", "/chat/completions", chat("chat", "mail "+email), "")
		expect(t, r, 200, "logged_only", "confidential")
		if !strings.Contains(e.cloud.received(), email) {
			t.Error("monitor changed the request")
		}
	})

	t.Run("blocked", func(t *testing.T) {
		for name, tt := range map[string]struct {
			mode, body, class string
			status            int
			code              string
		}{
			// Monitor does not transform, so the model may not receive this.
			"above max class": {"monitor", chat("chat", "card "+card), "", 403, "model_not_allowed_for_data"},
			"bad header":      {"balanced", chat("chat", "hi"), "secret", 400, "invalid_request"},
			"attachment": {"strict", `{"model":"chat","messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"data:image/png;base64,AAAA"}}]}]}`,
				"", 400, "invalid_request"},
			"restricted embeddings": {"balanced", `{"model":"chat","input":"card ` + card + `"}`, "", 403, "model_not_allowed_for_data"},
			"token ids":             {"balanced", `{"model":"chat","input":[1,2,3]}`, "", 400, "invalid_request"},
			"policy, even monitor":  {"monitor", chat("chat", "why does "+key+" fail"), "", 403, "blocked_by_policy"},
		} {
			path := "/chat/completions"
			if strings.Contains(tt.body, `"input"`) {
				path = "/embeddings"
			}
			r := e.post(t, tt.mode, path, tt.body, tt.class)
			policyError := tt.status != 403 || strings.Contains(r.body, `"`+typePolicy+`"`)
			if r.status != tt.status || !policyError || !strings.Contains(r.body, `"`+tt.code+`"`) || e.cloud.received()+e.local.received() != "" {
				t.Errorf("%s: %d %s", name, r.status, r.body)
			}
		}
	})

	t.Run("attachments outside strict", func(t *testing.T) {
		image := "data:image/png;base64,iVBORw0KGgo" + strings.Repeat("Q", 64)
		body := `{"model":"chat","messages":[{"role":"user","content":[{"type":"text","text":"hi"},{"type":"image_url","image_url":{"url":"` + image + `"}}]}]}`
		r := e.post(t, "balanced", "/chat/completions", body, "")
		if sent := e.cloud.received(); r.status != 200 || !strings.Contains(sent, image) {
			t.Errorf("%d %s", r.status, sent)
		}
		if !strings.Contains(e.logs.String(), warnAttachment) {
			t.Error("no warning")
		}
	})

	t.Run("embeddings", func(t *testing.T) {
		r := e.post(t, "balanced", "/embeddings", `{"model":"chat","input":["`+email+`"],"user":"end-user-7"}`, "")
		expect(t, r, 200, "masked", "confidential")
		clean(t, e.cloud.received(), email, "end-user-7")
	})

	// Nothing sensitive may reach the logs, the audit events or the metrics.
	e.flush()
	events, err := e.database.Pool.Query(context.Background(), `select row_to_json(a)::text from audit_events a`)
	if err != nil {
		t.Fatal(err)
	}
	defer events.Close()
	var stored strings.Builder
	for events.Next() {
		var row string
		if err := events.Scan(&row); err != nil {
			t.Fatal(err)
		}
		stored.WriteString(row)
	}
	if err := events.Err(); err != nil || stored.Len() == 0 {
		t.Fatalf("audit events: %d bytes, %v", stored.Len(), err)
	}
	families, err := e.registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	var metrics strings.Builder
	for _, family := range families {
		metrics.WriteString(family.String())
	}
	for _, secret := range []string{email, card, key, "end-user-7", "3171014101900001"} {
		for name, sink := range map[string]string{"logs": e.logs.String(), "audit": stored.String(), "metrics": metrics.String()} {
			if strings.Contains(sink, secret) {
				t.Errorf("%s hold %q", name, secret)
			}
		}
	}
}

// TestPrivacyCheckFails runs with a NER service that is down.
func TestPrivacyCheckFails(t *testing.T) {
	e := privacySetup(t, config.NER{Enabled: true, URL: "http://127.0.0.1:1", TimeoutMS: 200})
	r := e.post(t, "strict", "/chat/completions", chat("chat", "hello"), "")
	if r.status != 503 || !strings.Contains(r.body, `"privacy_check_unavailable"`) || e.cloud.received() != "" {
		t.Errorf("strict: %d %s", r.status, r.body)
	}
	// Balanced goes on with what the other detectors found, and warns.
	r = e.post(t, "balanced", "/chat/completions", chat("chat", "mail rina@contoh.co.id"), "")
	if sent := e.cloud.received(); r.status != 200 || strings.Contains(sent, "rina@") || sent == "" {
		t.Errorf("balanced: %d %s", r.status, sent)
	}
	if !strings.Contains(e.logs.String(), policy.WarningCheckFailed) {
		t.Error("no warning")
	}
}

func (e *privacyEnv) privacy(s privacy.Service) privacy.Service {
	if e.wrap != nil {
		return e.wrap(s)
	}
	return s
}
