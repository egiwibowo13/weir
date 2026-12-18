package usage

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/egiwibowo13/weir/internal/modules/usage/dbgen"
)

type service struct {
	deps   Deps
	engine *budgetEngine
}

// OpenAlert implements Service.
func (s service) OpenAlert(ctx context.Context, kind, severity, message, refType string, refID uuid.UUID) error {
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("usage: alert id: %w", err)
	}
	err = s.deps.DB.WithTx(ctx, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		if err := q.LockAlert(ctx, kind+":"+refID.String()); err != nil {
			return err
		}
		open, err := q.HasOpenAlert(ctx, dbgen.HasOpenAlertParams{Kind: kind, RefID: refID})
		if err != nil || open {
			return err
		}
		return q.CreateAlert(ctx, dbgen.CreateAlertParams{
			ID: id, Kind: kind, Severity: severity, Message: message, RefType: &refType, RefID: &refID,
		})
	})
	if err != nil {
		return fmt.Errorf("usage: open alert: %w", err)
	}
	return nil
}

// ResolveAlerts implements Service.
func (s service) ResolveAlerts(ctx context.Context, kind string, refID uuid.UUID) error {
	err := dbgen.New(s.deps.DB.Pool).ResolveAlerts(ctx, dbgen.ResolveAlertsParams{
		Now: s.deps.Clock.Now(), Kind: kind, RefID: refID,
	})
	if err != nil {
		return fmt.Errorf("usage: resolve alerts: %w", err)
	}
	return nil
}
