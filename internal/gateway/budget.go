package gateway

import (
	"context"
	"fmt"
	"net/http"

	"github.com/egiwibowo13/weir/internal/modules/usage"
	"github.com/egiwibowo13/weir/internal/platform/apierror"
)

// Step 2 of the pipeline (plan 8.6): budgets. They fail open without Redis.

const (
	codeBudgetExceeded = "budget_exceeded"
	typeBudget         = "insufficient_quota"

	warnBudgetLocal = "budget_spent_local"
	// decisionBudgetBlocked is the decision of audit events for requests that
	// a spent budget refused.
	decisionBudgetBlocked = "budget_blocked"
)

// budget stops a request whose budget is spent, or moves it to a local model.
// It runs once the route is known, so that the refusal is counted for a model.
func (g *Gateway) budget(ctx context.Context, ex *exchange) error {
	if g.deps.Budgets == nil {
		return nil
	}
	verdict := g.deps.Budgets.Check(ctx, ex.principal)
	if verdict.Unavailable {
		ex.warn(warnLimitUnavailable)
	}
	switch verdict.Action {
	case usage.OnExhaustBlock:
		return budgetSpent()
	case usage.OnExhaustLocal:
		return g.useLocal(ctx, ex)
	}
	return nil
}

func budgetSpent() error {
	return &apierror.Error{
		Status: http.StatusTooManyRequests, Code: codeBudgetExceeded, Type: typeBudget,
		Message: "The monthly budget is spent",
	}
}

// useLocal moves the request to the first local route, unless it already goes
// to a local model. Without one the request is refused like a blocked one.
func (g *Gateway) useLocal(ctx context.Context, ex *exchange) error {
	if ex.target.Primary.ZeroRetention == zeroRetentionLocal {
		return nil
	}
	routes, err := g.deps.Catalog.Routes(ctx)
	if err != nil {
		return fmt.Errorf("gateway: list routes: %w", err)
	}
	for _, route := range routes {
		if route.ZeroRetention != zeroRetentionLocal {
			continue
		}
		target, err := g.deps.Catalog.Resolve(ctx, route.Route)
		if err != nil {
			return fmt.Errorf("gateway: resolve local route: %w", err)
		}
		ex.target = target
		ex.warn(warnBudgetLocal)
		return nil
	}
	return budgetSpent()
}
