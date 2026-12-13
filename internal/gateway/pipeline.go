package gateway

import (
	"context"

	"github.com/weirhq/weir/internal/modules/apps"
	"github.com/weirhq/weir/internal/modules/catalog"
	"github.com/weirhq/weir/internal/modules/catalog/providers"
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
}

// step is one stage before the request is forwarded. An error stops the request.
type step func(context.Context, *exchange) error

// pipeline lists the stages in the order of plan 8.6. The ones that do nothing
// yet are filled in by their tasks.
func (g *Gateway) pipeline() []step {
	return []step{
		g.limit,     // T26: rate limit and budget
		g.resolve,   //
		g.scan,      // T24: scan input
		g.decide,    // T24: classify and evaluate policy
		g.transform, // T24: tokenize, mask, switch route or block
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

func (g *Gateway) limit(context.Context, *exchange) error { return nil }

func (g *Gateway) resolve(ctx context.Context, ex *exchange) error {
	target, err := g.deps.Catalog.Resolve(ctx, ex.model)
	if err != nil {
		return err
	}
	ex.target = target
	return nil
}

func (g *Gateway) scan(context.Context, *exchange) error { return nil }

func (g *Gateway) decide(_ context.Context, ex *exchange) error {
	ex.decision = decisionAllowed
	return nil
}

func (g *Gateway) transform(context.Context, *exchange) error { return nil }
