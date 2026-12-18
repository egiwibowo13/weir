package privacy

import (
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

// The standalone privacy API (plan 7.2). It keeps nothing: the mapping of
// tokens goes back to the caller. Nothing here may log or store content.

const (
	maxBody = 16 << 20
	// maxRestored bounds what a restore request can grow into.
	maxRestored = 64 << 20

	classHeader = "X-Weir-Data-Class"
)

type message struct {
	Role    string  `json:"role"`
	Content *string `json:"content"`
}

// input is the text or the messages of a request.
type input struct {
	Text     *string   `json:"text,omitempty"`
	Messages []message `json:"messages,omitempty"`
}

func (in input) texts() ([]string, *apierror.Error) {
	switch {
	case (in.Text == nil) == (in.Messages == nil):
		return nil, invalid("Send either text or messages")
	case in.Text != nil:
		return []string{*in.Text}, nil
	case len(in.Messages) == 0:
		return nil, invalid("messages must not be empty")
	}
	texts := make([]string, len(in.Messages))
	for i, m := range in.Messages {
		if m.Role == "" || m.Content == nil {
			return nil, invalid("Each message needs a role and a content")
		}
		texts[i] = *m.Content
	}
	return texts, nil
}

type spanBody struct {
	Type         string  `json:"type"`
	Start        int     `json:"start"`
	End          int     `json:"end"`
	Score        float64 `json:"score"`
	MessageIndex *int    `json:"message_index,omitempty"`
}

type typeCount struct {
	Type  string `json:"type"`
	Count int    `json:"count"`
}

type scanResponse struct {
	DataClass  DataClass  `json:"data_class"`
	Detections []spanBody `json:"detections"`
}

type transformRequest struct {
	input
	Action string `json:"action"`
}

type transformResponse struct {
	input
	DataClass  DataClass   `json:"data_class"`
	Detections []typeCount `json:"detections"`
	Mapping    Mapping     `json:"mapping,omitzero"` // only for tokenize
}

type restoreRequest struct {
	Text    *string `json:"text"`
	Mapping Mapping `json:"mapping"`
}

type restoreResponse struct {
	Text       string   `json:"text"`
	Unresolved []string `json:"unresolved_tokens"`
}

type api struct {
	svc    Service
	logger *slog.Logger
	// secret returns the token secret of the authenticated application.
	secret TokenSecretFunc
}

func (a api) routes(r chi.Router) {
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		apierror.WriteOpenAI(w, &apierror.Error{Status: http.StatusNotFound, Code: "not_found", Type: typeInvalidRequest, Message: "Unknown endpoint"})
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		apierror.WriteOpenAI(w, &apierror.Error{Status: http.StatusMethodNotAllowed, Code: "method_not_allowed", Type: typeInvalidRequest, Message: "Method not allowed"})
	})
	r.Post("/scan", a.scan)
	r.Post("/transform", a.transform)
	r.Post("/restore", a.restore)
}

