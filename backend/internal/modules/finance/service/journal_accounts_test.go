package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type countingAccountCRUD struct {
	plugincaps.CRUDPort
	gets, lists int
	maxLimit    int32
}

func (c *countingAccountCRUD) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	c.gets++
	return c.CRUDPort.Get(ctx, entity, id)
}

func (c *countingAccountCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	c.lists++
	if c.maxLimit > 0 && limit > c.maxLimit {
		limit = c.maxLimit
	}
	return c.CRUDPort.List(ctx, entity, filters, limit, offset)
}

func TestValidateJournalAccounts_BatchesAccountLookup(t *testing.T) {
	mock := newCompanyMock()
	seedHookAccounts(mock)
	counting := &countingAccountCRUD{CRUDPort: crud.NewCRUDPort(mock)}
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: counting})
	svc := &DefaultService{CompositeService: crud.NewCompositeServiceFromDeps(crud.EntityConfig{EntityName: "JournalEntry", Module: "finance"}, deps)}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	err := svc.validateJournalAccounts(ctx, "t1", "c1", []types.TransactionLedger{
		{AccountID: "a1"},
		{AccountID: "a2"},
		{AccountID: "a1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if counting.gets != 0 {
		t.Fatalf("account Gets = %d, want 0", counting.gets)
	}
	if counting.lists != 1 {
		t.Fatalf("account Lists = %d, want 1", counting.lists)
	}
}

func TestValidateJournalAccounts_HandlesRepositoryPageLimit(t *testing.T) {
	mock := newCompanyMock()
	entries := make([]types.TransactionLedger, 1001)
	for i := range entries {
		id := fmt.Sprintf("account-%04d", i)
		mock.Seed("Account", map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "is_active": true,
		})
		entries[i].AccountID = id
	}
	counting := &countingAccountCRUD{CRUDPort: crud.NewCRUDPort(mock), maxLimit: 1000}
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: counting})
	svc := &DefaultService{CompositeService: crud.NewCompositeServiceFromDeps(crud.EntityConfig{EntityName: "JournalEntry", Module: "finance"}, deps)}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if err := svc.validateJournalAccounts(ctx, "t1", "c1", entries); err != nil {
		t.Fatalf("validate 1001 existing accounts: %v", err)
	}
	if counting.lists < 2 {
		t.Fatalf("account Lists = %d, want more than one bounded batch", counting.lists)
	}
}
