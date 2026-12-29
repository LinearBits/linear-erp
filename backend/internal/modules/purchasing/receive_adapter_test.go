package purchasing

import (
	"context"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestApplyPurchaseOrderLineUnitCosts_AllocatesApprovedSubtotal(t *testing.T) {
	lines := []plugincaps.PurchaseOrderReceiptLine{{Ordered: 10}, {Ordered: 5}, {Ordered: 0}}
	if err := applyPurchaseOrderLineUnitCosts(lines, []float64{100, 300, 0}, 360, 2); err != nil {
		t.Fatal(err)
	}
	for i, want := range []float64{9, 54, 0} {
		if math.Abs(lines[i].UnitCost-want) > 1e-9 {
			t.Fatalf("line %d unit cost = %v, want %v", i, lines[i].UnitCost, want)
		}
	}

	noDiscount := []plugincaps.PurchaseOrderReceiptLine{{Ordered: 4}}
	if err := applyPurchaseOrderLineUnitCosts(noDiscount, []float64{20}, 20, 2); err != nil {
		t.Fatal(err)
	}
	if noDiscount[0].UnitCost != 5 {
		t.Fatalf("unit cost without header discount = %v, want 5", noDiscount[0].UnitCost)
	}
	fullyDiscounted := []plugincaps.PurchaseOrderReceiptLine{{Ordered: 1}}
	if err := applyPurchaseOrderLineUnitCosts(fullyDiscounted, []float64{10}, 0, 2); err != nil || fullyDiscounted[0].UnitCost != 0 {
		t.Fatalf("approved zero subtotal = %+v, err %v", fullyDiscounted, err)
	}
}

func TestPurchaseOrderReceiptCostUsesApprovedNetAndRejectsInvalidAmounts(t *testing.T) {
	fullyDiscounted, err := purchaseOrderReceiptLineNet(plugincaps.PurchaseOrderReceiptLine{Ordered: 0.3}, 0)
	if err != nil || fullyDiscounted != 0 {
		t.Fatalf("fully discounted line net = %v, err=%v, want zero", fullyDiscounted, err)
	}
	rounded, err := purchaseOrderReceiptLineNet(plugincaps.PurchaseOrderReceiptLine{Ordered: 1}, 0.01)
	if err != nil || rounded != 0.01 {
		t.Fatalf("approved rounded line net = %v, err=%v, want 0.01", rounded, err)
	}
	line := plugincaps.PurchaseOrderReceiptLine{Ordered: 2, Received: 1}
	for _, tc := range []struct {
		name string
		line plugincaps.PurchaseOrderReceiptLine
		net  float64
	}{
		{name: "nonfinite received", line: plugincaps.PurchaseOrderReceiptLine{Ordered: 2, Received: math.Inf(1)}},
		// Up to the largest over-receipt allowance (100%) is a valid state.
		{name: "received exceeds the largest allowance", line: plugincaps.PurchaseOrderReceiptLine{Ordered: 2, Received: 4.5}},
		{name: "zero ordered", line: plugincaps.PurchaseOrderReceiptLine{Ordered: 0}},
		{name: "negative approved net", line: line, net: -1},
		{name: "nonfinite approved net", line: line, net: math.NaN()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := purchaseOrderReceiptLineNet(tc.line, tc.net); !apperr.IsConflict(err) {
				t.Fatalf("line net returned %v, want conflict", err)
			}
		})
	}
	for _, tc := range []struct {
		name   string
		lines  []plugincaps.PurchaseOrderReceiptLine
		nets   []float64
		header float64
	}{
		{name: "nonfinite header", lines: []plugincaps.PurchaseOrderReceiptLine{{Ordered: 2}}, nets: []float64{10}, header: math.NaN()},
		{name: "subtotal above line net", lines: []plugincaps.PurchaseOrderReceiptLine{{Ordered: 2}}, nets: []float64{10}, header: 11},
		{name: "nonfinite net", lines: []plugincaps.PurchaseOrderReceiptLine{{Ordered: 2}}, nets: []float64{math.Inf(1)}},
		{name: "nonfinite aggregate", lines: []plugincaps.PurchaseOrderReceiptLine{{Ordered: 1}, {Ordered: 1}}, nets: []float64{math.MaxFloat64, math.MaxFloat64}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := applyPurchaseOrderLineUnitCosts(tc.lines, tc.nets, tc.header, 2); !apperr.IsConflict(err) {
				t.Fatalf("unit cost returned %v, want conflict", err)
			}
		})
	}
}

