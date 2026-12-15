package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type countingModifierCRUD struct {
	plugincaps.CRUDPort
	getCalls  int
	listCalls int
}

func (c *countingModifierCRUD) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	if entity == "POSModifierOption" {
		c.getCalls++
	}
	return c.CRUDPort.Get(ctx, entity, id)
}

func (c *countingModifierCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == "POSModifierOption" {
		c.listCalls++
	}
	return c.CRUDPort.List(ctx, entity, filters, limit, offset)
}

func TestResolveSaleModifierDelta_BatchesAndRounds(t *testing.T) {
	base := testutil.NewMockEntityRepository()
	base.Seed("POSModifierOption", map[string]any{
		"id": "m1", "tenant_id": "t1", "company_id": "c1", "price_delta": 0.1, "is_active": true,
	})
	base.Seed("POSModifierOption", map[string]any{
		"id": "m2", "tenant_id": "t1", "company_id": "c1", "price_delta": 0.2, "is_active": true,
	})
	base.Seed("POSModifierOption", map[string]any{
		"id": "m-other-co", "tenant_id": "t1", "company_id": "c2", "price_delta": 5.0, "is_active": true,
	})
	base.Seed("POSModifierOption", map[string]any{
		"id": "m-inactive", "tenant_id": "t1", "company_id": "c1", "price_delta": 1.0, "is_active": false,
	})
	base.Seed("POSModifierOption", map[string]any{
		"id": "m-archived", "tenant_id": "t1", "company_id": "c1", "price_delta": 1.0, "is_active": true, "archived": true,
	})

	repo := &countingModifierCRUD{CRUDPort: crud.NewCRUDPort(base)}
	svc := &DefaultService{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "cashier"})

	// Multiple modifiers (including duplicate m1) must load in 1 batched List call and round cleanly.
	delta, err := svc.resolveSaleModifierDelta(ctx, repo, "t1", "c1", []string{"m1", "m2", "m1"}, 2)
	if err != nil {
		t.Fatalf("resolveSaleModifierDelta: %v", err)
	}
	if delta != 0.4 {
		t.Fatalf("delta = %.17f, want exact 0.4", delta)
	}
	if repo.getCalls != 0 || repo.listCalls != 1 {
		t.Fatalf("expected 0 Get calls and 1 batched List call, got gets=%d lists=%d", repo.getCalls, repo.listCalls)
	}

	// Cross-company, inactive, archived, and missing modifiers must all be rejected.
	for _, bad := range []string{"m-other-co", "m-inactive", "m-archived", "m-missing"} {
		if _, err := svc.resolveSaleModifierDelta(ctx, repo, "t1", "c1", []string{bad}, 2); err == nil {
			t.Fatalf("expected modifier %q to be rejected", bad)
		}
	}
}
