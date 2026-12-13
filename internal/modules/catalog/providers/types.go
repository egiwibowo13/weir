package providers

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// The types follow the OpenAI API. Types with an Extra field keep unknown
// JSON fields.

// ChatRequest is a chat completion request.
type ChatRequest struct {
	Model               string          `json:"model"`
	Messages            []Message       `json:"messages"`
	Stream              bool            `json:"stream,omitempty"`
	StreamOptions       *StreamOptions  `json:"stream_options,omitempty"`
	Tools               []Tool          `json:"tools,omitempty"`
	ToolChoice          json.RawMessage `json:"tool_choice,omitempty"`
	ResponseFormat      json.RawMessage `json:"response_format,omitempty"`
	MaxTokens           *int            `json:"max_tokens,omitempty"`
	MaxCompletionTokens *int            `json:"max_completion_tokens,omitempty"`
	Temperature         *float64        `json:"temperature,omitempty"`
	TopP                *float64        `json:"top_p,omitempty"`
	Stop                json.RawMessage `json:"stop,omitempty"`
	User                string          `json:"user,omitempty"`
	Extra               Extra           `json:"-"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (v *ChatRequest) UnmarshalJSON(data []byte) error {
	type plain ChatRequest
	var p plain
	extra, err := decodeFields(data, &p)
	if err != nil {
		return err
	}
	*v = ChatRequest(p)
	v.Extra = extra
	return nil
}

// MarshalJSON implements json.Marshaler.
func (v ChatRequest) MarshalJSON() ([]byte, error) {
	type plain ChatRequest
	return encodeFields(plain(v), v.Extra)
}

// StreamOptions configures streaming.
type StreamOptions struct {
	IncludeUsage bool  `json:"include_usage,omitempty"`
	Extra        Extra `json:"-"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (v *StreamOptions) UnmarshalJSON(data []byte) error {
	type plain StreamOptions
	var p plain
	extra, err := decodeFields(data, &p)
	if err != nil {
		return err
	}
	*v = StreamOptions(p)
	v.Extra = extra
	return nil
}

// MarshalJSON implements json.Marshaler.
func (v StreamOptions) MarshalJSON() ([]byte, error) {
	type plain StreamOptions
	return encodeFields(plain(v), v.Extra)
}

// Message is one chat message.
type Message struct {
	Role       string     `json:"role"`
	Content    Content    `json:"content,omitzero"`
	Name       string     `json:"name,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Refusal    *string    `json:"refusal,omitempty"`
	Extra      Extra      `json:"-"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (v *Message) UnmarshalJSON(data []byte) error {
	type plain Message
	var p plain
	extra, err := decodeFields(data, &p)
	if err != nil {
		return err
	}
	*v = Message(p)
	v.Extra = extra
	return nil
}

// MarshalJSON implements json.Marshaler.
func (v Message) MarshalJSON() ([]byte, error) {
	type plain Message
	return encodeFields(plain(v), v.Extra)
}

// ContentPart is one part of a multi part message.
type ContentPart struct {
	Type  string  `json:"type"`
	Text  *string `json:"text,omitempty"`
	Extra Extra   `json:"-"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (v *ContentPart) UnmarshalJSON(data []byte) error {
	type plain ContentPart
	var p plain
	extra, err := decodeFields(data, &p)
	if err != nil {
		return err
	}
	*v = ContentPart(p)
	v.Extra = extra
	return nil
}

// MarshalJSON implements json.Marshaler.
func (v ContentPart) MarshalJSON() ([]byte, error) {
	type plain ContentPart
	return encodeFields(plain(v), v.Extra)
}

// Tool declares a function the model may call.
type Tool struct {
	Type     string             `json:"type"`
	Function FunctionDefinition `json:"function"`
	Extra    Extra              `json:"-"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (v *Tool) UnmarshalJSON(data []byte) error {
	type plain Tool
	var p plain
	extra, err := decodeFields(data, &p)
	if err != nil {
		return err
	}
	*v = Tool(p)
	v.Extra = extra
	return nil
}

// MarshalJSON implements json.Marshaler.
func (v Tool) MarshalJSON() ([]byte, error) {
	type plain Tool
	return encodeFields(plain(v), v.Extra)
}

// FunctionDefinition describes a function.
type FunctionDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
	Extra       Extra           `json:"-"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (v *FunctionDefinition) UnmarshalJSON(data []byte) error {
	type plain FunctionDefinition
	var p plain
	extra, err := decodeFields(data, &p)
	if err != nil {
		return err
	}
	*v = FunctionDefinition(p)
	v.Extra = extra
	return nil
}

// MarshalJSON implements json.Marshaler.
func (v FunctionDefinition) MarshalJSON() ([]byte, error) {
	type plain FunctionDefinition
	return encodeFields(plain(v), v.Extra)
}

// ToolCall is a function call made by the model. Index is set in streams only.
type ToolCall struct {
	Index    *int         `json:"index,omitempty"`
	ID       string       `json:"id,omitempty"`
	Type     string       `json:"type,omitempty"`
	Function FunctionCall `json:"function"`
	Extra    Extra        `json:"-"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (v *ToolCall) UnmarshalJSON(data []byte) error {
	type plain ToolCall
	var p plain
	extra, err := decodeFields(data, &p)
	if err != nil {
		return err
	}
	*v = ToolCall(p)
	v.Extra = extra
	return nil
}

// MarshalJSON implements json.Marshaler.
func (v ToolCall) MarshalJSON() ([]byte, error) {
	type plain ToolCall
	return encodeFields(plain(v), v.Extra)
}

// FunctionCall holds the name and the JSON encoded arguments of a call.
type FunctionCall struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments"`
	Extra     Extra  `json:"-"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (v *FunctionCall) UnmarshalJSON(data []byte) error {
	type plain FunctionCall
	var p plain
	extra, err := decodeFields(data, &p)
	if err != nil {
		return err
	}
	*v = FunctionCall(p)
	v.Extra = extra
	return nil
}

// MarshalJSON implements json.Marshaler.
func (v FunctionCall) MarshalJSON() ([]byte, error) {
	type plain FunctionCall
	return encodeFields(plain(v), v.Extra)
}

// ChatResponse is a non streaming chat completion.
type ChatResponse struct {
	ID      string   `json:"id"`
	Object  string   `json:"object"`
	Created int64    `json:"created"`
	Model   string   `json:"model"`
	Choices []Choice `json:"choices"`
	Usage   *Usage   `json:"usage,omitempty"`
	Extra   Extra    `json:"-"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (v *ChatResponse) UnmarshalJSON(data []byte) error {
	type plain ChatResponse
	var p plain
	extra, err := decodeFields(data, &p)
	if err != nil {
		return err
	}
	*v = ChatResponse(p)
	v.Extra = extra
	return nil
}

// MarshalJSON implements json.Marshaler.
func (v ChatResponse) MarshalJSON() ([]byte, error) {
	type plain ChatResponse
	return encodeFields(plain(v), v.Extra)
}

// Choice is one completion.
type Choice struct {
	Index        int     `json:"index"`
	Message      Message `json:"message"`
	FinishReason *string `json:"finish_reason"`
	Extra        Extra   `json:"-"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (v *Choice) UnmarshalJSON(data []byte) error {
	type plain Choice
	var p plain
	extra, err := decodeFields(data, &p)
	if err != nil {
		return err
	}
	*v = Choice(p)
	v.Extra = extra
	return nil
}

// MarshalJSON implements json.Marshaler.
func (v Choice) MarshalJSON() ([]byte, error) {
	type plain Choice
	return encodeFields(plain(v), v.Extra)
}

// ChatChunk is one event of a streamed completion. The usage event has no choices.
type ChatChunk struct {
	ID      string        `json:"id"`
	Object  string        `json:"object"`
	Created int64         `json:"created"`
	Model   string        `json:"model"`
	Choices []ChunkChoice `json:"choices"`
	Usage   *Usage        `json:"usage,omitempty"`
	Extra   Extra         `json:"-"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (v *ChatChunk) UnmarshalJSON(data []byte) error {
	type plain ChatChunk
	var p plain
	extra, err := decodeFields(data, &p)
	if err != nil {
		return err
	}
	*v = ChatChunk(p)
	v.Extra = extra
	return nil
}

// MarshalJSON implements json.Marshaler.
func (v ChatChunk) MarshalJSON() ([]byte, error) {
	type plain ChatChunk
	return encodeFields(plain(v), v.Extra)
}

// ChunkChoice is the change to one completion.
type ChunkChoice struct {
	Index        int     `json:"index"`
	Delta        Delta   `json:"delta"`
	FinishReason *string `json:"finish_reason"`
	Extra        Extra   `json:"-"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (v *ChunkChoice) UnmarshalJSON(data []byte) error {
	type plain ChunkChoice
	var p plain
	extra, err := decodeFields(data, &p)
	if err != nil {
		return err
	}
	*v = ChunkChoice(p)
	v.Extra = extra
	return nil
}

// MarshalJSON implements json.Marshaler.
func (v ChunkChoice) MarshalJSON() ([]byte, error) {
	type plain ChunkChoice
	return encodeFields(plain(v), v.Extra)
}

// Delta is the new content of a chunk.
type Delta struct {
	Role      string     `json:"role,omitempty"`
	Content   *string    `json:"content,omitempty"`
	ToolCalls []ToolCall `json:"tool_calls,omitempty"`
	Refusal   *string    `json:"refusal,omitempty"`
	Extra     Extra      `json:"-"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (v *Delta) UnmarshalJSON(data []byte) error {
	type plain Delta
	var p plain
	extra, err := decodeFields(data, &p)
	if err != nil {
		return err
	}
	*v = Delta(p)
	v.Extra = extra
	return nil
}

// MarshalJSON implements json.Marshaler.
func (v Delta) MarshalJSON() ([]byte, error) {
	type plain Delta
	return encodeFields(plain(v), v.Extra)
}

// Usage counts tokens.
type Usage struct {
	PromptTokens     int   `json:"prompt_tokens"`
	CompletionTokens int   `json:"completion_tokens"`
	TotalTokens      int   `json:"total_tokens"`
	Extra            Extra `json:"-"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (v *Usage) UnmarshalJSON(data []byte) error {
	type plain Usage
	var p plain
	extra, err := decodeFields(data, &p)
	if err != nil {
		return err
	}
	*v = Usage(p)
	v.Extra = extra
	return nil
}

// MarshalJSON implements json.Marshaler.
func (v Usage) MarshalJSON() ([]byte, error) {
	type plain Usage
	return encodeFields(plain(v), v.Extra)
}

// EmbeddingsRequest is an embeddings request.
type EmbeddingsRequest struct {
	Model          string         `json:"model"`
	Input          EmbeddingInput `json:"input"`
	EncodingFormat string         `json:"encoding_format,omitempty"`
	Dimensions     *int           `json:"dimensions,omitempty"`
	User           string         `json:"user,omitempty"`
	Extra          Extra          `json:"-"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (v *EmbeddingsRequest) UnmarshalJSON(data []byte) error {
	type plain EmbeddingsRequest
	var p plain
	extra, err := decodeFields(data, &p)
	if err != nil {
		return err
	}
	*v = EmbeddingsRequest(p)
	v.Extra = extra
	return nil
}

// MarshalJSON implements json.Marshaler.
func (v EmbeddingsRequest) MarshalJSON() ([]byte, error) {
	type plain EmbeddingsRequest
	return encodeFields(plain(v), v.Extra)
}

// EmbeddingsResponse is an embeddings response.
type EmbeddingsResponse struct {
	Object string      `json:"object"`
	Data   []Embedding `json:"data"`
	Model  string      `json:"model"`
	Usage  *Usage      `json:"usage,omitempty"`
	Extra  Extra       `json:"-"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (v *EmbeddingsResponse) UnmarshalJSON(data []byte) error {
	type plain EmbeddingsResponse
	var p plain
	extra, err := decodeFields(data, &p)
	if err != nil {
		return err
	}
	*v = EmbeddingsResponse(p)
	v.Extra = extra
	return nil
}

// MarshalJSON implements json.Marshaler.
func (v EmbeddingsResponse) MarshalJSON() ([]byte, error) {
	type plain EmbeddingsResponse
	return encodeFields(plain(v), v.Extra)
}

// Embedding is one vector, as floats or base64.
type Embedding struct {
	Object    string          `json:"object"`
	Index     int             `json:"index"`
	Embedding json.RawMessage `json:"embedding"`
	Extra     Extra           `json:"-"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (v *Embedding) UnmarshalJSON(data []byte) error {
	type plain Embedding
	var p plain
	extra, err := decodeFields(data, &p)
	if err != nil {
		return err
	}
	*v = Embedding(p)
	v.Extra = extra
	return nil
}

// MarshalJSON implements json.Marshaler.
func (v Embedding) MarshalJSON() ([]byte, error) {
	type plain Embedding
	return encodeFields(plain(v), v.Extra)
}

// ModelList lists models.
type ModelList struct {
	Object string      `json:"object"`
	Data   []ModelInfo `json:"data"`
	Extra  Extra       `json:"-"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (v *ModelList) UnmarshalJSON(data []byte) error {
	type plain ModelList
	var p plain
	extra, err := decodeFields(data, &p)
	if err != nil {
		return err
	}
	*v = ModelList(p)
	v.Extra = extra
	return nil
}

// MarshalJSON implements json.Marshaler.
func (v ModelList) MarshalJSON() ([]byte, error) {
	type plain ModelList
	return encodeFields(plain(v), v.Extra)
}

// ModelInfo describes a model.
type ModelInfo struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
	Extra   Extra  `json:"-"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (v *ModelInfo) UnmarshalJSON(data []byte) error {
	type plain ModelInfo
	var p plain
	extra, err := decodeFields(data, &p)
	if err != nil {
		return err
	}
	*v = ModelInfo(p)
	v.Extra = extra
	return nil
}

// MarshalJSON implements json.Marshaler.
func (v ModelInfo) MarshalJSON() ([]byte, error) {
	type plain ModelInfo
	return encodeFields(plain(v), v.Extra)
}

// Content is the content of a message: a string, a list of parts, or null.
type Content struct {
	Text  *string
	Parts []ContentPart
	Null  bool // the field was an explicit null
}

// IsZero makes an absent content stay absent.
func (c Content) IsZero() bool { return c.Text == nil && c.Parts == nil && !c.Null }

// UnmarshalJSON implements json.Unmarshaler.
func (c *Content) UnmarshalJSON(data []byte) error {
	*c = Content{}
	switch firstByte(data) {
	case 'n':
		c.Null = true
		return nil
	case '"':
		return json.Unmarshal(data, &c.Text)
	case '[':
		c.Parts = []ContentPart{}
		return json.Unmarshal(data, &c.Parts)
	}
	return fmt.Errorf("providers: content must be a string, a list or null")
}

// MarshalJSON implements json.Marshaler.
func (c Content) MarshalJSON() ([]byte, error) {
	if c.Parts != nil {
		return json.Marshal(c.Parts)
	}
	return json.Marshal(c.Text)
}

// EmbeddingInput is the input of an embeddings request: one string, a list of
// strings, or token IDs.
type EmbeddingInput struct {
	Text   *string
	Texts  []string
	Tokens json.RawMessage // token IDs carry no readable text
}

// UnmarshalJSON implements json.Unmarshaler.
func (in *EmbeddingInput) UnmarshalJSON(data []byte) error {
	*in = EmbeddingInput{}
	if firstByte(data) == '"' {
		return json.Unmarshal(data, &in.Text)
	}
	var texts []string
	if json.Unmarshal(data, &texts) == nil && texts != nil {
		in.Texts = texts
		return nil
	}
	var ids []int
	var batches [][]int
	if json.Unmarshal(data, &ids) != nil && json.Unmarshal(data, &batches) != nil {
		return fmt.Errorf("providers: input must be text or token IDs")
	}
	in.Tokens = bytes.Clone(data)
	return nil
}

// MarshalJSON implements json.Marshaler.
func (in EmbeddingInput) MarshalJSON() ([]byte, error) {
	switch {
	case in.Texts != nil:
		return json.Marshal(in.Texts)
	case in.Tokens != nil:
		return in.Tokens, nil
	}
	return json.Marshal(in.Text)
}

func firstByte(data []byte) byte {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return 0
	}
	return data[0]
}
