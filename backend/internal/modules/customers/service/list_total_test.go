package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// countOnRequestCRUD answers a list's total only when the filters ask for it
// (include_total), as the entity repository does.
type countOnRequestCRUD struct{ plugincaps.CRUDPort }

func (p countOnRequestCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	rows, total, err := p.CRUDPort.List(ctx, entity, filters, limit, offset)
	if filters["include_total"] != true {
		total = 0
	}
	return rows, total, err
}

// The customer and interaction lists report how many rows there are, not 0.
func TestListsReportTheirTotal(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := testutil.NewMockEntityRepository()
	for _, id := range []string{"c1", "c2"} {
		repo.Seed("Customer", map[string]any{"id": id, "tenant_id": "tenant-test", "company_id": "company-test", "full_name": "Customer " + id})
	}
	repo.Seed("CustomerInteraction", map[string]any{
		"id": "int-1", "tenant_id": "tenant-test", "company_id": "company-test",
		"entity_type": "customer", "entity_id": "c1", "channel": "call", "body": "hello",
	})
	deps := customersPushDeps(repo)
	deps.CRUD = countOnRequestCRUD{crud.NewCRUDPort(repo)}
	svc := NewService(deps)

	customers, err := svc.ListCustomersTyped(ctx, types.ListCustomersRequest{Page: 1, Size: 1})
	if err != nil || customers.Total != 2 {
		t.Fatalf("customer list total = %+v (err %v), want 2", customers, err)
	}
	interactions, err := svc.ListInteractions(ctx, types.ListInteractionsRequest{EntityType: "customer", EntityID: "c1", Page: 1, Size: 10})
	if err != nil || interactions.Total != 1 {
		t.Fatalf("interaction list total = %+v (err %v), want 1", interactions, err)
	}
}
