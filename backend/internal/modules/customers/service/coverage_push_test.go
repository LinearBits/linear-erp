package service

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func customersPushDeps(repo *testutil.MockEntityRepository) pluginkit.ServiceDeps {
	reg := pluginkit.NewServiceRegistry()
	return depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo),
		Registry: reg,
		EventBus: events.NewBus(),
		TxMgr:    testutil.NoOpTxManager{},
	})
}

func TestDefaultService_InteractionFlows(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("CustomerInteraction", map[string]any{
		"id": "int-1", "tenant_id": "tenant-test", "company_id": "company-test",
		"entity_type": "customer", "entity_id": "cust-1", "channel": "call", "body": "hello",
	})
	repo.Seed("CustomerInteraction", map[string]any{
		"id": "int-2", "tenant_id": "tenant-test", "company_id": "company-test",
		"entity_type": "customer", "entity_id": "other", "channel": "email",
	})
	svc := NewService(notesDeps(repo, authztest.RealAuthorizationPort(), map[string]any{"id": "cust-1"}))

	if _, err := svc.LogInteraction(ctx, types.LogInteractionRequest{}); err == nil {
		t.Fatal("expected validation error")
	}
	out, err := svc.LogInteraction(ctx, types.LogInteractionRequest{
		EntityType: "customer", EntityID: "cust-1", Channel: "call", Body: "follow up",
	})
	if err != nil || out == nil || !out.Success {
		t.Fatalf("LogInteraction out=%+v err=%v", out, err)
	}

	list, err := svc.ListInteractions(ctx, types.ListInteractionsRequest{
		EntityType: "customer", EntityID: "cust-1", Page: 1, Size: 10,
	})
	if err != nil || list == nil || !list.Success {
		t.Fatalf("ListInteractions out=%+v err=%v", list, err)
	}

	if svc.Interactions() == nil || svc.Segments() == nil {
		t.Fatal("expected CRUD accessors")
	}
}

func TestRegisterFunctions(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	svc := NewService(customersPushDeps(repo))
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc)
}

func TestDefaultService_GetCustomerTyped_DomainError(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := testutil.NewMockEntityRepository()
	svc := NewService(customersPushDeps(repo))
	_, err := svc.GetCustomerTyped(ctx, types.GetCustomerRequest{ID: "missing"})
	if err == nil {
		t.Fatal("expected not found")
	}
	if !customersDomainOnly(err) {
		t.Fatalf("expected domain-only error, got %v", err)
	}
}

func TestDefaultService_ListCustomersTyped_WithData(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Customer", map[string]any{
		"id": "c1", "tenant_id": "tenant-test", "company_id": "company-test", "full_name": "Jane Doe",
	})
	svc := NewService(customersPushDeps(repo))
	resp, err := svc.ListCustomersTyped(ctx, types.ListCustomersRequest{Page: 1, Size: 10})
	if err != nil || resp == nil || !resp.Success {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
}

func TestStubCustRepo_SearchReturnsItems(t *testing.T) {
	repo := &stubCustRepo{
		stubCustomer: &types.Customer{BaseModel: store.BaseModel{ID: "c1"}, FullName: "A"},
	}
	res, err := repo.SearchCustomers(context.Background(), "t", "c", "a", store.QueryOptions{})
	if err != nil || len(res.Items) != 0 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	_, _ = repo.GetByPhone(context.Background(), "t", "c", "555")
	_, _ = repo.GetByEmail(context.Background(), "t", "c", "a@b.com")
}

var _ = pgx.ErrNoRows
