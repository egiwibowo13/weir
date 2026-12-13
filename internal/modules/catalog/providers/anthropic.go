package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	anthropicBaseURL = "https://api.anthropic.com"
	// anthropicVersion rejects temperature, top_p and top_k on every model, so
	// the adapter never sends them.
	anthropicVersion = "2026-10-21"
	// The API requires max_tokens. These apply when the caller sets none.
	defaultMaxTokens       = 16_000
	defaultStreamMaxTokens = 64_000
)

// AnthropicConfig configures the Anthropic provider.
type AnthropicConfig struct {
	BaseURL string // server address without /v1, empty means the Anthropic API
	APIKey  string
	Client  *http.Client // nil uses NewHTTPClient
}

type anthropic struct{ http *openAI }

// NewAnthropic returns the adapter for the Anthropic Messages API.
func NewAnthropic(cfg AnthropicConfig) Provider {
	// A trailing /v1 is accepted, as OpenAI compatible base URLs carry it.
	base := strings.TrimSuffix(strings.TrimRight(cfg.BaseURL, "/"), "/v1")
	if base == "" {
		base = anthropicBaseURL
	}
	client := cfg.Client
	if client == nil {
		client = NewHTTPClient()
	}
	return &anthropic{http: &openAI{
		kind: KindAnthropic, baseURL: base + "/v1", client: client,
		authorize: func(h http.Header) {
			h.Set("x-api-key", cfg.APIKey)
			h.Set("anthropic-version", anthropicVersion)
		},
	}}
}

// Kind implements Provider.
func (p *anthropic) Kind() string { return KindAnthropic }

// Chat implements Provider.
func (p *anthropic) Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	body, err := toAnthropic(req, false)
	if err != nil {
		return nil, err
	}
	var out anthropicMessage
	if err := p.http.call(ctx, http.MethodPost, "/messages", body, &out); err != nil {
		return nil, err
	}
	return fromAnthropic(out, time.Now().Unix()), nil
}

// ChatStream implements Provider.
func (p *anthropic) ChatStream(ctx context.Context, req ChatRequest) (ChatStream, error) {
	body, err := toAnthropic(req, true)
	if err != nil {
		return nil, err
	}
	res, err := p.http.send(ctx, http.MethodPost, "/messages", body)
	if err != nil {
		return nil, err
	}
	return &anthropicStream{
		sseReader:    newSSEReader(res.Body),
		created:      time.Now().Unix(),
		includeUsage: req.StreamOptions != nil && req.StreamOptions.IncludeUsage,
		tools:        map[int]*streamTool{},
	}, nil
}

// Embeddings implements Provider.
func (p *anthropic) Embeddings(context.Context, EmbeddingsRequest) (*EmbeddingsResponse, error) {
	return nil, &UnsupportedError{Reason: "this provider has no embeddings"}
}

// Health implements Provider by listing models, which costs nothing.
func (p *anthropic) Health(ctx context.Context) (time.Duration, error) {
	start := time.Now()
	var out struct {
		Data []struct{} `json:"data"`
	}
	err := p.http.call(ctx, http.MethodGet, "/models?limit=1", nil, &out)
	return time.Since(start), err
}

// ---- request

type anthropicRequest struct {
	Model         string             `json:"model"`
	MaxTokens     int                `json:"max_tokens"`
	System        []anthropicBlock   `json:"system,omitempty"`
	Messages      []anthropicTurn    `json:"messages"`
	Stream        bool               `json:"stream,omitempty"`
	StopSequences []string           `json:"stop_sequences,omitempty"`
	Tools         []anthropicTool    `json:"tools,omitempty"`
	ToolChoice    *anthropicChoice   `json:"tool_choice,omitempty"`
	OutputConfig  *anthropicOutputCf `json:"output_config,omitempty"`
}

type anthropicTurn struct {
	Role    string           `json:"role"`
	Content []anthropicBlock `json:"content"`
}

