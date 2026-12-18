// Package gateway orchestrates the /v1 data plane pipeline (plan 8.6).
//
// Nothing here may log or store request or response content.
package gateway

import (
	"log/slog"

	"github.com/go-chi/chi/v5"

	"github.com/egiwibowo13/weir/internal/modules/apps"
	"github.com/egiwibowo13/weir/internal/modules/audit"
	"github.com/egiwibowo13/weir/internal/modules/catalog"
	"github.com/egiwibowo13/weir/internal/modules/policy"
	"github.com/egiwibowo13/weir/internal/modules/privacy"
	"github.com/egiwibowo13/weir/internal/modules/usage"
	"github.com/egiwibowo13/weir/internal/platform/telemetry"
)

// Deps holds everything the gateway needs.
type Deps struct {
	Apps    apps.Service
	Catalog catalog.Service
	Privacy privacy.Service
	Policy  policy.Evaluator
	Audit   audit.Trail    // nil records nothing
	Limiter usage.Limiter  // nil limits nothing
	Usage   usage.Recorder // nil counts nothing
	Budgets usage.Budgets  // nil checks no budget
	Logger  *slog.Logger
	Tracer  *telemetry.Tracer // nil records no spans
}

// Gateway serves the OpenAI compatible API.
type Gateway struct {
	deps  Deps
	steps []step
}

// New builds the gateway.
func New(deps Deps) *Gateway {
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.DiscardHandler)
	}
	g := &Gateway{deps: deps}
	g.steps = g.pipeline()
	return g
}

// Routes registers the routes, relative to /v1. All of them need an API key.
func (g *Gateway) Routes(r chi.Router) {
	r.Use(g.deps.Apps.Authenticate)
	r.NotFound(notFound)
	r.MethodNotAllowed(methodNotAllowed)
	r.Post("/chat/completions", g.chat)
	r.Post("/embeddings", g.embeddings)
	r.Get("/models", g.models)
}
