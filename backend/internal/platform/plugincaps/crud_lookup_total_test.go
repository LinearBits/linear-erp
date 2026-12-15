package plugincaps_test

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// countOnRequestPort counts a list's rows only when the filters ask for it,
// as the Postgres repository does (the mock repository always counts).
type countOnRequestPort struct{ plugincaps.CRUDPort }

func (p countOnRequestPort) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	items, total, err := p.CRUDPort.List(ctx, entity, filters, limit, offset)
	if asked, _ := filters["include_total"].(bool); !asked {
		total = 0
	}
	return items, total, err
}

// The CRUD-backed lookups return a page and its total. They used to pass the
// caller's filters on as they were, so the total was always 0 and a caller
// paging by it (the POS product list's "has more") stopped after one page.
func TestCRUDLookupsReturnTheListTotal(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	for _, id := range []string{"p1", "p2", "p3"} {
		mock.Seed("Product", map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "name": id})
		mock.Seed("PurchaseOrder", map[string]any{"id": "po-" + id, "tenant_id": "t1", "company_id": "c1"})
		mock.Seed("Employee", map[string]any{"id": "e-" + id, "tenant_id": "t1", "company_id": "c1"})
	}
	port := countOnRequestPort{crud.NewCRUDPort(mock)}
	ctx := context.Background()

	page, err := plugincaps.NewCRUDCatalogLookup(port).ListProducts(ctx, plugincaps.CatalogProductsQuery{Limit: 2})
	if err != nil || len(page.Items) != 2 || page.Total != 3 {
		t.Fatalf("ListProducts: %d items, total %d, err %v; want 2 of 3", len(page.Items), page.Total, err)
	}
	filters := map[string]any{"company_id": "c1"}
	if _, total, err := plugincaps.NewCRUDPurchasingLookup(port).ListPurchaseOrders(ctx, filters, 2, 0); err != nil || total != 3 {
		t.Fatalf("ListPurchaseOrders total = %d, err %v; want 3", total, err)
	}
	if _, total, err := plugincaps.NewCRUDHRLookup(port).ListEmployees(ctx, filters, 2, 0); err != nil || total != 3 {
		t.Fatalf("ListEmployees total = %d, err %v; want 3", total, err)
	}
	if _, asked := filters["include_total"]; asked {
		t.Fatal("the caller's filter map must not be written to")
	}
	// A caller that reads rows only keeps its opt-out: no count is asked for.
	rowsOnly := map[string]any{"company_id": "c1", "__skip_total": true}
	if rows, total, err := plugincaps.NewCRUDHRLookup(port).ListEmployees(ctx, rowsOnly, 2, 0); err != nil || len(rows) != 2 || total != 0 {
		t.Fatalf("rows-only list: %d rows, total %d, err %v; want 2 rows and no count", len(rows), total, err)
	}
}
