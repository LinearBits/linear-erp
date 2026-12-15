//go:build integration

package purchasing

import (
	"context"
	"math"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The committed value of open purchase orders on Postgres: each line's open
// share of its derived value, the header discount in proportion, the
// approval rate of a foreign order, and the orders in the period only.
func TestCommitmentsPortOpenOrders(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	ctx = db.ContextWithTx(ctx, tx)

	tn, co := uuid.NewString(), "co-"+uuid.NewString()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Commitments Tenant')`, tn)
	exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Commitments Co', 'USD')`, co, tn)
	// po-1's lines: wood 10 x 30, half received; a mug 1 x 100, not
	// received. A cancelled order and one from 2025 do not count.
	wood, mug := "wood-"+co, "mug-"+co
	exec(`INSERT INTO products (id, tenant_id, company_id, name, inventory_account) VALUES
		($3, $1::uuid, $2, 'Wood', 'raw_materials_inventory'), ($4, $1::uuid, $2, 'Mug', 'inventory')`, tn, co, wood, mug)
	exec(`INSERT INTO purchase_orders (id, tenant_id, company_id, status, total, tax_total, approved_at) VALUES
		('po-1-'||$2, $1::uuid, $2, 'partially_received', 440, 40, '2026-03-01'),
		('po-cancelled-'||$2, $1::uuid, $2, 'cancelled', 900, 0, '2026-03-01'),
		('po-2025-'||$2, $1::uuid, $2, 'approved', 900, 0, '2025-03-01')`, tn, co)
	exec(`INSERT INTO purchase_order_items (id, tenant_id, company_id, purchase_order_id, product_id, quantity, received_quantity, unit_price, line_total) VALUES
		('poi-wood-'||$2, $1::uuid, $2, 'po-1-'||$2, $3, 10, 5, 30, 300), ('poi-mug-'||$2, $1::uuid, $2, 'po-1-'||$2, $4, 1, 0, 100, 100),
		('poi-cancelled-'||$2, $1::uuid, $2, 'po-cancelled-'||$2, $4, 9, 0, 100, 900), ('poi-2025-'||$2, $1::uuid, $2, 'po-2025-'||$2, $4, 9, 0, 100, 900)`, tn, co, wood, mug)
	po1 := "po-1-" + co

	port := NewCommitmentsPort(pool)
	start, end := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	year := plugincaps.OpenOrderScope{TenantID: tn, CompanyID: co, From: &start, To: &end}
	ids, err := port.OpenOrderProductIDs(ctx, year)
	sort.Strings(ids)
	if want := []string{mug, wood}; err != nil || !reflect.DeepEqual(ids, want) {
		t.Fatalf("open order products = %v, %v; want %v (po-1 only)", ids, err, want)
	}
	commitment := func(s plugincaps.OpenOrderScope, products []string, unlinked bool) plugincaps.OpenOrderCommitment {
		t.Helper()
		got, err := port.OpenOrderCommitment(ctx, s, products, unlinked)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	rawMaterials := func() plugincaps.OpenOrderCommitment { return commitment(year, []string{wood}, false) }
	inventory := func() plugincaps.OpenOrderCommitment { return commitment(year, []string{mug}, true) }

	exec(`UPDATE purchase_orders SET currency = 'USD', exchange_rate = 2 WHERE id = $1`, po1)
	if got := rawMaterials(); got.Value != 150 || got.MissingRates != 0 {
		t.Fatalf("base-currency order with stale rate = %+v; want 150", got)
	}
	exec(`UPDATE purchase_orders SET currency = 'EUR', exchange_rate = NULL WHERE id = $1`, po1)
	if got := rawMaterials(); got.MissingRates != 1 {
		t.Fatalf("foreign-currency order without approval exchange rate = %+v; want a missing rate", got)
	}
	if got := commitment(year, nil, false); got.Value != 0 || got.MissingRates != 0 {
		t.Fatalf("no lines selected = %+v; want zero and no missing rate", got)
	}
	exec(`UPDATE purchase_orders SET exchange_rate = 'NaN'::numeric WHERE id = $1`, po1)
	if got := rawMaterials(); got.MissingRates != 1 {
		t.Fatalf("foreign-currency order with non-finite exchange rate = %+v", got)
	}
	exec(`UPDATE purchase_orders SET exchange_rate = 2 WHERE id = $1`, po1)
	if got := rawMaterials(); got.Value != 300 || got.MissingRates != 0 {
		t.Fatalf("open foreign-currency raw materials = %+v; want 300", got)
	}
	exec(`UPDATE purchase_orders SET currency = NULL, exchange_rate = NULL WHERE id = $1`, po1)
	if got := rawMaterials(); got.Value != 150 {
		t.Fatalf("open raw materials = %+v; want 150", got)
	}
	if got := inventory(); got.Value != 100 {
		t.Fatalf("open stock = %+v; want 100", got)
	}
	excluded := year
	excluded.ExcludeOrderID = po1
	if got := commitment(excluded, []string{mug}, true); got.Value != 0 {
		t.Fatalf("the checked PO is left out: %+v", got)
	}
	if ids, err := port.OpenOrderProductIDs(ctx, excluded); err != nil || len(ids) != 0 {
		t.Fatalf("products without the checked PO = %v, %v", ids, err)
	}
	// A line without a product counts only where unlinked lines do.
	exec(`INSERT INTO purchase_order_items (id, tenant_id, company_id, purchase_order_id, quantity, received_quantity, unit_price, line_total)
		VALUES ('poi-free-'||$2, $1::uuid, $2, $3, 2, 0, 25, 50)`, tn, co, po1)
	exec(`UPDATE purchase_orders SET total = 490 WHERE id = $1`, po1)
	if got := inventory(); got.Value != 150 {
		t.Fatalf("stock with an unlinked line = %+v; want 150", got)
	}
	if got := rawMaterials(); got.Value != 150 {
		t.Fatalf("raw materials ignore the unlinked line = %+v; want 150", got)
	}
	exec(`DELETE FROM purchase_order_items WHERE id = 'poi-free-'||$1`, co)
	exec(`UPDATE purchase_orders SET total = 440 WHERE id = $1`, po1)
	// The header discount reduces every line's open commitment in the same
	// proportion as receiving uses for its unit costs.
	exec(`UPDATE purchase_orders SET discount_total = 40, total = 400 WHERE id = $1`, po1)
	if got := rawMaterials(); got.Value != 135 {
		t.Fatalf("discounted raw materials commitment = %+v; want 135", got)
	}
	if got := inventory(); got.Value != 90 {
		t.Fatalf("discounted inventory commitment = %+v; want 90", got)
	}
	// With supplier prices that include tax the lines carry it: the 400 of
	// lines less 40 of discount is 360, of which 36 is tax. The open orders
	// count net of it, as the approval charged the budget.
	exec(`UPDATE purchase_orders SET tax_total = 36, total = 360 WHERE id = $1`, po1)
	if got := inventory(); math.Abs(got.Value-81) > 1e-9 {
		t.Fatalf("tax-inclusive inventory commitment = %+v; want 81 (90 less its tax)", got)
	}
	exec(`UPDATE purchase_orders SET tax_total = 40, total = 400 WHERE id = $1`, po1)
	// The order is dated by the company's day: approved at 22:30 UTC on the
	// last day of 2025 is 1 January 2026 in Cairo.
	exec(`UPDATE purchase_orders SET approved_at = '2025-12-31T22:30:00Z' WHERE id = $1`, po1)
	if got := inventory(); got.Value != 0 {
		t.Fatalf("an order of 2025 in UTC counted in 2026 = %+v", got)
	}
	exec(`UPDATE companies SET timezone = 'Africa/Cairo' WHERE id = $1`, co)
	if got := inventory(); got.Value != 90 {
		t.Fatalf("an order of 1 January 2026 in Cairo = %+v; want 90", got)
	}
	exec(`UPDATE companies SET timezone = 'Not/AZone' WHERE id = $1`, co)
	if got := inventory(); got.Value != 0 {
		t.Fatalf("an unknown timezone reads as UTC = %+v", got)
	}
	exec(`UPDATE purchase_orders SET approved_at = '2026-03-01' WHERE id = $1`, po1)
	// A stale stored line_total must not reduce the commitment below the
	// value derived from quantity, price and line discount.
	exec(`UPDATE purchase_order_items SET line_total = 1 WHERE id = 'poi-mug-'||$1`, co)
	if got := inventory(); got.Value != 90 {
		t.Fatalf("stale line total inventory commitment = %+v; want 90", got)
	}
	// Non-finite pricing reaches the caller as such (budgeting refuses it).
	exec(`UPDATE purchase_order_items SET unit_price = 'NaN'::numeric WHERE id = 'poi-mug-'||$1`, co)
	if got := inventory(); !math.IsNaN(got.Value) {
		t.Fatalf("non-finite order pricing = %+v; want NaN", got)
	}
}
