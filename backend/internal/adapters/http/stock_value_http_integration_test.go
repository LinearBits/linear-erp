//go:build integration

package http_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The stock value of a day moves with the inventory account: what is received
// into stock adds the same amount to both.
func TestStockValueAsOfFollowsTheLedgerHTTPFlow(t *testing.T) {
	f, done := newInventoryFlow(t)
	defer done()
	var zone string
	if err := f.db.QueryRow(f.ctx, `SELECT COALESCE(timezone, '') FROM companies WHERE id = $1`, f.companyID).Scan(&zone); err != nil {
		t.Fatal(err)
	}
	day := companyday.Date(time.Now(), companyday.LocationNamed(zone))
	today := day.Format(time.DateOnly)
	inventory := func(asOf string) (stock, ledger, total float64) {
		t.Helper()
		report := f.mustCall("getStockValueAsOf", map[string]any{"as_of": asOf})
		accounts, _ := report["accounts"].([]any)
		for _, raw := range accounts {
			if account := raw.(map[string]any); account["account_name"] == "Inventory" {
				stock, _ = account["stock_value"].(float64)
				ledger, _ = account["ledger_balance"].(float64)
			}
		}
		total, _ = report["closing_value"].(float64)
		return stock, ledger, total
	}
	stockBefore, ledgerBefore, totalBefore := inventory(today)
	yesterday := day.AddDate(0, 0, -1).Format(time.DateOnly)
	_, ledgerYesterday, _ := inventory(yesterday)

	product := uuid.NewString()
	if _, err := f.db.Exec(f.ctx, `INSERT INTO products (id, tenant_id, company_id, name, track_inventory, cost_price)
		VALUES ($1, $2, $3, 'Valued ' || left($1, 8), true, 0)`, product, f.tenantID, f.companyID); err != nil {
		t.Fatal(err)
	}
	f.mustCall("adjustStock", map[string]any{"id": uuid.NewString(), "product_id": product, "warehouse_id": testutil.InventoryWarehouseID,
		"adjustment_type": "opening", "quantity": 10, "unit_cost": 7.5})

	stock, ledger, total := inventory(today)
	if stock-stockBefore != 75 || ledger-ledgerBefore != 75 || total-totalBefore != 75 {
		t.Fatalf("after receiving 75: stock %v, ledger %v, total %v; before %v, %v, %v", stock, ledger, total, stockBefore, ledgerBefore, totalBefore)
	}
	if _, after, _ := inventory(yesterday); after != ledgerYesterday {
		t.Fatalf("yesterday's ledger balance = %v, want %v", after, ledgerYesterday)
	}
	report := f.mustCall("getStockValueAsOf", map[string]any{"as_of": yesterday})
	rows, _ := report["rows"].([]any)
	for _, row := range rows {
		if row.(map[string]any)["product_id"] == product {
			t.Fatalf("stock received today is in yesterday's report: %v", row)
		}
	}
	if resp := f.call("getStockValueAsOf", map[string]any{"as_of": "soon"}); resp.Code != http.StatusUnprocessableEntity {
		t.Fatalf("a date that is not one = %d %s", resp.Code, resp.Body.String())
	}
}