func TestPurchasingReceiveSQL_LocksOrderForUpdate(t *testing.T) {
	if !strings.Contains(lockPurchaseOrderSQL, "FOR UPDATE") || !strings.Contains(lockPurchaseOrderLinesSQL, "FOR UPDATE") {
		t.Fatal("purchase order receive must lock the order and its lines")
	}
	if !strings.Contains(applyPurchaseOrderLineSQL, "received_quantity") {
		t.Fatal("applying a receipt must add to received_quantity")
	}
	if strings.Contains(applyPurchaseOrderLineSQL, "0.000001") || !strings.Contains(applyPurchaseOrderLineSQL, "v.qty <= poi.quantity * (1 + $6::numeric / 100)") {
		t.Fatal("receipts must compare exact numeric quantities, allowing only the company's over-receipt percent")
	}
	var _ plugincaps.PurchasingReceivePort = NewPurchasingReceivePort()
}

func TestPurchasingReceiveRejectsInvalidQuantitiesBeforeSQL(t *testing.T) {
	port := NewPurchasingReceivePort()
	for _, qty := range []float64{0, -1, math.NaN(), math.Inf(1), 0.00001, 1e10} {
		_, err := port.ApplyPurchaseOrderReceipt(context.Background(), "tenant", "company", "po", map[string]float64{"line": qty}, 0)
		if !apperr.IsBadRequest(err) {
			t.Errorf("received quantity %v returned %v, want validation error", qty, err)
		}
	}
}

type recordingReceiptTx struct {
	pgx.Tx
	quantity float64
}

func (tx *recordingReceiptTx) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	qtys := args[1].([]float64)
	tx.quantity = qtys[0]
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (*recordingReceiptTx) QueryRow(context.Context, string, ...any) pgx.Row {
	return receiptStatusRow{}
}

type receiptStatusRow struct{}

func (receiptStatusRow) Scan(dest ...any) error {
	*dest[0].(*string) = "received"
	return nil
}

func TestPurchasingReceiveNormalizesQuantityBeforeSQL(t *testing.T) {
	tx := &recordingReceiptTx{}
	ctx := db.ContextWithTx(context.Background(), tx)
	status, err := NewPurchasingReceivePort().ApplyPurchaseOrderReceipt(ctx, "tenant", "company", "po", map[string]float64{"line": 0.1 + 0.2}, 0)
	if err != nil || status != "received" || tx.quantity != 0.3 {
		t.Fatalf("applied quantity=%v status=%q err=%v", tx.quantity, status, err)
	}
}

func TestPurchasingReceiveRequiresTransaction(t *testing.T) {
	port := NewPurchasingReceivePort()
	if _, _, err := port.LockPurchaseOrder(context.Background(), "tenant", "company", "po"); err == nil {
		t.Fatal("locking an order outside a transaction must fail")
	}
	if _, err := port.ApplyPurchaseOrderReceipt(context.Background(), "tenant", "company", "po", map[string]float64{"line": 1}, 0); err == nil {
		t.Fatal("applying a receipt outside a transaction must fail")
	}
	if _, err := port.ApplyPurchaseOrderReceipt(context.Background(), "tenant", "company", "po", nil, 0); err == nil {
		t.Fatal("an empty receipt must fail")
	}
	if _, err := port.ApplyPurchaseOrderReceipt(context.Background(), "tenant", "company", "po", map[string]float64{"line": 1}, 101); err == nil {
		t.Fatal("an over-receipt allowance above 100% must fail")
	}
}

