//go:build integration

package http_test

import (
	"context"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	taxrepo "github.com/LinearBits/linear-erp/internal/modules/tax/repository"
	taxservice "github.com/LinearBits/linear-erp/internal/modules/tax/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// queuedSale is one unit of product, rung up offline at queuedAt for total.
func (f tillFixture) queuedSale(product string, tax, total float64, queuedAt *time.Time) salestypes.ProcessSaleRequest {
	req := f.cashSale(100, product)
	req.Tax, req.Total = decimal.NewFromFloat(tax), decimal.NewFromFloat(total)
	req.AmountReceived, req.QueuedAt = req.Total, queuedAt
	return req
}

func (f tillFixture) auditCount(t *testing.T, action, saleID string) float64 {
	t.Helper()
	return posMoneyScalar(f.ctx, t, f.db, `SELECT count(*)::float8 FROM audit_logs WHERE tenant_id = $1 AND action ILIKE '%' || $2 || '%' AND entity_id = $3`,
		f.tenantID, action, saleID)
}

func (f tillFixture) openedLongAgo(t *testing.T) {
	t.Helper()
	if _, err := f.db.Exec(f.ctx, `UPDATE cashier_sessions SET opened_at = now() - interval '30 days' WHERE id = $1`, f.session); err != nil {
		t.Fatal(err)
	}
}

// A till without a connection keeps taxing at the rate it last read. Its
// customers have paid, so their sales are booked at that rate when the shop
// charged it.
func TestQueuedSaleKeepsTheTaxRateItWasRungUpAt(t *testing.T) {
	till := newTillFixture(t)
	var began time.Time
	if err := till.db.QueryRow(till.ctx, `SELECT clock_timestamp()`).Scan(&began); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = till.db.Exec(context.WithoutCancel(till.ctx), `DELETE FROM tax_rate_history WHERE company_id = $1 AND (in_force_from >= $2 OR in_force_from <= $2 - interval '1 day')`, till.companyID, began)
	})
	till.openedLongAgo(t)
	till.salesTax(t, 5)
	seedSaleJournalChart(till.ctx, t, till.db, till.tenantID, till.companyID, []saleJournalAccount{{"2200", "Sales Tax Payable", "liability", "sales_tax_payable"}})
	product := till.product(t, "Taxed", 100)
	rules := taxservice.NewService(httpTestDepsWith(crud.NewCRUDPort(repository.NewPostgresEntityRepository(till.db)), pluginkit.ServiceDeps{
		Config: testutil.Config(), DB: till.db, TxMgr: till.services.txMgr,
	}), taxrepo.NewPostgresRepository(till.db)).Rules()
	var rule, zone string
	if err := till.db.QueryRow(till.ctx, `SELECT id, tax_zone_id FROM tax_rules WHERE company_id = $1 AND is_active AND NOT archived AND deleted_at IS NULL`, till.companyID).Scan(&rule, &zone); err != nil {
		t.Fatal(err)
	}
	charge := func(rate float64) {
		t.Helper()
		if _, err := rules.Update(till.scoped, rule, map[string]any{"rate": rate}); err != nil {
			t.Fatal(err)
		}
	}
	book := func(req salestypes.ProcessSaleRequest) string {
		t.Helper()
		res, err := till.services.sales.ProcessSaleTransaction(till.scoped, req)
		if err != nil {
			t.Fatalf("sale: %v", err)
		}
		return res.SaleID
	}
	refused := func(name string, req salestypes.ProcessSaleRequest) {
		t.Helper()
		if _, err := till.services.sales.ProcessSaleTransaction(till.scoped, req); !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "Total does not match") {
			t.Fatalf("%s = %v, want a refused total", name, err)
		}
	}
	wantTax := func(name, saleID string, tax, rate float64) {
		t.Helper()
		var gotTax, entry, entryRate float64
		if err := till.db.QueryRow(till.ctx, `SELECT s.tax::float8, e.amount::float8, e.rate::float8 FROM sales s
			JOIN tax_entries e ON e.entity_id = s.id AND e.entity_type = 'sale' WHERE s.id = $1 AND e.tax_rule_id = $2`, saleID, rule).Scan(&gotTax, &entry, &entryRate); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if gotTax != tax || entry != tax || entryRate != rate {
			t.Fatalf("%s: sale tax %v, tax entry %v at %v%%; want %v at %v%%", name, gotTax, entry, entryRate, tax, rate)
		}
	}
	before := time.Now()
	charge(6)

	kept := book(till.queuedSale(product, 5, 105, &before))
	wantTax("rung up before the change", kept, 5, 5)
	if posted, want := saleJournalNet(till.ctx, t, till.db, till.tenantID, till.companyID, "sale:"+kept), (map[string]float64{"1000": 105, "2200": -5, "4000": -100}); !maps.Equal(posted, want) {
		t.Fatalf("journal = %v, want %v", posted, want)
	}
	if n := till.auditCount(t, "offline_sale_tax_kept", kept); n != 1 {
		t.Fatalf("%v audit rows for the rate kept, want 1", n)
	}
	now := time.Now()
	wantTax("rung up after it, still offline", book(till.queuedSale(product, 5, 105, &now)), 5, 5)
	current := book(till.queuedSale(product, 6, 106, &now))
	wantTax("rung up at the new rate", current, 6, 6)
	if n := till.auditCount(t, "offline_sale_tax_kept", current); n != 0 {
		t.Fatalf("%v audit rows for a sale at today's rate, want none", n)
	}
	refused("an online sale at the old rate", till.queuedSale(product, 5, 105, nil))
	refused("a rate the shop never charged", till.queuedSale(product, 4, 104, &now))

	t.Run("longer ago than a till sells offline", func(t *testing.T) {
		for _, step := range []string{
			`UPDATE tax_rate_history SET in_force_from = now() - interval '20 days' WHERE company_id = $1 AND rules->0->>'rate' LIKE '5%'`,
			`UPDATE tax_rate_history SET in_force_from = now() - interval '8 days' WHERE company_id = $1 AND rules->0->>'rate' LIKE '6%'`,
		} {
			if tag, err := till.db.Exec(till.ctx, step, till.companyID); err != nil || tag.RowsAffected() != 1 {
				t.Fatalf("%v (%v)", tag, err)
			}
		}
		refused("a rate that ended 8 days ago", till.queuedSale(product, 5, 105, &now))
		lately := now.Add(-36 * time.Hour)
		wantTax("a sale of that week", book(till.queuedSale(product, 5, 105, &lately)), 5, 5)
	})

	t.Run("prices that include tax", func(t *testing.T) {
		inclusive := func(on bool) {
			if _, err := till.db.Exec(context.WithoutCancel(till.ctx), `UPDATE companies SET prices_include_tax = $2 WHERE id = $1`, till.companyID, on); err != nil {
				t.Error(err)
			}
		}
		inclusive(true)
		t.Cleanup(func() { inclusive(false) })
		charge(10)
		wantTax("the tax on its receipt", book(till.queuedSale(product, 5.66, 100, &now)), 5.66, 6)
		online := till.queuedSale(product, 5.66, 100, nil)
		wantTax("online", book(online), 9.09, 10)
	})

	t.Run("a second tax, archived since", func(t *testing.T) {
		levy, err := rules.Create(till.scoped, map[string]any{"name": "Levy-" + uuid.NewString(), "rate": 1.0, "tax_zone_id": zone, "company_id": till.companyID, "tenant_id": till.tenantID})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = till.db.Exec(context.WithoutCancel(till.ctx), `UPDATE tax_rules SET is_active = false, deleted_at = now() WHERE id = $1`, levy["id"])
		})
		whileCharged := time.Now()
		if _, err := rules.Archive(till.scoped, levy["id"].(string)); err != nil {
			t.Fatal(err)
		}
		saleID := book(till.queuedSale(product, 11, 111, &whileCharged))
		if n := posMoneyScalar(till.ctx, t, till.db, `SELECT tax::float8 FROM sales WHERE id = $1`, saleID); n != 11 {
			t.Fatalf("sale tax = %v, want 11", n)
		}
	})

	t.Run("other tenants", func(t *testing.T) {
		restricted := taxrepo.NewPostgresRepository(db.NewRLSPool(testutil.OpenIntegrationRLSPool(t, till.ctx)))
		for scope, want := range map[string]bool{till.tenantID: true, uuid.NewString(): false} {
			ctx := tenant.WithScope(till.ctx, tenant.Scope{TenantID: scope, CompanyID: till.companyID})
			past, err := restricted.GetPastRules(ctx, till.tenantID, till.companyID, now.Add(-time.Hour), time.Now())
			if err != nil || (len(past) > 0) != want {
				t.Fatalf("past rates read as tenant %s = %d (%v), want some: %v", scope, len(past), err, want)
			}
		}
	})
	assertCompanyJournalsBalance(till.ctx, t, till.db, till.tenantID, till.companyID)
}

