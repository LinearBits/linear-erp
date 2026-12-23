//go:build integration

package http_test

import (
	"encoding/json"
	"math"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// landedCostFlow is a received delivery of 100 units at 10.
type landedCostFlow struct {
	*inventoryFlow
	product, receipt string
}

func newLandedCostFlow(t *testing.T) *landedCostFlow {
	t.Helper()
	f, done := newInventoryFlow(t)
	t.Cleanup(done)
	l := &landedCostFlow{inventoryFlow: f}
	l.receive()
	return l
}

func (f *landedCostFlow) receive() {
	f.t.Helper()
	f.product, f.receipt = uuid.NewString(), uuid.NewString()
	f.exec(`INSERT INTO products (id, tenant_id, company_id, name, track_inventory, cost_price)
		VALUES ($1, $2::uuid, $3, 'Imported ' || left($1, 8), true, 0)`, f.product, f.tenantID, f.companyID)
	f.mustCall("adjustStock", map[string]any{"id": uuid.NewString(), "product_id": f.product, "warehouse_id": testutil.InventoryWarehouseID,
		"adjustment_type": "opening", "quantity": 100, "unit_cost": 10})
	items, _ := json.Marshal([]map[string]any{{"product_id": f.product, "quantity": 100, "unit_cost": 10}})
	f.exec(`INSERT INTO goods_receipts (id, tenant_id, company_id, receipt_number, status, received_at, items)
		VALUES ($1, $2::uuid, $3, 'GR-' || left($1, 8), 'received', now(), $4::jsonb)`, f.receipt, f.tenantID, f.companyID, string(items))
}

func (f *landedCostFlow) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.db.Exec(f.ctx, query, args...); err != nil {
		f.t.Fatalf("%s: %v", query, err)
	}
}

func (f *landedCostFlow) payload(id string, amount float64) map[string]any {
	return map[string]any{"id": id, "goods_receipt_id": f.receipt, "bill_reference": "BL-" + id[:4],
		"costs": []map[string]any{{"cost_type": "freight", "amount": amount}}}
}

func (f *landedCostFlow) allocate(amount float64) string {
	f.t.Helper()
	id := uuid.NewString()
	f.mustCall("allocateLandedCosts", f.payload(id, amount))
	return id
}

func (f *landedCostFlow) wantCost(step string, want float64) {
	f.t.Helper()
	var cost float64
	if err := f.db.QueryRow(f.ctx, `SELECT cost_price::float8 FROM products WHERE id = $1`, f.product).Scan(&cost); err != nil || cost != want {
		f.t.Fatalf("%s: average cost = %v (%v), want %v", step, cost, err, want)
	}
}

func (f *landedCostFlow) wantJournal(key string, inventory, costOfSales, clearing float64) {
	f.t.Helper()
	var clearingAccount string
	if err := f.db.QueryRow(f.ctx, `SELECT a.account_code FROM posting_accounts p JOIN chart_of_accounts a ON a.id = p.account_id
		WHERE p.company_id = $1 AND p.symbol = 'landed_cost_clearing'`, f.companyID).Scan(&clearingAccount); err != nil {
		f.t.Fatal(err)
	}
	net := saleJournalNet(f.ctx, f.t, f.db, f.tenantID, f.companyID, key)
	if net["1200"] != inventory || net["5000"] != costOfSales || net[clearingAccount] != clearing {
		f.t.Fatalf("journal %s = %v, want inventory %v, cost of sales %v, clearing (%s) %v", key, net, inventory, costOfSales, clearingAccount, clearing)
	}
}