func (a api) scan(w http.ResponseWriter, r *http.Request) {
	var req input
	if err := readBody(w, r, &req); err != nil {
		apierror.WriteOpenAI(w, err)
		return
	}
	texts, apiErr := req.texts()
	if apiErr != nil {
		apierror.WriteOpenAI(w, apiErr)
		return
	}
	found, class, ok := a.check(w, r, texts)
	if !ok {
		return
	}
	out := scanResponse{DataClass: class, Detections: []spanBody{}}
	for i := range texts {
		// Nested detections count for the data class, so they are listed too.
		spans := slices.Concat(found.Texts[i], found.Nested[i])
		slices.SortStableFunc(spans, func(x, y Span) int { return cmp.Compare(x.Start, y.Start) })
		for _, s := range spans {
			body := spanBody{Type: s.Type, Start: s.Start, End: s.End, Score: s.Score}
			if req.Messages != nil {
				body.MessageIndex = &i
			}
			out.Detections = append(out.Detections, body)
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (a api) transform(w http.ResponseWriter, r *http.Request) {
	var req transformRequest
	if err := readBody(w, r, &req); err != nil {
		apierror.WriteOpenAI(w, err)
		return
	}
	texts, apiErr := req.texts()
	if apiErr == nil && req.Action != "tokenize" && req.Action != "mask" {
		apiErr = invalid("action must be tokenize or mask")
	}
	if apiErr != nil {
		apierror.WriteOpenAI(w, apiErr)
		return
	}
	var mapping Mapping
	var secret []byte
	if req.Action == "tokenize" {
		key, ok := a.secret(r.Context())
		if !ok || len(key) == 0 {
			a.fail(w, r, errors.New("privacy: no token secret for the request"))
			return
		}
		secret, mapping = key, Mapping{}
	}
	found, class, ok := a.check(w, r, texts)
	if !ok {
		return
	}

	counts := map[string]int{}
	for i, spans := range found.Texts {
		// Nested detections count for the data class, so they are counted too.
		for _, s := range slices.Concat(spans, found.Nested[i]) {
			counts[s.Type]++
		}
		if mapping != nil {
			texts[i] = a.svc.Tokenize(texts[i], spans, secret, mapping)
		} else {
			texts[i] = Mask(texts[i], spans)
		}
	}
	out := transformResponse{DataClass: class, Detections: []typeCount{}, Mapping: mapping}
	for _, t := range slices.Sorted(maps.Keys(counts)) {
		out.Detections = append(out.Detections, typeCount{t, counts[t]})
	}
	if req.Text != nil {
		out.Text = &texts[0]
	} else {
		for i, m := range req.Messages {
			out.Messages = append(out.Messages, message{m.Role, &texts[i]})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (a api) restore(w http.ResponseWriter, r *http.Request) {
	var req restoreRequest
	if err := readBody(w, r, &req); err != nil {
		apierror.WriteOpenAI(w, err)
		return
	}
	if req.Text == nil || req.Mapping == nil {
		apierror.WriteOpenAI(w, invalid("text and mapping are required"))
		return
	}
	// Every token starts with <, so this is the most the values can add.
	longest := 0
	for _, value := range req.Mapping {
		longest = max(longest, len(value))
	}
	if longest > 0 && strings.Count(*req.Text, "<") > maxRestored/longest {
		apierror.WriteOpenAI(w, tooLarge())
		return
	}
	text, unresolved := a.svc.Restore(*req.Text, req.Mapping)
	if unresolved == nil {
		unresolved = []string{}
	}
	httpx.JSON(w, http.StatusOK, restoreResponse{Text: text, Unresolved: unresolved})
}

// check scans and classifies the texts. A caller of this API asks for safe
// text, so it fails closed in every mode when a part of the check did not run.
// It writes the error itself.
func (a api) check(w http.ResponseWriter, r *http.Request, texts []string) (ScanResult, DataClass, bool) {
	floor, err := ParseDataClass(r.Header.Get(classHeader))
	if err != nil {
		apierror.WriteOpenAI(w, invalid(classHeader+" is not a data class"))
		return ScanResult{}, "", false
	}
	found, err := a.svc.Scan(r.Context(), texts)
	if err != nil { // the request ended, but never answer it with a success
		a.unavailable(w, r, err.Error())
		return ScanResult{}, "", false
	}
	if len(found.Failed) > 0 {
		a.unavailable(w, r, "detectors failed: "+strings.Join(found.Failed, ", "))
		return ScanResult{}, "", false
	}
	classified, err := a.svc.Classify(r.Context(), found, floor)
	if err != nil {
		a.unavailable(w, r, err.Error())
		return ScanResult{}, "", false
	}
	return found, classified.Class, true
}

// unavailable and fail log a reason, which never holds request content.
func (a api) unavailable(w http.ResponseWriter, r *http.Request, reason string) {
	a.log(r, reason)
	apierror.WriteOpenAI(w, &apierror.Error{
		Status: http.StatusServiceUnavailable, Code: "privacy_check_unavailable",
		Type: "weir_error", Message: "The privacy check is unavailable",
	})
}

func (a api) fail(w http.ResponseWriter, r *http.Request, err error) {
	a.log(r, err.Error())
	apierror.WriteOpenAI(w, &apierror.Error{Status: http.StatusInternalServerError, Code: "internal_error", Type: "weir_error", Message: "Internal error"})
}

func (a api) log(r *http.Request, reason string) {
	a.logger.WarnContext(r.Context(), "privacy request failed",
		slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.String("error", reason))
}

const typeInvalidRequest = "invalid_request_error"

func invalid(message string) *apierror.Error {
	return &apierror.Error{Status: http.StatusBadRequest, Code: "invalid_request", Type: typeInvalidRequest, Message: message}
}

func tooLarge() *apierror.Error {
	return &apierror.Error{Status: http.StatusRequestEntityTooLarge, Code: "request_too_large", Type: typeInvalidRequest, Message: "Request body is too large"}
}

// readBody decodes one JSON object without unknown fields. Decoder messages are
// not returned, as they can quote the request.
func readBody(w http.ResponseWriter, r *http.Request, v any) *apierror.Error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(v)
	if err == nil {
		if _, err = decoder.Token(); errors.Is(err, io.EOF) {
			return nil
		}
	}
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		return tooLarge()
	}
	return invalid("Request body is not valid JSON for this endpoint")
}