// Switching a way to pay off does not undo the sales a till already took.
func TestQueuedSaleKeepsAPaymentSwitchedOffSince(t *testing.T) {
	till := newTillFixture(t)
	till.openedLongAgo(t)
	product := till.product(t, "Plain", 100)
	till.posSetting(t, till.companyID, "accept_cash", "false")
	till.posSetting(t, till.companyID, "accept_card", "false")
	queuedAt := time.Now().Add(-time.Minute)
	for _, method := range []string{"cash", "card"} {
		online := till.cashSale(100, product)
		online.PaymentMethod = method
		if _, err := till.services.sales.ProcessSaleTransaction(till.scoped, online); err == nil || !strings.Contains(err.Error(), "does not take "+method) {
			t.Fatalf("online %s sale = %v, want it refused", method, err)
		}
		queued := till.cashSale(100, product)
		queued.PaymentMethod, queued.QueuedAt = method, &queuedAt
		res, err := till.services.sales.ProcessSaleTransaction(till.scoped, queued)
		if err != nil {
			t.Fatalf("queued %s sale: %v", method, err)
		}
		if n := till.auditCount(t, "offline_sale_tender_kept", res.SaleID); n != 1 {
			t.Fatalf("%v audit rows for the %s sale, want 1", n, method)
		}
	}
	queued := till.cashSale(100, product)
	queued.PaymentMethod, queued.QueuedAt, queued.CustomerID = "store_credit", &queuedAt, testutil.SaleFixtureCustomerID
	till.posSetting(t, till.companyID, "accept_store_credit", "false")
	if _, err := till.services.sales.ProcessSaleTransaction(till.scoped, queued); err == nil || !strings.Contains(err.Error(), "does not take store credit") {
		t.Fatalf("queued store credit sale = %v, want it refused: a till cannot take it offline", err)
	}
	assertCompanyJournalsBalance(till.ctx, t, till.db, till.tenantID, till.companyID)
}

