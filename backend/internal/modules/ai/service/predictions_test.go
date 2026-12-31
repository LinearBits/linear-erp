package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

type allowAllPredAuthz struct{ authztest.DenyAll }

func (allowAllPredAuthz) CheckPermission(context.Context, string, string) error { return nil }

func TestPredictionReader_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, tenant.BypassContext(ctx))
	bypass := tenant.BypassContext(ctx)

	var tenantA, tenantB string
	if err := pool.QueryRow(bypass, `INSERT INTO tenants (id, name) VALUES (gen_random_uuid(), 'Pred Tenant A') RETURNING id::text`).Scan(&tenantA); err != nil {
		t.Fatalf("create tenant A: %v", err)
	}
	if err := pool.QueryRow(bypass, `INSERT INTO tenants (id, name) VALUES (gen_random_uuid(), 'Pred Tenant B') RETURNING id::text`).Scan(&tenantB); err != nil {
		t.Fatalf("create tenant B: %v", err)
	}
	t.Cleanup(func() {
		c := tenant.BypassContext(context.Background())
		_, _ = pool.Exec(c, `DELETE FROM ml_predictions WHERE tenant_id IN ($1::uuid, $2::uuid)`, tenantA, tenantB)
		_, _ = pool.Exec(c, `DELETE FROM tenants WHERE id IN ($1::uuid, $2::uuid)`, tenantA, tenantB)
	})

	if _, err := pool.Exec(bypass, `
		INSERT INTO ml_predictions (tenant_id, company_id, task, entity_type, entity_id, value, score, payload)
		VALUES
		  ($1::uuid, 'co-a', 'anomaly.ap_anomaly', 'Bill', 'bill-1', 1200, 0.91, '{"reason":"duplicate"}'),
		  ($1::uuid, 'co-a', 'churn.customer_churn', 'Customer', 'cust-1', 0.4, 0.42, '{}'),
		  ($2::uuid, 'co-b', 'anomaly.ap_anomaly', 'Bill', 'bill-b', 9999, 0.99, '{}')`,
		tenantA, tenantB,
	); err != nil {
		t.Fatalf("seed ml_predictions: %v", err)
	}

	reader := NewPredictionReader(pool).WithAuthz(allowAllPredAuthz{})
	ctxA := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantA, CompanyID: "co-a", UserID: "u1"})
	rows, err := reader.List(ctxA, "anomaly.ap_anomaly", "", "", 10)
	if err != nil || len(rows) != 1 || rows[0].EntityID != "bill-1" {
		t.Fatalf("expected only tenant A anomaly prediction, got %+v (%v)", rows, err)
	}
	summary, err := reader.Summary(ctxA)
	if err != nil || len(summary) != 2 {
		t.Fatalf("expected 2 task summaries for tenant A, got %+v (%v)", summary, err)
	}
}
