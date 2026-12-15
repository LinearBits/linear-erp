package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A sale's stock movements are read by their reference pair, the key stock
// movements are indexed on: the movement a void of the same sale records
// under its own reference type is not one of them, nor is another sale's.
func TestSaleStockMovementsAreReadByTheirReference(t *testing.T) {
	filters := saleStockMovementFilters("t1", "c1", "s1")
	if filters["reference_type"] != "sale" || filters["reference_id"] != "s1" ||
		filters["tenant_id"] != "t1" || filters["company_id"] != "c1" || filters["__skip_total"] != true {
		t.Fatalf("filters = %v", filters)
	}

	repo := testutil.NewMockEntityRepository()
	movement := func(id, referenceType, referenceID, movementType string) map[string]any {
		return map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1",
			"reference_type": referenceType, "reference_id": referenceID, "movement_type": movementType,
			"quantity": -2.0, "unit_cost": 6.0,
		}
	}
	repo.Seed("StockMovement",
		movement("m-sale", "sale", "s1", "sale"),
		movement("m-void", "void_reversal", "s1", "void_reversal"),
		movement("m-other-sale", "sale", "s2", "sale"),
	)
	rows, err := listSaleStockMovements(testutil.ScopedContext(t, "t1", "c1", "u1", "cashier"), crud.NewCRUDPort(repo), "t1", "c1", "s1")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0]["id"] != "m-sale" {
		t.Fatalf("sale s1's movements = %v, want only m-sale", rows)
	}
	if rows, err := listSaleStockMovements(context.Background(), nil, "t1", "c1", "s1"); err != nil || rows != nil {
		t.Fatalf("no repository: rows %v, err %v", rows, err)
	}
}