func TestLockPurchaseOrderUsesApprovedLineTotalsPostgres(t *testing.T) {
	url := os.Getenv("PURCHASING_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("PURCHASING_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, sql := range []string{
		`CREATE TEMP TABLE purchase_orders (
			id text, status text, currency text, supplier_id text, order_number text,
			subtotal numeric, tax_total numeric, discount_total numeric, payment_terms text, warehouse_id text, tenant_id text, company_id text, deleted_at timestamptz
		) ON COMMIT DROP`,
		`CREATE TEMP TABLE vendors (id text, name text, tenant_id text, company_id text) ON COMMIT DROP`,
		`CREATE TEMP TABLE purchase_order_items (id text, product_id text, product_variant_id text, description text, quantity numeric, received_quantity numeric, unit_price numeric, discount_amount numeric, line_total numeric, tax_amount numeric, unit_of_measure text, units_per_pack numeric, pack_quantity numeric, purchase_order_id text, tenant_id text, company_id text, deleted_at timestamptz, created_at timestamptz) ON COMMIT DROP`,
		`INSERT INTO purchase_orders (id, status, currency, order_number, subtotal, tenant_id, company_id) VALUES ('po1', 'approved', 'USD', 'PO-1', 0.01, 't1', 'c1')`,
		`INSERT INTO purchase_orders (id, status, currency, order_number, subtotal, tenant_id, company_id) VALUES ('po2', 'approved', 'JPY', 'PO-2', 0, 't1', 'c1')`,
		`INSERT INTO purchase_order_items (id, product_id, quantity, received_quantity, unit_price, discount_amount, line_total, purchase_order_id, tenant_id, company_id, created_at) VALUES ('l1', 'p1', 1, 0, 0.005, 0, 0.01, 'po1', 't1', 'c1', NOW()), ('l2', 'p2', 1, 0, 0.005, 0, 0.01, 'po1', 't1', 'c1', NOW())`,
		`INSERT INTO purchase_order_items (id, product_id, quantity, received_quantity, unit_price, discount_amount, line_total, purchase_order_id, tenant_id, company_id, created_at) VALUES ('l3', 'p3', 1, 0, 10, 10.4, 0, 'po2', 't1', 'c1', NOW())`,
		`INSERT INTO purchase_orders (id, status, currency, order_number, subtotal, tax_total, discount_total, tenant_id, company_id) VALUES ('po3', 'approved', 'USD', 'PO-3', 270, 9, 31, 't1', 'c1')`,
		`INSERT INTO purchase_order_items (id, product_id, quantity, received_quantity, line_total, tax_amount, purchase_order_id, tenant_id, company_id, created_at) VALUES ('l4', 'p4', 2, 0, 110, 9, 'po3', 't1', 'c1', NOW()), ('l5', 'p5', 1, 0, 200, 0, 'po3', 't1', 'c1', NOW())`,
	} {
		if _, err := tx.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	txCtx := db.ContextWithTx(ctx, tx)
	_, lines, err := NewPurchasingReceivePort().LockPurchaseOrder(txCtx, "t1", "c1", "po1")
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0].UnitCost != 0 || lines[1].UnitCost != 0.01 {
		t.Fatalf("receipt costs from approved net values = %+v, want the approved cent exactly once", lines)
	}
	_, lines, err = NewPurchasingReceivePort().LockPurchaseOrder(txCtx, "t1", "c1", "po2")
	if err != nil || len(lines) != 1 || lines[0].UnitCost != 0 {
		t.Fatalf("zero-value approved line = %+v, err %v", lines, err)
	}
	_, lines, err = NewPurchasingReceivePort().LockPurchaseOrder(txCtx, "t1", "c1", "po3")
	if err != nil || len(lines) != 2 || lines[0].UnitCost != 45 || lines[0].BillUnitPrice != 49.5 || lines[1].UnitCost != 180 || lines[1].BillUnitPrice != 180 {
		t.Fatalf("tax-inclusive lines did not preserve before-tax and supplier amounts: %+v, %v", lines, err)
	}
}
