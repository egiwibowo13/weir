package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/catalog/providers"
	"github.com/egiwibowo13/weir/internal/modules/policy"
	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

const (
	// maxBody allows images sent as base64.
	maxBody = 16 << 20
	// writeTimeout frees a stream whose client stops reading.
	writeTimeout = time.Minute
	// monitorScanTimeout bounds the check of a streamed answer after its end.
	monitorScanTimeout = 10 * time.Second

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
	ex := newExchange(r, "")
	done, ok := g.begin(w, ex)
	if !ok {
		return
	}
	defer done()
	if !g.allowRequest(w, ex) {
		return
	}
	defer ex.settleTokens()

	var req providers.ChatRequest
	if err := readJSON(w, r, &req); err != nil {
		g.fail(w, ex, err)
		return
	}
	switch {
	case req.Model == "":
		g.fail(w, ex, invalidRequest("model is required"))
		return
	case len(req.Messages) == 0:
		g.fail(w, ex, invalidRequest("messages is required"))
		return
	}
	ex.model, ex.chat = req.Model, &req
	err := g.run(r.Context(), ex)
	setClass(w, ex)
	if err != nil {
		g.fail(w, ex, err)
		return
	}
	if ex.chat.Stream {
		g.streamChat(w, r, ex)
		return
	}
	start := time.Now()
	ex.sent = true
	res, err := ex.target.Chat(r.Context(), *ex.chat)
	ex.timed(start)
	if err != nil {
		g.fail(w, ex, err)
		return
	}
	ex.used(res.Usage)
	for _, choice := range res.Choices {
		ex.sawOutput(choice.Message)
	}
	if err := g.restoreResponse(res, ex.privacy.mapping); err != nil {
		g.fail(w, ex, err)
		return
	}
	if err := g.screenResponse(r.Context(), ex, res); err != nil {
		g.fail(w, ex, err)
		return
	}
	ex.status = http.StatusOK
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
	// The time of the model is the whole of its stream.
	defer ex.timed(time.Now())
	// Errors up to the first chunk still get a normal status code.
	ex.sent = true
	asked := ex.chat.StreamOptions != nil && ex.chat.StreamOptions.IncludeUsage
	stream, err := openStream(r.Context(), ex, asked)
	if err != nil {
		g.fail(w, ex, err)
		return
	}
	defer func() { _ = stream.Close() }() // the response is already decided

	ex.status = http.StatusOK
	// Monitor mode streams as it goes. The other modes hold the answer until it
	// is checked, so that new data never reaches the caller (plan 8.4).
	holding := ex.principal.Mode != policy.ModeMonitor
	buffer := newOutputBuffer(holding)
	var held []*providers.ChatChunk
	started := false
	controller := http.NewResponseController(w)
	begin := func() {
		if started {
			return
		}
		started = true
		header := w.Header()
		header.Set(decisionHeader, ex.decision)
		header.Set("Content-Type", "text/event-stream")
		header.Set("Cache-Control", "no-cache")
		header.Set("X-Accel-Buffering", "no")
		w.WriteHeader(http.StatusOK)
	}
	send := func(data []byte) bool {
		begin()
		// Not every writer supports deadlines, such as test recorders.
		_ = controller.SetWriteDeadline(time.Now().Add(writeTimeout))
		_, err := w.Write(append(append([]byte("data: "), data...), '\n', '\n'))
		return err == nil && controller.Flush() == nil
	}
	sendChunk := func(chunk *providers.ChatChunk) bool {
		data, err := json.Marshal(chunk)
		if err != nil {
			ex.errorCode = "internal_error"
			g.logFailure(r, err)
			return false
		}
		if !send(data) {
			if ex.errorCode == "" {
				ex.errorCode = codeClientClosed
			}
			return false
		}
		return true
	}
	if !holding {
		begin()
	}
	// The deadline must not apply to the next request on this connection.
	defer func() { _ = controller.SetWriteDeadline(time.Time{}) }()

	// emit sends a chunk, or holds it for the check.
	emit := func(chunk *providers.ChatChunk) bool {
		buffer.addChunk(chunk)
		if !holding {
			if buffer.over {
				ex.warnings = appendOnce(ex.warnings, warnOutputUnchecked)
			}
			return sendChunk(chunk)
		}
		held = append(held, chunk)
		if !buffer.over {
			return true
		}
		// Too large to hold. Strict mode refuses it, and the others go on
		// with what cannot be checked.
		if isStrict(ex) {
			g.fail(w, ex, blocked(policy.CodeCheckUnavailable, "The response is too large to be checked"))
			return false
		}
		ex.warnings = appendOnce(ex.warnings, warnOutputUnchecked)
		holding = false
		for _, c := range held {
			if !sendChunk(c) {
				return false
			}
		}
		held = nil
		return true
	}

	restorer := newStreamState(ex.privacy.mapping)
	for {
		chunk, err := stream.Next()
		if errors.Is(err, io.EOF) {
			if rest := restorer.closing(); rest != nil && !emit(rest) {
				return
			}
			if holding {
				// Nothing was sent yet, so a refusal is still a normal answer.
				if err := g.screen(r.Context(), ex, buffer.items()); err != nil {
					g.fail(w, ex, err)
					return
				}
				for _, c := range held {
					if !sendChunk(c) {
						return
					}
				}
				send([]byte("[DONE]"))
				return
			}
			send([]byte("[DONE]"))
			if ex.principal.Mode == policy.ModeMonitor && !buffer.over {
				// Recorded after the end, as nothing is changed in monitor mode.
				// The caller may be gone, and the detection is still wanted.
				ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), monitorScanTimeout)
				_ = g.screen(ctx, ex, buffer.items())
				cancel()
			}
			return
		}
		if err != nil {
			if ex.abandoned(r.Context(), err) {
				return
			}
			if !started {
				g.fail(w, ex, err)
				return
			}
			ex.errorCode = codeUpstreamUnavailable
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
		ex.used(chunk.Usage)
		if !asked && chunk.Usage != nil {
			// The caller gets the stream it asked for, without the counts.
			chunk.Usage = nil
			if len(chunk.Choices) == 0 {
				continue
			}
		}
		for _, choice := range chunk.Choices {
			ex.sawDelta(choice.Delta)
		}
		restorer.restore(chunk)
		if !emit(chunk) {
			return
		}
	}
}

