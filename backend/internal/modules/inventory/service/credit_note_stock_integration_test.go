//go:build integration

package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// A sales credit note restocks only its lines marked restock (goods the
// customer returned), and voiding it takes them back out as an adjustment,
// not as a sale that would count as demand.
func TestCreditNoteRestockIsOptInAndVoidIsAnAdjustment(t *testing.T) {
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	warehouseID, returned, kept := uuid.NewString(), uuid.NewString(), uuid.NewString()
	ctx, cancel := context.WithTimeout(tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: tenantID, CompanyID: companyID, UserID: "credit-note-test", Role: "tenant_admin",
	}), 30*time.Second)
	defer cancel()

	pool := testutil.OpenIntegrationPool(t, context.Background())
	ensureConcurrentStockFixtures(ctx, t, pool, tenantID, companyID, returned, warehouseID)
	if _, err := pool.Exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Kept')`, kept, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"stock_movements", "stock_levels", "products", "warehouses", "companies"} {
			_, _ = pool.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = pool.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	entityRepo := repository.NewPostgresEntityRepository(pool)
	registry := pluginkit.NewServiceRegistry()
	inventoryservice.RegisterInventoryTestCapabilities(registry, crud.NewCRUDPort(entityRepo))
	svc := inventoryservice.NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(entityRepo), Registry: registry, DB: pool,
		EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(pool),
	}))

	noteID := uuid.NewString()
	note := map[string]any{
		"id": noteID, "tenant_id": tenantID, "company_id": companyID, "invoice_number": "CN-1",
		"warehouse_id": warehouseID,
		"items": []any{
			map[string]any{"product_id": returned, "quantity": 2, "restock": true},
			map[string]any{"product_id": kept, "quantity": 5},
		},
	}
	onHand := func(productID string) float64 {
		t.Helper()
		var q float64
		_ = pool.QueryRow(ctx, `SELECT COALESCE(SUM(quantity_on_hand),0) FROM stock_levels WHERE tenant_id = $1 AND product_id = $2`, tenantID, productID).Scan(&q)
		return q
	}

	if err := svc.RestockCreditNote(ctx, note); err != nil {
		t.Fatalf("restock: %v", err)
	}
	if got := onHand(returned); got != 2 {
		t.Fatalf("returned line on hand = %v, want 2", got)
	}
	if got := onHand(kept); got != 0 {
		t.Fatalf("allowance line moved stock: on hand = %v", got)
	}
	if err := svc.RestockCreditNote(ctx, note); err != nil || onHand(returned) != 2 {
		t.Fatalf("retry restocked again: %v on hand %v", err, onHand(returned))
	}

	if err := svc.UnstockVoidedCreditNote(ctx, note); err != nil {
		t.Fatalf("void: %v", err)
	}
	if got := onHand(returned); got != 0 {
		t.Fatalf("after void on hand = %v, want 0", got)
	}
	var voidType string
	if err := pool.QueryRow(ctx, `SELECT movement_type FROM stock_movements WHERE tenant_id = $1 AND reference_type = 'credit_note_void' AND reference_id = $2`, tenantID, noteID).Scan(&voidType); err != nil {
		t.Fatal(err)
	}
	if voidType != "adjustment" {
		t.Fatalf("void movement type = %q, want adjustment", voidType)
	}
}
