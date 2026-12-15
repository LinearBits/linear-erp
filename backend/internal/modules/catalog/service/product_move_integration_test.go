//go:build integration

package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/refguard"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// forecastMoveParticipants are what the forecasting module hands the catalog
// (forecasting.product_move) for its rows.
var forecastMoveParticipants = []string{
	`UPDATE forecast_models SET company_id = $2 WHERE product_id = $1 RETURNING 1`,
	`UPDATE forecast_predictions SET company_id = $2 WHERE product_id = $1 RETURNING 1`,
}

// A product with forecasts moves to another company in one statement with
// the forecasting module's participants, also for a tenant that turned
// forecasting off: its forecast rows reference it by company. A move without
// them is refused in the catalog's words: by the database at the end of the
// statement where it holds that key (coupled layout), by refguard right
// after it where the suite schemas dropped it. So is a move that would leave
// another suite's rows (a batch) behind.
func TestMoveProductCompanyCarriesParticipantsInOneStatement(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	ctx = db.ContextWithTx(ctx, tx)

	tn, from, to := uuid.NewString(), "co-"+uuid.NewString(), "co-"+uuid.NewString()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Move Tenant')`, tn)
	for _, c := range []string{from, to} {
		exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, $1, 'USD')`, c, tn)
	}
	product, model := "p-"+from, "fm-"+from
	exec(`INSERT INTO products (id, tenant_id, company_id, name) VALUES ($1, $2::uuid, $3, 'Moved')`, product, tn, from)
	exec(`INSERT INTO forecast_models (id, tenant_id, company_id, product_id, name) VALUES ($1, $2::uuid, $3, $4, 'Demand')`, model, tn, from, product)
	exec(`INSERT INTO forecast_predictions (id, tenant_id, company_id, model_id, product_id, predicted_value, period_start, period_end)
		VALUES ($1, $2::uuid, $3, $4, $5, 3, '2026-10-01', '2026-10-31')`, "fp-"+from, tn, from, model, product)

	refguard.Default().Bind(pool)
	t.Cleanup(func() { refguard.Default().Bind(nil) })
	refusedMove := func(what, target string, participants []string) {
		t.Helper()
		sp, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = sp.Rollback(ctx) }()
		_, err = moveProductCompany(db.ContextWithTx(ctx, sp), product, target, participants)
		if !apperr.IsConflict(err) || !strings.Contains(err.Error(), "cannot move with it") {
			t.Fatalf("move %s = %v; want the catalog's conflict", what, err)
		}
	}
	refusedMove("without the forecasts", to, nil)

	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tn})
	svc := &DefaultService{deps: pluginkit.ServiceDeps{Registry: forecastingOffFor(t, tn, forecastMoveParticipants)}}
	participants, err := svc.productMoveParticipants(ctx)
	if err != nil || len(participants) != len(forecastMoveParticipants) {
		t.Fatalf("participants with forecasting off for the tenant = %v, %v", participants, err)
	}
	moved, err := moveProductCompany(ctx, product, to, participants)
	if err != nil || !moved {
		t.Fatalf("move = %v, %v", moved, err)
	}
	var models, predictions, left int
	if err := tx.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM forecast_models WHERE product_id = $1 AND company_id = $2),
			(SELECT count(*) FROM forecast_predictions WHERE product_id = $1 AND company_id = $2),
			(SELECT count(*) FROM forecast_models WHERE product_id = $1 AND company_id = $3)
				+ (SELECT count(*) FROM forecast_predictions WHERE product_id = $1 AND company_id = $3)`,
		product, to, from).Scan(&models, &predictions, &left); err != nil {
		t.Fatal(err)
	}
	if models != 1 || predictions != 1 || left != 0 {
		t.Fatalf("forecasts in the new company = %d models, %d predictions (%d left behind); want 1 and 1", models, predictions, left)
	}
	// A batch (supply) keeps the product by company and does not move with it.
	exec(`INSERT INTO batches (id, tenant_id, company_id, product_id) VALUES ($1, $2::uuid, $3, $4)`, "b-"+from, tn, to, product)
	refusedMove("away from its batch", from, participants)

	if sql := productCompanyMoveSQL([]string{" ", forecastMoveParticipants[0]}); strings.Count(sql, " AS (") != 6 {
		t.Fatalf("blank participants must be skipped:\n%s", sql)
	}
}
