package gateway

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/weirhq/weir/internal/modules/apps"
	"github.com/weirhq/weir/internal/modules/catalog/providers"
	"github.com/weirhq/weir/internal/platform/apierror"
	"github.com/weirhq/weir/internal/platform/httpx"
)

const (
	// maxBody allows images sent as base64.
	maxBody = 16 << 20
	// writeTimeout frees a stream whose client stops reading.
	writeTimeout = time.Minute

	decisionHeader = "X-Weir-Decision"
)

// readJSON decodes the body. Decoder messages are not returned, as they can
// quote the request.
func readJSON(w http.ResponseWriter, r *http.Request, v any) error {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return &apierror.Error{
			Status: http.StatusRequestEntityTooLarge, Code: "request_too_large",
			Type: typeInvalidRequest, Message: "Request body is too large",
		}
	}
	if err != nil || json.Unmarshal(data, v) != nil {
		return invalidRequest("Request body is not valid JSON for this endpoint")
	}
	return nil
}

func newExchange(r *http.Request, model string) *exchange {
	principal, _ := apps.PrincipalFrom(r.Context())
	return &exchange{principal: principal, model: model, req: r, declared: r.Header.Get(classHeader)}
}

func (g *Gateway) chat(w http.ResponseWriter, r *http.Request) {
	var req providers.ChatRequest
	if err := readJSON(w, r, &req); err != nil {
		g.fail(w, r, err)
		return
	}
	switch {
	case req.Model == "":
		g.fail(w, r, invalidRequest("model is required"))
		return
	case len(req.Messages) == 0:
		g.fail(w, r, invalidRequest("messages is required"))
		return
	}
	ex := newExchange(r, req.Model)
	ex.chat = &req
	err := g.run(r.Context(), ex)
	setClass(w, ex)
	if err != nil {
		g.fail(w, r, err)
		return
	}
	if ex.chat.Stream {
		g.streamChat(w, r, ex)
		return
	}
	res, err := ex.target.Chat(r.Context(), *ex.chat)
	if err != nil {
		g.fail(w, r, err)
		return
	}
	if err := g.restoreResponse(res, ex.privacy.mapping); err != nil {
		g.fail(w, r, err)
		return
	}
	w.Header().Set(decisionHeader, ex.decision)
	httpx.JSON(w, http.StatusOK, res)
}

// setClass reports the data class, also for a request that was blocked.
func setClass(w http.ResponseWriter, ex *exchange) {
	if ex.privacy.class != "" {
		w.Header().Set(classHeader, string(ex.privacy.class))
	}
}

func (g *Gateway) streamChat(w http.ResponseWriter, r *http.Request, ex *exchange) {
	// Errors up to the first chunk still get a normal status code.
	stream, err := ex.target.ChatStream(r.Context(), *ex.chat)
	if err != nil {
		g.fail(w, r, err)
		return
	}
	defer func() { _ = stream.Close() }() // the response is already decided

	header := w.Header()
	header.Set(decisionHeader, ex.decision)
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache")
	header.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	controller := http.NewResponseController(w)
	send := func(data []byte) bool {
		// Not every writer supports deadlines, such as test recorders.
		_ = controller.SetWriteDeadline(time.Now().Add(writeTimeout))
		_, err := w.Write(append(append([]byte("data: "), data...), '\n', '\n'))
		return err == nil && controller.Flush() == nil
	}
	// The deadline must not apply to the next request on this connection.
	defer func() { _ = controller.SetWriteDeadline(time.Time{}) }()

	restorer := newStreamState(ex.privacy.mapping)
	for {
		chunk, err := stream.Next()
		if errors.Is(err, io.EOF) {
			if rest := restorer.closing(); rest != nil {
				data, err := json.Marshal(rest)
				if err != nil {
					g.logFailure(r, err)
					return
				}
				if !send(data) {
					return
				}
			}
			send([]byte("[DONE]"))
			return
		}
		if err != nil {
			g.logFailure(r, err)
			// SDKs raise an error object. No [DONE], so the cut is visible.
			if data, encodeErr := json.Marshal(map[string]any{"error": map[string]any{
				"message": "The model provider failed during the response",
				"type":    typeUpstream, "code": codeUpstreamUnavailable, "param": nil,
			}}); encodeErr == nil {
				send(data)
			}
			return
		}
		restorer.restore(chunk)
		data, err := json.Marshal(chunk)
		if err != nil {
			g.logFailure(r, err)
			return
		}
		if !send(data) {
			return // the client is gone
		}
	}
}

func (g *Gateway) embeddings(w http.ResponseWriter, r *http.Request) {
	var req providers.EmbeddingsRequest
	if err := readJSON(w, r, &req); err != nil {
		g.fail(w, r, err)
		return
	}
	switch {
	case req.Model == "":
		g.fail(w, r, invalidRequest("model is required"))
		return
	case req.Input.Text == nil && req.Input.Texts == nil && req.Input.Tokens == nil:
		g.fail(w, r, invalidRequest("input is required"))
		return
	}
	ex := newExchange(r, req.Model)
	ex.embeddings = &req
	err := g.run(r.Context(), ex)
	setClass(w, ex)
	if err != nil {
		g.fail(w, r, err)
		return
	}
	res, err := ex.target.Embeddings(r.Context(), *ex.embeddings)
	if err != nil {
		g.fail(w, r, err)
		return
	}
	w.Header().Set(decisionHeader, ex.decision)
	httpx.JSON(w, http.StatusOK, res)
}

// models lists the routes, which are the names applications should use.
func (g *Gateway) models(w http.ResponseWriter, r *http.Request) {
	names, err := g.deps.Catalog.RouteNames(r.Context())
	if err != nil {
		g.fail(w, r, err)
		return
	}
	list := providers.ModelList{Object: "list", Data: []providers.ModelInfo{}}
	for _, name := range names {
		list.Data = append(list.Data, providers.ModelInfo{ID: name, Object: "model", OwnedBy: "weir"})
	}
	httpx.JSON(w, http.StatusOK, list)
}
