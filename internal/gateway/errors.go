package gateway

import (
	"crypto/tls"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"

	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/modules/catalog/providers"
	"github.com/egiwibowo13/weir/internal/platform/apierror"
	"github.com/egiwibowo13/weir/internal/platform/httpx"
)

// Error types and codes of the data plane (plan 7.4).
const (
	typeInvalidRequest = "invalid_request_error"
	typeUpstream       = "weir_upstream"
	typeInternal       = "weir_error"

	codeUpstreamUnavailable = "upstream_unavailable"
)

func invalidRequest(message string) *apierror.Error {
	return &apierror.Error{Status: http.StatusBadRequest, Code: "invalid_request", Type: typeInvalidRequest, Message: message}
}

func notFound(w http.ResponseWriter, _ *http.Request) {
	apierror.WriteOpenAI(w, &apierror.Error{Status: http.StatusNotFound, Code: "not_found", Type: typeInvalidRequest, Message: "Unknown endpoint"})
}

func methodNotAllowed(w http.ResponseWriter, _ *http.Request) {
	apierror.WriteOpenAI(w, &apierror.Error{Status: http.StatusMethodNotAllowed, Code: "method_not_allowed", Type: typeInvalidRequest, Message: "Method not allowed"})
}

// toClient maps an error to what the caller sees.
func toClient(err error) *apierror.Error {
	var apiErr *apierror.Error
	var upstream *providers.UpstreamError
	var unsupported *providers.UnsupportedError
	switch {
	case errors.As(err, &unsupported):
		return invalidRequest(unsupported.Reason)
	case errors.As(err, &apiErr):
		return apiErr
	case errors.Is(err, catalog.ErrRouteNotFound):
		return &apierror.Error{Status: http.StatusNotFound, Code: "route_not_found", Type: typeInvalidRequest, Message: "The model or route does not exist"}
	case errors.As(err, &upstream):
		switch upstream.Status {
		case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity:
			// The caller's own request was refused, so the reason is theirs to see.
			message := upstream.Message
			if message == "" {
				message = "The model provider rejected the request"
			}
			return &apierror.Error{Status: upstream.Status, Code: "upstream_rejected", Type: typeInvalidRequest, Message: message}
		case http.StatusTooManyRequests:
			return &apierror.Error{Status: http.StatusTooManyRequests, Code: "rate_limited", Type: typeUpstream, Message: "The model provider is rate limiting requests"}
		}
		// Includes 401 and 403: a wrong provider credential is not the caller's key.
		return unavailable()
	case errors.Is(err, catalog.ErrUpstreamTimeout), isTransport(err):
		return unavailable()
	}
	return &apierror.Error{Status: http.StatusInternalServerError, Code: "internal_error", Type: typeInternal, Message: "Internal error"}
}

func unavailable() *apierror.Error {
	return &apierror.Error{Status: http.StatusBadGateway, Code: codeUpstreamUnavailable, Type: typeUpstream, Message: "The model provider is unavailable"}
}

// fail answers a request with an error and notes it for the audit event.
func (g *Gateway) fail(w http.ResponseWriter, ex *exchange, err error) {
	r := ex.req
	if ex.abandoned(r.Context(), err) {
		return // nobody is waiting for the answer
	}
	out := toClient(err)
	ex.refused = uncounted(err)
	ex.status, ex.errorCode = out.Status, out.Code
	// A caller over its own limit is no failure of Weir.
	if out.Status >= http.StatusInternalServerError || out.Status == http.StatusTooManyRequests && ex.retryAfter == 0 && out.Code != codeBudgetExceeded {
		g.logFailure(r, err)
	}
	setRetryAfter(w, ex)
	apierror.WriteOpenAI(w, out)
}

// logFailure records an error. The errors of this pipeline never carry request
// content or credentials.
func (g *Gateway) logFailure(r *http.Request, err error) {
	g.deps.Logger.WarnContext(r.Context(), "data plane request failed",
		slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.String("error", err.Error()))
}

// uncounted reports a failed provider call that used no tokens: the provider
// was never reached, or it answered with an error instead of a completion. A
// timeout or a broken answer stays counted, as the model may have worked.
func uncounted(err error) bool {
	var upstream *providers.UpstreamError
	return errors.As(err, &upstream) || unreached(err)
}

// unreached reports failures before the request was sent: no address, no
// connection, or no trusted TLS session.
func unreached(err error) bool {
	var opErr *net.OpError
	var dnsErr *net.DNSError
	var certErr *tls.CertificateVerificationError
	var headerErr tls.RecordHeaderError
	return errors.As(err, &opErr) && opErr.Op == "dial" ||
		errors.As(err, &dnsErr) || errors.As(err, &certErr) || errors.As(err, &headerErr)
}

// isTransport reports failures to reach the provider or to read its answer.
func isTransport(err error) bool {
	var urlErr *url.Error
	return errors.As(err, &urlErr) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, providers.ErrInvalidResponse)
}