// openStream asks the provider to count the tokens of the stream, which it only
// does on request. A server that does not know the option refuses it, and is
// then asked again for what the caller sent.
func openStream(ctx context.Context, ex *exchange, asked bool) (providers.ChatStream, error) {
	if asked {
		return ex.target.ChatStream(ctx, *ex.chat) //nolint:wrapcheck // the caller maps provider errors
	}
	req := *ex.chat
	var options providers.StreamOptions
	if req.StreamOptions != nil {
		options = *req.StreamOptions
	}
	options.IncludeUsage = true
	req.StreamOptions = &options

	stream, err := ex.target.ChatStream(ctx, req)
	var upstream *providers.UpstreamError
	if errors.As(err, &upstream) && (upstream.Status == http.StatusBadRequest || upstream.Status == http.StatusUnprocessableEntity) {
		return ex.target.ChatStream(ctx, *ex.chat) //nolint:wrapcheck // the caller maps provider errors
	}
	return stream, err //nolint:wrapcheck // the caller maps provider errors
}

func (g *Gateway) embeddings(w http.ResponseWriter, r *http.Request) {
	ex := newExchange(r, "")
	done, ok := g.begin(w, ex)
	if !ok {
		return
	}
	defer done()
	if !g.allowRequest(w, ex) {
		return
	}
	defer ex.settleTokens()

	var req providers.EmbeddingsRequest
	if err := readJSON(w, r, &req); err != nil {
		g.fail(w, ex, err)
		return
	}
	switch {
	case req.Model == "":
		g.fail(w, ex, invalidRequest("model is required"))
		return
	case req.Input.Text == nil && req.Input.Texts == nil && req.Input.Tokens == nil:
		g.fail(w, ex, invalidRequest("input is required"))
		return
	}
	ex.model, ex.embeddings = req.Model, &req
	err := g.run(r.Context(), ex)
	setClass(w, ex)
	if err != nil {
		g.fail(w, ex, err)
		return
	}
	start := time.Now()
	ex.sent = true
	res, err := ex.target.Embeddings(r.Context(), *ex.embeddings)
	ex.timed(start)
	if err != nil {
		g.fail(w, ex, err)
		return
	}
	ex.used(res.Usage)
	ex.status = http.StatusOK
	w.Header().Set(decisionHeader, ex.decision)
	httpx.JSON(w, http.StatusOK, res)
}

// models lists the routes, which are the names applications should use.
func (g *Gateway) models(w http.ResponseWriter, r *http.Request) {
	names, err := g.deps.Catalog.RouteNames(r.Context())
	if err != nil {
		g.fail(w, newExchange(r, ""), err)
		return
	}
	list := providers.ModelList{Object: "list", Data: []providers.ModelInfo{}}
	for _, name := range names {
		list.Data = append(list.Data, providers.ModelInfo{ID: name, Object: "model", OwnedBy: "weir"})
	}
	httpx.JSON(w, http.StatusOK, list)
}