// A price list, a promotion or a coupon that ran out before the till found its
// connection again still priced the sale: the customer has paid and left.
func TestQueuedSaleKeepsPricesThatRanOutSince(t *testing.T) {
	till := newTillFixture(t)
	till.openedLongAgo(t)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := till.db.Exec(till.ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	listed, couponed := till.product(t, "Listed", 100), till.product(t, "Couponed", 100)
	exec(`INSERT INTO price_lists (id, tenant_id, company_id, name, effective_to, raw_payload) VALUES ($1, $2, $3, 'October', now() - interval '3 days', $4)`,
		uuid.NewString(), till.tenantID, till.companyID, map[string]any{"items": []any{map[string]any{"product_id": listed, "price": 80}}})
	code := strings.ToUpper("gone" + uuid.NewString()[:6])
	exec(`INSERT INTO coupons (id, tenant_id, company_id, code, discount_type, discount_value, valid_to) VALUES ($1, $2, $3, $4, 'percentage', 10, now() - interval '3 days')`,
		uuid.NewString(), till.tenantID, till.companyID, code)
	then, since := time.Now().AddDate(0, 0, -5), time.Now().Add(-time.Minute)

	atList := till.cashSale(80, listed)
	atList.QueuedAt = &since
	if _, err := till.services.sales.ProcessSaleTransaction(till.scoped, atList); err == nil {
		t.Fatal("a sale rung up at the price of a list that had ended was booked")
	}
	atList.QueuedAt = &then
	if _, err := till.services.sales.ProcessSaleTransaction(till.scoped, atList); err != nil {
		t.Fatalf("a sale rung up while the price list ran was refused: %v", err)
	}

	// The discount of a coupon that had ended counts as the cashier's own, who
	// may give it here; one that still ran is used up.
	for used, at := range map[float64]*time.Time{0: &since, 1: &then} {
		req, off := till.cashSale(100, couponed), decimal.NewFromInt(10)
		req.CouponCode, req.CouponDiscount, req.Discount = code, &off, off
		req.Total, req.AmountReceived, req.QueuedAt = decimal.NewFromInt(90), decimal.NewFromInt(90), at
		res, err := till.services.sales.ProcessSaleTransaction(till.scoped, req)
		if err != nil {
			t.Fatalf("sale with a coupon at %s: %v", at, err)
		}
		if n := posMoneyScalar(till.ctx, t, till.db, `SELECT count(*)::float8 FROM coupon_redemptions WHERE sale_id = $1`, res.SaleID); n != used {
			t.Fatalf("sale at %s used the coupon %v times, want %v", at, n, used)
		}
	}
	assertCompanyJournalsBalance(till.ctx, t, till.db, till.tenantID, till.companyID)
}