type anthropicBlock struct {
	Type      string           `json:"type"`
	Text      string           `json:"text,omitempty"`
	Source    *anthropicSource `json:"source,omitempty"`
	ID        string           `json:"id,omitempty"`
	Name      string           `json:"name,omitempty"`
	Input     json.RawMessage  `json:"input,omitempty"`
	ToolUseID string           `json:"tool_use_id,omitempty"`
	Content   []anthropicBlock `json:"content,omitempty"`
}

type anthropicSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type,omitempty"`
	Data      string `json:"data,omitempty"`
	URL       string `json:"url,omitempty"`
}

type anthropicTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"input_schema"`
	Strict      bool            `json:"strict,omitempty"`
}

type anthropicChoice struct {
	Type                   string `json:"type"`
	Name                   string `json:"name,omitempty"`
	DisableParallelToolUse bool   `json:"disable_parallel_tool_use,omitempty"`
}

type anthropicOutputCf struct {
	Format anthropicFormat `json:"format"`
}

type anthropicFormat struct {
	Type   string          `json:"type"`
	Schema json.RawMessage `json:"schema"`
}

func unsupported(reason string) error { return &UnsupportedError{Reason: reason} }

// toAnthropic converts a request. Parameters without a counterpart that only
// tune the output are dropped. Those that would change what the caller receives
// are refused. The user field is dropped, as it may hold personal data.
func toAnthropic(req ChatRequest, stream bool) (*anthropicRequest, error) {
	out := &anthropicRequest{Model: req.Model, Stream: stream, MaxTokens: defaultMaxTokens}
	if stream {
		out.MaxTokens = defaultStreamMaxTokens
	}
	if req.MaxTokens != nil {
		out.MaxTokens = *req.MaxTokens
	}
	if req.MaxCompletionTokens != nil {
		out.MaxTokens = *req.MaxCompletionTokens
	}
	if n, ok := req.Extra["n"]; ok && string(n) != "1" && string(n) != "null" {
		return nil, unsupported("n other than 1 is not supported by this provider")
	}

	var err error
	if out.System, out.Messages, err = toTurns(req.Messages); err != nil {
		return nil, err
	}
	if out.StopSequences, err = toStop(req.Stop); err != nil {
		return nil, err
	}
	if err := out.setTools(req); err != nil {
		return nil, err
	}
	if out.OutputConfig, err = toOutputConfig(req.ResponseFormat); err != nil {
		return nil, err
	}
	return out, nil
}

// toTurns moves system messages to the system field and tool results into user
// turns. Neighbours with the same role share a turn, which keeps the results of
// parallel tool calls together.
func toTurns(messages []Message) (system []anthropicBlock, turns []anthropicTurn, err error) {
	add := func(role string, blocks ...anthropicBlock) {
		if len(blocks) == 0 {
			return
		}
		if n := len(turns); n > 0 && turns[n-1].Role == role {
			turns[n-1].Content = append(turns[n-1].Content, blocks...)
			return
		}
		turns = append(turns, anthropicTurn{Role: role, Content: blocks})
	}
	for _, m := range messages {
		blocks, err := toBlocks(m.Content)
		if err != nil {
			return nil, nil, err
		}
		switch m.Role {
		case "system", "developer":
			for _, b := range blocks {
				if b.Type != "text" {
					return nil, nil, unsupported("system messages can only hold text")
				}
				system = append(system, b)
			}
		case "user":
			add("user", blocks...)
		case "assistant":
			if m.Refusal != nil && *m.Refusal != "" {
				blocks = append(blocks, anthropicBlock{Type: "text", Text: *m.Refusal})
			}
			for _, call := range m.ToolCalls {
				input, err := toInput(call.Function.Arguments)
				if err != nil {
					return nil, nil, err
				}
				blocks = append(blocks, anthropicBlock{Type: "tool_use", ID: call.ID, Name: call.Function.Name, Input: input})
			}
			add("assistant", blocks...)
		case "tool":
			add("user", anthropicBlock{Type: "tool_result", ToolUseID: m.ToolCallID, Content: blocks})
		default:
			return nil, nil, unsupported("this message role is not supported by this provider")
		}
	}
	return system, turns, nil
}

// toBlocks converts message content. Empty text is left out, as the API
// rejects empty text blocks.
func toBlocks(c Content) ([]anthropicBlock, error) {
	if c.Text != nil {
		if *c.Text == "" {
			return nil, nil
		}
		return []anthropicBlock{{Type: "text", Text: *c.Text}}, nil
	}
	var out []anthropicBlock
	for _, part := range c.Parts {
		switch part.Type {
		case "text":
			if part.Text != nil && *part.Text != "" {
				out = append(out, anthropicBlock{Type: "text", Text: *part.Text})
			}
		case "image_url":
			source, err := toImage(part.Extra["image_url"])
			if err != nil {
				return nil, err
			}
			out = append(out, anthropicBlock{Type: "image", Source: source})
		default:
			return nil, unsupported("only text and image parts are supported by this provider")
		}
	}
	return out, nil
}

func toImage(raw json.RawMessage) (*anthropicSource, error) {
	var image struct {
		URL string `json:"url"`
	}
	invalid := unsupported("image_url must be an http URL or a base64 data URL")
	if json.Unmarshal(raw, &image) != nil {
		return nil, invalid
	}
	if strings.HasPrefix(image.URL, "https://") || strings.HasPrefix(image.URL, "http://") {
		return &anthropicSource{Type: "url", URL: image.URL}, nil
	}
	rest, isData := strings.CutPrefix(image.URL, "data:")
	mediaType, data, isBase64 := strings.Cut(rest, ";base64,")
	if !isData || !isBase64 || mediaType == "" || data == "" {
		return nil, invalid
	}
	return &anthropicSource{Type: "base64", MediaType: mediaType, Data: data}, nil
}

// toInput turns the JSON string of OpenAI tool arguments into an object.
func toInput(arguments string) (json.RawMessage, error) {
	if strings.TrimSpace(arguments) == "" {
		return json.RawMessage("{}"), nil
	}
	var object map[string]json.RawMessage
	if json.Unmarshal([]byte(arguments), &object) != nil || object == nil {
		return nil, unsupported("tool call arguments must be a JSON object")
	}
	return json.RawMessage(arguments), nil
}

func toStop(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var one string
	if json.Unmarshal(raw, &one) == nil {
		if one == "" {
			return nil, nil
		}
		return []string{one}, nil
	}
	var many []string
	if json.Unmarshal(raw, &many) != nil {
		return nil, unsupported("stop must be a string or a list of strings")
	}
	return many, nil
}

func (r *anthropicRequest) setTools(req ChatRequest) error {
	for _, tool := range req.Tools {
		if tool.Type != "function" {
			return unsupported("only function tools are supported by this provider")
		}
		schema := tool.Function.Parameters
		if len(schema) == 0 {
			schema = json.RawMessage(`{"type":"object"}`)
		}
		r.Tools = append(r.Tools, anthropicTool{
			Name: tool.Function.Name, Description: tool.Function.Description, InputSchema: schema,
			Strict: string(tool.Function.Extra["strict"]) == "true",
		})
	}
	if len(r.Tools) == 0 {
		return nil
	}

	choice := &anthropicChoice{Type: "auto"}
	if len(req.ToolChoice) > 0 && string(req.ToolChoice) != "null" {
		var mode string
		var named struct {
			Function struct {
				Name string `json:"name"`
			} `json:"function"`
		}
		switch {
		case json.Unmarshal(req.ToolChoice, &mode) == nil && (mode == "auto" || mode == "none"):
			choice.Type = mode
		case mode == "required":
			choice.Type = "any"
		case json.Unmarshal(req.ToolChoice, &named) == nil && named.Function.Name != "":
			choice.Type, choice.Name = "tool", named.Function.Name
		default:
			return unsupported("tool_choice is not valid")
		}
	}
	choice.DisableParallelToolUse = choice.Type != "none" && string(req.Extra["parallel_tool_calls"]) == "false"
	if choice.Type != "auto" || choice.DisableParallelToolUse {
		r.ToolChoice = choice
	}
	return nil
}

func toOutputConfig(raw json.RawMessage) (*anthropicOutputCf, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var format struct {
		Type       string `json:"type"`
		JSONSchema struct {
			Schema json.RawMessage `json:"schema"`
		} `json:"json_schema"`
	}
	if err := json.Unmarshal(raw, &format); err == nil {
		switch {
		case format.Type == "text":
			return nil, nil
		case format.Type == "json_schema" && len(format.JSONSchema.Schema) > 0:
			return &anthropicOutputCf{Format: anthropicFormat{Type: "json_schema", Schema: format.JSONSchema.Schema}}, nil
		}
	}
	return nil, unsupported("response_format must be text or json_schema for this provider")
}

// ---- response

type anthropicUsage struct {
	InputTokens         int `json:"input_tokens"`
	CacheCreationTokens int `json:"cache_creation_input_tokens"`
	CacheReadTokens     int `json:"cache_read_input_tokens"`
	OutputTokens        int `json:"output_tokens"`
}

type anthropicMessage struct {
	ID         string           `json:"id"`
	Model      string           `json:"model"`
	Content    []anthropicBlock `json:"content"`
	StopReason string           `json:"stop_reason"`
	Usage      anthropicUsage   `json:"usage"`
}

// usage counts cached tokens as prompt tokens, as OpenAI does.
func (u anthropicUsage) openAI() *Usage {
	prompt := u.InputTokens + u.CacheCreationTokens + u.CacheReadTokens
	out := &Usage{PromptTokens: prompt, CompletionTokens: u.OutputTokens, TotalTokens: prompt + u.OutputTokens}
	if u.CacheReadTokens > 0 {
		out.Extra = Extra{"prompt_tokens_details": json.RawMessage(fmt.Sprintf(`{"cached_tokens":%d}`, u.CacheReadTokens))}
	}
	return out
}

func finishReason(stop string) string {
	switch stop {
	case "max_tokens", "model_context_window_exceeded":
		return "length"
	case "tool_use":
		return "tool_calls"
	case "refusal":
		return "content_filter"
	}
	return "stop"
}

// fromAnthropic converts an answer. Thinking blocks have no OpenAI form and are
// left out.
func fromAnthropic(in anthropicMessage, created int64) *ChatResponse {
	message := Message{Role: "assistant", Content: Content{Null: true}}
	var text strings.Builder
	for _, block := range in.Content {
		switch block.Type {
		case "text":
			text.WriteString(block.Text)
		case "tool_use":
			message.ToolCalls = append(message.ToolCalls, ToolCall{
				ID: block.ID, Type: "function",
				Function: FunctionCall{Name: block.Name, Arguments: string(block.Input)},
			})
		}
	}
	if s := text.String(); s != "" {
		message.Content = Content{Text: &s}
	}
	finish := finishReason(in.StopReason)
	return &ChatResponse{
		ID: in.ID, Object: "chat.completion", Created: created, Model: in.Model,
		Choices: []Choice{{Message: message, FinishReason: &finish}},
		Usage:   in.Usage.openAI(),
	}
}

// ---- stream

// streamTool is an open tool_use block.
type streamTool struct {
	index   int // position among the tool calls
	hasArgs bool
}

type anthropicStream struct {
	sseReader
	created      int64
	includeUsage bool

	id, model string
	usage     anthropicUsage
	tools     map[int]*streamTool // by content block index
	toolCount int
	pending   []*ChatChunk
	done      bool
}

type anthropicEvent struct {
	Type    string           `json:"type"`
	Index   int              `json:"index"`
	Message anthropicMessage `json:"message"`
	Block   anthropicBlock   `json:"content_block"`
	Delta   struct {
		Type        string `json:"type"`
		Text        string `json:"text"`
		PartialJSON string `json:"partial_json"`
		StopReason  string `json:"stop_reason"`
	} `json:"delta"`
	Usage json.RawMessage `json:"usage"`
}

// Next implements ChatStream.
func (s *anthropicStream) Next() (*ChatChunk, error) {
	for len(s.pending) == 0 {
		if s.done {
			return nil, io.EOF
		}
		data, err := s.event()
		if err != nil {
			return nil, err
		}
		if err := s.handle(data); err != nil {
			return nil, err
		}
	}
	chunk := s.pending[0]
	s.pending = s.pending[1:]
	return chunk, nil
}

func (s *anthropicStream) chunk(choices []ChunkChoice) *ChatChunk {
	if choices == nil {
		choices = []ChunkChoice{}
	}
	return &ChatChunk{ID: s.id, Object: "chat.completion.chunk", Created: s.created, Model: s.model, Choices: choices}
}

func (s *anthropicStream) emit(delta Delta, finish *string) {
	s.pending = append(s.pending, s.chunk([]ChunkChoice{{Delta: delta, FinishReason: finish}}))
}

func (s *anthropicStream) emitText(text string) {
	if text != "" {
		s.emit(Delta{Content: &text}, nil)
	}
}

func (s *anthropicStream) emitArguments(tool *streamTool, arguments string) {
	index := tool.index
	s.emit(Delta{ToolCalls: []ToolCall{{Index: &index, Function: FunctionCall{Arguments: arguments}}}}, nil)
}

// handle turns one event into zero or more chunks. Unknown events and thinking
// are ignored.
func (s *anthropicStream) handle(data []byte) error {
	var event anthropicEvent
	if json.Unmarshal(data, &event) != nil {
		return ErrInvalidResponse
	}
	switch event.Type {
	case "message_start":
		s.id, s.model, s.usage = event.Message.ID, event.Message.Model, event.Message.Usage
		empty := ""
		s.emit(Delta{Role: "assistant", Content: &empty}, nil)
	case "content_block_start":
		switch event.Block.Type {
		case "text":
			s.emitText(event.Block.Text)
		case "tool_use":
			tool := &streamTool{index: s.toolCount}
			s.toolCount++
			s.tools[event.Index] = tool
			index := tool.index
			s.emit(Delta{ToolCalls: []ToolCall{{
				Index: &index, ID: event.Block.ID, Type: "function", Function: FunctionCall{Name: event.Block.Name},
			}}}, nil)
		}
	case "content_block_delta":
		switch event.Delta.Type {
		case "text_delta":
			s.emitText(event.Delta.Text)
		case "input_json_delta":
			if tool := s.tools[event.Index]; tool != nil && event.Delta.PartialJSON != "" {
				tool.hasArgs = true
				s.emitArguments(tool, event.Delta.PartialJSON)
			}
		}
	case "content_block_stop":
		if tool := s.tools[event.Index]; tool != nil && !tool.hasArgs {
			s.emitArguments(tool, "{}") // a call without input must still be JSON
		}
		delete(s.tools, event.Index)
	case "message_delta":
		// Counts are cumulative. Fields that are absent keep their value.
		if len(event.Usage) > 0 && json.Unmarshal(event.Usage, &s.usage) != nil {
			return ErrInvalidResponse
		}
		if event.Delta.StopReason != "" {
			finish := finishReason(event.Delta.StopReason)
			s.emit(Delta{}, &finish)
		}
	case "message_stop":
		s.done = true
		if s.includeUsage {
			chunk := s.chunk(nil)
			chunk.Usage = s.usage.openAI()
			s.pending = append(s.pending, chunk)
		}
	case "error":
		upstream := parseError(data)
		if upstream == nil {
			return ErrInvalidResponse
		}
		upstream.Status = streamErrorStatus[upstream.Type]
		return upstream
	}
	return nil
}

// streamErrorStatus gives stream errors the status they would have had, so that
// an early one is retried like the same HTTP answer.
var streamErrorStatus = map[string]int{
	"overloaded_error": 529, "api_error": http.StatusInternalServerError, "rate_limit_error": http.StatusTooManyRequests,
}