func (f *landedCostFlow) count(query string, args ...any) (n int) {
	f.t.Helper()
	if err := f.db.QueryRow(f.ctx, query, args...).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

const landedCostRows = `SELECT COUNT(*) FROM landed_costs WHERE goods_receipt_id = $1`

func TestLandedCostsArriveOneBillAtATimeHTTPFlow(t *testing.T) {
	f := newLandedCostFlow(t)
	freight := uuid.NewString()
	first := f.mustCall("allocateLandedCosts", f.payload(freight, 100))
	f.wantCost("freight", 11)
	f.wantJournal("landed-cost:"+freight, 100, 0, -100)
	customs := f.allocate(50)
	f.wantCost("customs", 11.5)
	f.wantJournal("landed-cost:"+customs, 50, 0, -50)

	again := f.mustCall("allocateLandedCosts", f.payload(freight, 100))
	if again["id"] != first["id"] || again["total_cost"] != first["total_cost"] || len(again["allocations"].([]any)) != 1 {
		t.Fatalf("retry = %v, first %v", again, first)
	}
	f.wantCost("retry", 11.5)
	if resp := f.call("allocateLandedCosts", f.payload(freight, 70)); resp.Code != http.StatusConflict {
		t.Fatalf("another amount under the same id = %d %s", resp.Code, resp.Body.String())
	}
	for field, value := range map[string]any{"allocation_method": "by_quantity", "bill_reference": "BL-9",
		"costs": []map[string]any{{"cost_type": "duty", "amount": 100}}} {
		if resp := f.call("allocateLandedCosts", with(f.payload(freight, 100), field, value)); resp.Code != http.StatusConflict {
			t.Fatalf("another %s under the same id = %d %s", field, resp.Code, resp.Body.String())
		}
	}
	unnamed := f.payload(uuid.NewString(), 5)
	delete(unnamed, "id")
	if resp := f.call("allocateLandedCosts", unnamed); resp.Code != http.StatusConflict {
		t.Fatalf("a second cost without an id = %d %s", resp.Code, resp.Body.String())
	}
	f.wantCost("refused", 11.5)
	if n := f.count(landedCostRows+` AND status = 'allocated' AND bill_reference LIKE 'BL-%'`, f.receipt); n != 2 {
		t.Fatalf("landed costs of the receipt = %d, want 2", n)
	}
}

func TestLandedCostReversalHTTPFlow(t *testing.T) {
	f := newLandedCostFlow(t)
	reverse := func(id string) map[string]any {
		t.Helper()
		return f.mustCall("reverseLandedCost", map[string]any{"id": id, "reason": "Typed the wrong amount"})
	}

	// With everything still on hand the cost comes back exactly.
	mistake := f.allocate(33.33)
	f.wantCost("mistake", 10.3333)
	if out := reverse(mistake); out["from_stock"] != 33.33 || out["from_cost_of_sales"] != 0.0 {
		t.Fatalf("reversal = %v", out)
	}
	f.wantCost("mistake reversed", 10)
	f.wantJournal("landed-cost-reversal:"+mistake, -33.33, 0, 33.33)

	// 60 of the 100 are sold, then 100 more come in: only what the 40 still
	// carry can leave stock.
	freight := f.allocate(100)
	f.mustMove("sale", uuid.NewString(), f.product, "", -60)
	f.mustCall("adjustStock", map[string]any{"id": uuid.NewString(), "product_id": f.product, "warehouse_id": testutil.InventoryWarehouseID,
		"adjustment_type": "found", "quantity": 100})
	if out := reverse(freight); out["from_stock"] != 40.0 || out["from_cost_of_sales"] != 60.0 || out["status"] != "reversed" {
		t.Fatalf("reversal after a sale = %v", out)
	}
	f.wantCost("40 of 140 units carried it", 10.7143)
	f.wantJournal("landed-cost-reversal:"+freight, -40, -60, 100)

	var status, reason, by string
	if err := f.db.QueryRow(f.ctx, `SELECT status, reversal_reason, reversed_by_id FROM landed_costs WHERE id = $1 AND reversed_at IS NOT NULL`, freight).
		Scan(&status, &reason, &by); err != nil || status != "reversed" || reason != "Typed the wrong amount" || by != "it-inv-user" {
		t.Fatalf("reversed row = %s, %q by %q (%v)", status, reason, by, err)
	}
	if resp := f.call("reverseLandedCost", map[string]any{"id": freight, "reason": "Again"}); resp.Code != http.StatusConflict {
		t.Fatalf("second reversal = %d %s", resp.Code, resp.Body.String())
	}
	if resp := f.call("reverseLandedCost", map[string]any{"id": f.allocate(1), "reason": " "}); resp.Code != http.StatusUnprocessableEntity {
		t.Fatalf("a reversal without a reason = %d %s", resp.Code, resp.Body.String())
	}
	// The right amount can be entered afterwards.
	f.allocate(80)
}

// A landed cost from before shares were recorded has them worked out.
func TestLandedCostReversalOfAnOlderRecord(t *testing.T) {
	f := newLandedCostFlow(t)
	f.mustMove("sale", uuid.NewString(), f.product, "", -50)
	id := f.allocate(100)
	f.wantCost("50 of 100 on hand", 11)
	f.exec(`UPDATE landed_costs SET raw_payload = raw_payload - 'shares' WHERE id = $1`, id)
	f.mustMove("sale", uuid.NewString(), f.product, "", -25)
	out := f.mustCall("reverseLandedCost", map[string]any{"id": id, "reason": "Wrong receipt"})
	if out["from_stock"] != 25.0 || out["from_cost_of_sales"] != 75.0 {
		t.Fatalf("reversal = %v", out)
	}
	f.wantCost("reversed", 10)
}

func TestLandedCostTwoAtOnce(t *testing.T) {
	f := newLandedCostFlow(t)
	id := uuid.NewString()
	run := func(name string, payload map[string]any) (ok int) {
		var wg sync.WaitGroup
		var mu sync.Mutex
		for range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if resp := f.call(name, payload); resp.Code == http.StatusOK {
					mu.Lock()
					ok++
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		return ok
	}
	if ok := run("allocateLandedCosts", f.payload(id, 100)); ok == 0 || f.count(landedCostRows, f.receipt) != 1 {
		t.Fatalf("%d answered, %d recorded", ok, f.count(landedCostRows, f.receipt))
	}
	f.wantCost("allocated once", 11)
	if ok := run("reverseLandedCost", map[string]any{"id": id, "reason": "Twice"}); ok != 1 {
		t.Fatalf("%d reversals succeeded, want 1", ok)
	}
	f.wantCost("reversed once", 10)
}

func TestLandedCostRespectsThePeriodAndTheCompany(t *testing.T) {
	f := newLandedCostFlow(t)
	id := f.allocate(100)
	foreign := tenant.WithScope(f.ctx, tenant.Scope{TenantID: uuid.NewString(), CompanyID: f.companyID, UserID: "other", Role: "tenant_admin"})
	if _, err := f.svc.ReverseLandedCost(foreign, inventorytypes.ReverseLandedCostRequest{ID: id, Reason: "Not mine"}); err == nil || apperr.HTTPStatus(err) < 400 {
		t.Fatalf("another tenant's reversal = %v", err)
	}
	sister := "sister-" + f.companyID[:8] + uuid.NewString()[:8]
	f.exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, $1, 'USD')`, sister, f.tenantID)
	defer f.exec(`DELETE FROM companies WHERE id = $1`, sister)
	inSister := tenant.WithScope(f.ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: sister, UserID: "it-inv-user", Role: "tenant_admin"})
	if _, err := f.svc.ReverseLandedCost(inSister, inventorytypes.ReverseLandedCostRequest{ID: id, Reason: "Not mine"}); !apperr.IsNotFound(err) {
		t.Fatalf("another company's reversal = %v, want not found", err)
	}

	period := uuid.NewString()
	f.exec(`INSERT INTO fiscal_periods (id, tenant_id, company_id, name, start_date, end_date, status)
		VALUES ($1, $2::uuid, $3, 'Locked', CURRENT_DATE - 1, CURRENT_DATE + 1, 'locked')`, period, f.tenantID, f.companyID)
	defer f.exec(`DELETE FROM fiscal_periods WHERE id = $1`, period)
	for name, payload := range map[string]map[string]any{
		"allocateLandedCosts": f.payload(uuid.NewString(), 20),
		"reverseLandedCost":   {"id": id, "reason": "Too late"},
	} {
		if resp := f.call(name, payload); resp.Code < 400 || !strings.Contains(strings.ToLower(resp.Body.String()), "period") {
			t.Fatalf("%s in a locked period = %d %s", name, resp.Code, resp.Body.String())
		}
	}
	f.wantCost("nothing changed in the locked period", 11)
	if n := f.count(landedCostRows+` AND status = 'allocated'`, f.receipt); n != 1 {
		t.Fatalf("landed costs = %d, want the first only", n)
	}
}

// Stock and the inventory account move together through allocations, sales and
// reversals, but for the rounding of the average cost.
func TestLandedCostReversalKeepsStockAndLedgerTogether(t *testing.T) {
	f := newLandedCostFlow(t)
	gap := func() float64 {
		t.Helper()
		var stock, ledger float64
		if err := f.db.QueryRow(f.ctx, `SELECT COALESCE(SUM(l.quantity_on_hand * p.cost_price), 0)::float8 FROM stock_levels l JOIN products p ON p.id = l.product_id
			WHERE p.id = $1`, f.product).Scan(&stock); err != nil {
			t.Fatal(err)
		}
		if err := f.db.QueryRow(f.ctx, `SELECT COALESCE(SUM(l.debit - l.credit), 0)::float8 FROM transaction_ledgers l JOIN journals j ON j.id = l.journal_id
			JOIN chart_of_accounts a ON a.id = l.account_id WHERE j.company_id = $1 AND j.status = 'posted' AND a.account_code = '1200'`, f.companyID).Scan(&ledger); err != nil {
			t.Fatal(err)
		}
		return stock - ledger
	}
	before := gap()
	first, second := f.allocate(70.01), f.allocate(12.5)
	f.mustCall("adjustStock", map[string]any{"id": uuid.NewString(), "product_id": f.product, "warehouse_id": testutil.InventoryWarehouseID, "adjustment_type": "damaged", "quantity": 37})
	for _, id := range []string{first, second} {
		f.mustCall("reverseLandedCost", map[string]any{"id": id, "reason": "Check"})
	}
	if drift := math.Abs(gap() - before); drift > 0.02 {
		t.Fatalf("stock and ledger drifted by %v", drift)
	}
}
