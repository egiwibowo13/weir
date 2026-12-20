package gateway

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/modules/catalog/providers"
)

// Decisions reported in X-Weir-Decision.
const decisionAllowed = "allowed"

// exchange is one request on its way through the pipeline.
type exchange struct {
	principal apps.Principal
	model     string // the route or model name the client asked for

	// Exactly one of these is set.
	chat       *providers.ChatRequest
	embeddings *providers.EmbeddingsRequest

	target   *catalog.Target
	decision string

	req      *http.Request // for logging
	declared string        // the X-Weir-Data-Class header
	privacy  privacyState

	// What the audit event reports about the answer.
	status    int
	errorCode string
	usage     *providers.Usage
	modelTime time.Duration

	// Rate limiting.
	warnings   []string // beside those of the privacy checks
	retryAfter int      // seconds, when the request is refused
	estimated  int
	sent       bool // a provider was called
	refused    bool // and was not reached, or answered with an error
	output     int  // characters the model wrote

	outputCounts map[string]int // new values the answer held, by type
	settle       func(context.Context, int)
}

var (
	emptyChat       providers.ChatRequest
	emptyEmbeddings providers.EmbeddingsRequest
)

// step is one stage before the request is forwarded. An error stops the request.
type step func(context.Context, *exchange) error

// pipeline lists the stages in the order of plan 8.6. The request limit is
// checked before them, when the request is not read yet.
func (g *Gateway) pipeline() []step {
	return []step{
		g.limit,     // tokens per minute
		g.resolve,   //
		g.budget,    // spent budgets block the request or move it to a local model
		g.scan,      //
		g.decide,    // classify and evaluate policy
		g.transform, // tokenize, mask, switch route or block
	}
}

func (g *Gateway) run(ctx context.Context, ex *exchange) error {
	for _, s := range g.steps {
		if err := s(ctx, ex); err != nil {
			return err
		}
	}
	return nil
}

func (g *Gateway) resolve(ctx context.Context, ex *exchange) error {
	target, err := g.target(ctx, ex.principal, ex.model)
	if err != nil {
		return err
	}
	ex.target = target
	return nil
}

// modelAuto asks for the model that the application has set in the dashboard.
// The key already says which application it is, so a developer needs to know
// no route name and no model name.
const modelAuto = "auto"

// target finds where a request for model goes. A route of that name, or a
// model the application may use, comes first. Else "auto" means the default
// route of the application.
func (g *Gateway) target(ctx context.Context, principal apps.Principal, model string) (*catalog.Target, error) {
	target, err := g.deps.Catalog.ResolveFor(ctx, model, principal.ModelIDs, principal.DefaultRouteID)
	if !errors.Is(err, catalog.ErrRouteNotFound) || model != modelAuto || principal.DefaultRouteID == nil {
		return target, err
	}
	name, err := g.deps.Catalog.RouteName(ctx, *principal.DefaultRouteID)
	if err != nil {
		return nil, err
	}
	if name == "" {
		return nil, catalog.ErrRouteNotFound
	}
	return g.deps.Catalog.Resolve(ctx, name)
}
