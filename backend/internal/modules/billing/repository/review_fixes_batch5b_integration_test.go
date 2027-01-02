//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestSyncTenantPlanPrioritizesActiveOverNewerCanceledSubscription(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)

	tenantID := uuid.NewString()
	customerID := "cus_" + uuid.NewString()[:8]
	activeSubID := "sub_active_" + uuid.NewString()[:8]
	canceledSubID := "sub_canceled_" + uuid.NewString()[:8]
	if _, err := admin.Exec(ctx, `
		INSERT INTO tenants (id, name, subscription_status, subscription_plan)
		VALUES ($1::uuid, 'Sub Priority Co', 'none', '')`, tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = admin.Exec(bg, `DELETE FROM stripe_subscriptions WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = admin.Exec(bg, `DELETE FROM tenant_modules WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = admin.Exec(bg, `DELETE FROM tenants WHERE id = $1::uuid`, tenantID)
	})

	now := time.Now().UTC()
	if _, err := admin.Exec(ctx, `
		INSERT INTO stripe_subscriptions (
			id, tenant_id, stripe_customer_id, stripe_subscription_id, stripe_price_id,
			plan_code, status, created_at
		) VALUES
			($1::uuid, $2::uuid, $3, $4, 'price_growth', 'growth', 'active', $5),
			($6::uuid, $2::uuid, $3, $7, 'price_starter', 'starter', 'canceled', $8)`,
		uuid.NewString(), tenantID, customerID, activeSubID, now.Add(-2*time.Hour),
		uuid.NewString(), canceledSubID, now.Add(-5*time.Minute),
	); err != nil {
		t.Fatal(err)
	}

	repo := NewRepository(testutil.OpenIntegrationRLSDBPool(t, ctx))
	tenantCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID})
	if err := repo.SyncTenantPlan(tenantCtx, tenantID); err != nil {
		t.Fatalf("SyncTenantPlan: %v", err)
	}

	var status, plan string
	if err := admin.QueryRow(ctx, `
		SELECT COALESCE(subscription_status, ''), COALESCE(subscription_plan, '')
		  FROM tenants WHERE id = $1::uuid`, tenantID).Scan(&status, &plan); err != nil {
		t.Fatal(err)
	}
	if status != "active" || plan != "growth" {
		t.Fatalf("tenant subscription after SyncTenantPlan = status:%q plan:%q, want active/growth", status, plan)
	}
}
