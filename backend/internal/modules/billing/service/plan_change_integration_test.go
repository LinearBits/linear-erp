//go:build integration

package service_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	billingrepo "github.com/LinearBits/linear-erp/internal/modules/billing/repository"
	"github.com/LinearBits/linear-erp/internal/modules/billing/service"
	"github.com/LinearBits/linear-erp/internal/modules/billing/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestPlanDowngradeSuspendsModulesTheNewPlanLacks changes a subscription's
// price in the portal from Pro to Basic and back: the module only Pro includes
// goes off on the downgrade and comes back on the upgrade, while the module
// both plans include stays on throughout.
func TestPlanDowngradeSuspendsModulesTheNewPlanLacks(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)

	// Two optional modules: the always-on shop apps never switch off.
	var shared, proOnly string
	if err := admin.QueryRow(ctx, `
		SELECT min(code), max(code) FROM (
		  SELECT code FROM modules
		   WHERE deleted_at IS NULL AND COALESCE(is_active, true)
		     AND code NOT IN ('pos','inventory','sales','customers','returns','finance','accounting','tax',
		       'purchasing','receiving','workflow','auth','catalog','billing','pos_session','vendors',
		       'invitations','dashboard','core_dashboard','coderevision','settings','onboarding','core','hr','reports',
		       'payroll','collaboration','knowledge','ai','apikeys','edge_functions','export','observability',
		       'platformadmin','system','templates','webhooks','attachments')
		   ORDER BY code LIMIT 2) m`).Scan(&shared, &proOnly); err != nil || shared == proOnly {
		t.Skipf("need two optional modules: %v", err)
	}
	tenantID := uuid.NewString()
	suffix := uuid.NewString()[:8]
	basic, pro := "it-basic-"+suffix, "it-pro-"+suffix
	basicPrice, proPrice := "price_basic_"+suffix, "price_pro_"+suffix
	if _, err := admin.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Downgrade Co')`, tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		for _, q := range []string{
			`DELETE FROM billing.stripe_webhook_events WHERE tenant_id = $1`,
			`DELETE FROM stripe_subscriptions WHERE tenant_id = $1`,
			`DELETE FROM tenant_modules WHERE tenant_id = $1`,
			`DELETE FROM tenants WHERE id = $1`,
		} {
			_, _ = admin.Exec(bg, q, tenantID)
		}
		_, _ = admin.Exec(bg, `DELETE FROM platform_plans WHERE code = ANY($1)`, []string{basic, pro})
	})

	repo := billingrepo.NewRepository(testutil.OpenIntegrationRLSDBPool(t, ctx))
	svc := service.NewService(repo, nil)
	operator := tenant.WithScope(ctx, tenant.Scope{UserID: "op", Role: "platform_admin"})
	for _, p := range []types.Plan{
		{Code: basic, Name: "Basic", StripePriceMonthly: basicPrice, IncludedModules: []string{shared}, IsActive: true},
		{Code: pro, Name: "Pro", StripePriceMonthly: proPrice, IncludedModules: []string{shared, proOnly}, IsActive: true},
	} {
		if _, err := svc.CreatePlan(operator, p); err != nil {
			t.Fatalf("create plan %s: %v", p.Code, err)
		}
	}

	now := time.Now().Unix()
	subscription := func(created int64, price string) []byte {
		b, _ := json.Marshal(map[string]any{
			"id": "evt_" + uuid.NewString(), "type": "customer.subscription.updated", "created": created,
			"data": map[string]any{"object": map[string]any{
				"id": "sub_" + tenantID, "customer": "cus_" + suffix, "status": "active",
				// Checkout stamped Pro; a plan change in the portal only swaps the price.
				"metadata": map[string]any{"tenant_id": tenantID, "plan_code": pro},
				"items":    map[string]any{"data": []any{map[string]any{"id": "si_1", "quantity": 1, "price": map[string]any{"id": price}}}},
			}},
		})
		return b
	}
	expect := func(step, wantPlan string, wantShared, wantProOnly bool) {
		t.Helper()
		var plan string
		var sharedOn, proOnlyOn bool
		if err := admin.QueryRow(ctx, `
			SELECT COALESCE(t.subscription_plan, ''),
			       EXISTS (SELECT 1 FROM tenant_modules WHERE tenant_id = t.id AND module_code = $2 AND enabled AND deleted_at IS NULL),
			       EXISTS (SELECT 1 FROM tenant_modules WHERE tenant_id = t.id AND module_code = $3 AND enabled AND deleted_at IS NULL)
			  FROM tenants t WHERE t.id = $1`, tenantID, shared, proOnly).Scan(&plan, &sharedOn, &proOnlyOn); err != nil {
			t.Fatal(err)
		}
		if plan != wantPlan || sharedOn != wantShared || proOnlyOn != wantProOnly {
			t.Fatalf("%s: plan=%q %s on=%v %s on=%v; want %q %v %v", step, plan, shared, sharedOn, proOnly, proOnlyOn, wantPlan, wantShared, wantProOnly)
		}
	}

	for _, step := range []struct {
		name, price, plan string
		proOnlyOn         bool
	}{
		{"subscribe to Pro", proPrice, pro, true},
		{"downgrade to Basic", basicPrice, basic, false},
		{"upgrade back to Pro", proPrice, pro, true},
	} {
		now += 10
		if retry, err := svc.ProcessWebhook(ctx, subscription(now, step.price)); err != nil {
			t.Fatalf("%s: retry=%v err=%v", step.name, retry, err)
		}
		expect(step.name, step.plan, true, step.proOnlyOn)
	}
}
