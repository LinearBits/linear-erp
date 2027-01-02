package service

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// salesOrderApprovalFixture is company c1 (EGP) with a product whose minimum
// price is 90 and a customer with a 1000 credit limit who owes 800.
func salesOrderApprovalFixture(t *testing.T) (*DefaultService, *testutil.MockEntityRepository, context.Context) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "EGP"})
	repo.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "full_name": "Ada", "credit_limit": 1000.0, "account_balance": 800.0})
	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "name": "Bolt", "min_price": 90.0})
	port := crud.NewCRUDPort(repo)
	svc := newService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: port, Registry: salesTestRegistry(port), EventBus: events.NewBus(), TxMgr: &stubTxManager{},
	}), newMockSaleStore(repo))
	return svc, repo, testutil.ScopedContext(t, "t1", "c1", "u-sup", "supervisor")
}

func approvalOrder(price float64) map[string]any {
	return map[string]any{
		"id": "so-1", "tenant_id": "t1", "company_id": "c1", "order_number": "SO-000001", "customer_id": "cust-1",
		"subtotal": price, "total": price,
		"items": []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": price, "subtotal": price}},
	}
}

func TestSalesOrderConfirmGate_CleanOrderIsConfirmed(t *testing.T) {
	svc, _, ctx := salesOrderApprovalFixture(t)
	patch := map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, approvalOrder(100), patch); err != nil {
		t.Fatal(err)
	}
	if patch["status"] != salesOrderConfirmed {
		t.Fatalf("status = %v, want confirmed", patch["status"])
	}
}

func TestSalesOrderConfirmGate_BelowMinPriceWaitsForApproval(t *testing.T) {
	svc, _, ctx := salesOrderApprovalFixture(t)
	patch := map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, approvalOrder(80), patch); err != nil {
		t.Fatal(err)
	}
	if patch["status"] != salesOrderPendingApproval || !strings.Contains(patch["approval_note"].(string), "Bolt below the minimum price") {
		t.Fatalf("patch = %+v, want pending_approval naming Bolt", patch)
	}
	requests, _, err := svc.Repo().List(ctx, approvalchain.RequestEntity, map[string]any{}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || requests[0]["entity_type"] != approvalchain.RecordSalesOrder || requests[0]["entity_id"] != "so-1" {
		t.Fatalf("approval requests = %+v", requests)
	}
}

func TestSalesOrderConfirmGate_PastCreditLimitWaitsForApproval(t *testing.T) {
	svc, _, ctx := salesOrderApprovalFixture(t)
	patch := map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, approvalOrder(250), patch); err != nil {
		t.Fatal(err)
	}
	if patch["status"] != salesOrderPendingApproval || !strings.Contains(patch["approval_note"].(string), "credit limit") {
		t.Fatalf("patch = %+v, want pending_approval for the credit limit", patch)
	}
}

// The credit limit is in the company's currency, and so are the orders that are
// compared with it: the customer has 200 EGP left, and a dollar is 50.
func TestSalesOrderConfirmGate_ComparesOtherCurrenciesWithTheLimit(t *testing.T) {
	for _, tc := range []struct {
		what      string
		currency  string
		total     float64
		rate      float64
		confirmed bool
		held      bool
	}{
		{what: "10 dollars are past it", currency: "USD", total: 10, rate: 50, held: true},
		{what: "4 dollars reach it", currency: "USD", total: 4, rate: 50},
		{what: "4 dollars with another order of 3 are past it", currency: "USD", total: 4, rate: 50, confirmed: true, held: true},
		{what: "100 pounds with an order of 3 dollars are past it", currency: "EGP", total: 100, rate: 50, confirmed: true, held: true},
	} {
		t.Run(tc.what, func(t *testing.T) {
			svc, repo, ctx := salesOrderApprovalFixture(t)
			svc.financeLookup = fixedRate{rate: tc.rate}
			if tc.confirmed {
				repo.Seed(entitySalesOrder, map[string]any{
					"id": "so-0", "tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1",
					"status": salesOrderConfirmed, "currency": "USD", "total": 3.0,
				})
			}
			order := approvalOrder(tc.total)
			order["currency"], order["items"] = tc.currency, nil
			reason, err := svc.salesOrderCreditReason(ctx, order, 2)
			if err != nil || (reason != "") != tc.held {
				t.Fatalf("held because of %q (%v), want held: %v", reason, err, tc.held)
			}
		})
	}
	t.Run("missing exchange rate fails closed", func(t *testing.T) {
		svc, _, ctx := salesOrderApprovalFixture(t)
		svc.financeLookup = fixedRate{rate: 0}
		order := approvalOrder(10)
		order["currency"], order["items"] = "USD", nil
		if _, err := svc.salesOrderCreditReason(ctx, order, 2); err == nil {
			t.Fatal("expected error when foreign-currency order has no exchange rate")
		}
		patch := map[string]any{"status": salesOrderConfirmed}
		if err := svc.salesOrderConfirmGate(ctx, order, patch); err == nil {
			t.Fatal("expected confirm gate to fail closed without exchange rate")
		}
	})
	t.Run("missing exchange rate on open sales order fails closed", func(t *testing.T) {
		svc, repo, ctx := salesOrderApprovalFixture(t)
		svc.financeLookup = fixedRate{rate: 0}
		repo.Seed(entitySalesOrder, map[string]any{
			"id": "so-open", "tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1",
			"status": salesOrderConfirmed, "currency": "USD", "total": 3.0,
		})
		order := approvalOrder(10)
		order["currency"], order["items"] = "EGP", nil
		if _, err := svc.salesOrderCreditReason(ctx, order, 2); err == nil {
			t.Fatal("expected error when open foreign-currency sales order has no exchange rate")
		}
	})
	t.Run("confirm gate converts order total to base currency for approval chain", func(t *testing.T) {
		svc, repo, ctx := salesOrderApprovalFixture(t)
		svc.financeLookup = fixedRate{rate: 50}
		repo.Seed(approvalchain.Entity, map[string]any{
			"id": "ch-1", "tenant_id": "t1", "company_id": "c1", "name": "Large",
			"record_type": approvalchain.RecordSalesOrder, "min_amount": 150.0, "is_active": true,
			"stages": []any{map[string]any{"role": "admin"}},
		})
		repo.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "full_name": "Ada", "credit_limit": 0.0, "account_balance": 0.0})
		order := approvalOrder(4) // 4 USD * 50 = 200 EGP >= 150 EGP chain min_amount
		order["currency"], order["items"] = "USD", nil
		patch := map[string]any{"status": salesOrderConfirmed}
		if err := svc.salesOrderConfirmGate(ctx, order, patch); err != nil {
			t.Fatal(err)
		}
		if patch["status"] != salesOrderPendingApproval {
			t.Fatalf("status = %v, want pending_approval because 4 USD = 200 EGP hits chain", patch["status"])
		}
	})
	t.Run("approval reasons uses document currency decimals", func(t *testing.T) {
		svc, repo, ctx := salesOrderApprovalFixture(t)
		repo.Seed("Product", map[string]any{"id": "p-kwd", "tenant_id": "t1", "company_id": "c1", "name": "Gold", "min_price": 1.005})
		svc.financeLookup = fixedRate{rate: 1}
		// Company base is EGP (2 decimals); order is KWD (3 decimals).
		// With 2 decimals, 1.004 rounds to 1.00; with 3 decimals, 1.004 < 1.005 triggers min price.
		order := map[string]any{
			"id": "so-kwd", "tenant_id": "t1", "company_id": "c1", "order_number": "SO-KWD",
			"customer_id": "cust-1", "currency": "KWD", "subtotal": 1.004, "total": 1.004,
			"items": []any{map[string]any{"product_id": "p-kwd", "quantity": 1.0, "unit_price": 1.004, "subtotal": 1.004}},
		}
		reasons, err := svc.salesOrderApprovalReasons(ctx, order)
		if err != nil {
			t.Fatal(err)
		}
		if len(reasons) == 0 || !strings.Contains(reasons[0], "Gold") {
			t.Fatalf("reasons = %v, want min-price breach computed at KWD 3-decimal precision", reasons)
		}
	})
}

func TestApplySalesOrderApprovalOutcome(t *testing.T) {
	for _, c := range []struct{ decision, status, note string }{
		{approvalchain.StatusApproved, salesOrderConfirmed, ""},
		{approvalchain.StatusRejected, salesOrderPending, "Sent back: too cheap"},
	} {
		svc, repo, ctx := salesOrderApprovalFixture(t)
		order := approvalOrder(80)
		order["status"] = salesOrderPendingApproval
		repo.Seed(entitySalesOrder, order)
		if err := svc.applySalesOrderApprovalOutcome(ctx, "so-1", c.decision, "too cheap"); err != nil {
			t.Fatal(err)
		}
		got, _ := svc.Repo().Get(ctx, entitySalesOrder, "so-1")
		if got["status"] != c.status || (c.note != "" && got["approval_note"] != c.note) {
			t.Fatalf("%s: order = %v / %v, want %s %q", c.decision, got["status"], got["approval_note"], c.status, c.note)
		}
		if err := svc.applySalesOrderApprovalOutcome(ctx, "so-1", c.decision, ""); err == nil {
			t.Fatalf("%s: decided an order that no longer waits", c.decision)
		}
	}
}

// With tax-inclusive prices the subtotal is the price less its tax: that tax
// is not a discount the confirming user must be allowed.
func TestSalesOrderConfirmGate_IncludedTaxIsNotADiscount(t *testing.T) {
	svc, repo, ctx := salesOrderApprovalFixture(t)
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "EGP", "prices_include_tax": true})
	svc.auth = cappedAuthPort{maxDiscount: 5}
	order := approvalOrder(114)
	order["subtotal"], order["tax_amount"] = 100.0, 14.0
	patch := map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, order, patch); err != nil {
		t.Fatal(err)
	}
	if patch["status"] != salesOrderConfirmed {
		t.Fatalf("patch = %+v, want confirmed (no discount given)", patch)
	}
	order["total"] = 102.6 // a 10% discount on the tax-inclusive price
	patch = map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, order, patch); err != nil {
		t.Fatal(err)
	}
	if patch["status"] != salesOrderPendingApproval || !strings.Contains(patch["approval_note"].(string), "10% discount") {
		t.Fatalf("patch = %+v, want pending_approval for the 10%% discount", patch)
	}
}

func TestSalesOrderConfirmGate_BlockRefusesAnOrderPastTheCreditLimit(t *testing.T) {
	svc, repo, ctx := salesOrderApprovalFixture(t)
	repo.Seed("SystemSetting", map[string]any{"id": "s-1", "tenant_id": "t1", "company_id": "c1", "category": "sales", "setting_key": "credit_limit_action", "setting_value": `"block"`})
	patch := map[string]any{"status": salesOrderConfirmed}
	err := svc.salesOrderConfirmGate(ctx, approvalOrder(250), patch)
	if err == nil || !strings.Contains(err.Error(), "credit limit") {
		t.Fatalf("err = %v, want the order refused for the credit limit", err)
	}
	// Within the limit it is still confirmed.
	patch = map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, approvalOrder(100), patch); err != nil || patch["status"] != salesOrderConfirmed {
		t.Fatalf("clean order: err=%v patch=%+v", err, patch)
	}
}

func TestSalesOrderConfirmGate_HoldsCustomersWithOverdueInvoices(t *testing.T) {
	svc, repo, ctx := salesOrderApprovalFixture(t)
	old := time.Now().AddDate(0, 0, -20)
	repo.Seed("Invoice", map[string]any{"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1",
		"invoice_type": "sales", "status": "sent", "balance_due": 50.0, "due_at": old})
	// Off by default: the order is confirmed.
	patch := map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, approvalOrder(100), patch); err != nil || patch["status"] != salesOrderConfirmed {
		t.Fatalf("hold off: err=%v patch=%+v", err, patch)
	}
	repo.Seed("SystemSetting", map[string]any{"id": "s-2", "tenant_id": "t1", "company_id": "c1", "category": "sales", "setting_key": "overdue_hold_days", "setting_value": `14`})
	patch = map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, approvalOrder(100), patch); err != nil {
		t.Fatal(err)
	}
	if patch["status"] != salesOrderPendingApproval || !strings.Contains(patch["approval_note"].(string), "more than 14 days overdue") {
		t.Fatalf("patch = %+v, want pending_approval for the overdue invoice", patch)
	}
	// An invoice less overdue than the hold does not count.
	repo.Seed("SystemSetting", map[string]any{"id": "s-2", "tenant_id": "t1", "company_id": "c1", "category": "sales", "setting_key": "overdue_hold_days", "setting_value": `30`})
	patch = map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, approvalOrder(100), patch); err != nil || patch["status"] != salesOrderConfirmed {
		t.Fatalf("30-day hold: err=%v patch=%+v", err, patch)
	}
}

// companyRouteExecutor answers approval.route as a rule the company published.
type companyRouteExecutor struct{}

func (companyRouteExecutor) Execute(_ context.Context, key string, _ map[string]any, _ string) (*runner.Result, error) {
	if key != route.ApprovalRouteLogicKey {
		return &runner.Result{}, nil
	}
	return &runner.Result{
		Output: map[string]any{"auto_approve": false, "primary_approver_role": "supervisor", "secondary_approver_role": "company_admin"},
		Trace:  map[string]any{"source": "company", "revision": 2},
	}, nil
}
func (companyRouteExecutor) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (companyRouteExecutor) IsPublished(context.Context, string) (bool, error) { return true, nil }

// The rules that decided a confirmation are stored on the order, so its page
// shows them: here the company's approval routing rule, which decided where
// the order past the credit limit went.
func TestSalesOrderConfirmGate_StoresTheRulesThatDecidedIt(t *testing.T) {
	svc, _, ctx := salesOrderApprovalFixture(t)
	runner.Register(companyRouteExecutor{})
	t.Cleanup(func() { runner.Register(nil) })
	order := approvalOrder(250)
	order["raw_payload"] = map[string]any{"imported_from": "csv"}
	patch := map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, order, patch); err != nil {
		t.Fatal(err)
	}
	if patch["status"] != salesOrderPendingApproval {
		t.Fatalf("patch = %+v, want pending_approval", patch)
	}
	raw, _ := patch["raw_payload"].(map[string]any)
	want := []logicinvoke.Decision{{Key: route.ApprovalRouteLogicKey, Source: "company", Revision: 2, Outcome: "applied"}}
	if got := logicinvoke.DecisionsFromPayload(raw); !reflect.DeepEqual(got, want) {
		t.Fatalf("decisions = %+v, want %+v", got, want)
	}
	if raw["imported_from"] != "csv" {
		t.Fatalf("raw_payload = %+v, want the stored keys kept", raw)
	}
}

// A platform default is how the product behaves when nobody set a rule: a
// clean confirmation stores nothing.
func TestSalesOrderConfirmGate_CleanOrderStoresNoDecision(t *testing.T) {
	svc, _, ctx := salesOrderApprovalFixture(t)
	patch := map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, approvalOrder(100), patch); err != nil {
		t.Fatal(err)
	}
	if _, set := patch["raw_payload"]; set {
		t.Fatalf("patch = %+v, want no raw_payload", patch)
	}
}

// The minimum price is checked against what the customer pays for the line:
// with its tax when prices include tax, and less the header discount.
func TestSalesOrderConfirmGate_MinPriceIsTheListedPriceAfterEveryDiscount(t *testing.T) {
	svc, repo, ctx := salesOrderApprovalFixture(t)
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "EGP", "prices_include_tax": true})
	order := approvalOrder(95) // above the 90 floor; its tax-free subtotal is not
	order["subtotal"], order["tax_amount"] = 83.33, 11.67
	order["items"].([]any)[0].(map[string]any)["subtotal"] = 83.33
	patch := map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, order, patch); err != nil {
		t.Fatal(err)
	}
	if patch["status"] != salesOrderConfirmed {
		t.Fatalf("patch = %+v, want confirmed (95 with tax is above the 90 floor)", patch)
	}

	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "EGP"})
	order = approvalOrder(100)
	order["discount_amount"], order["subtotal"], order["total"] = 20.0, 80.0, 80.0
	patch = map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, order, patch); err != nil {
		t.Fatal(err)
	}
	if patch["status"] != salesOrderPendingApproval || !strings.Contains(patch["approval_note"].(string), "Bolt below the minimum price") {
		t.Fatalf("patch = %+v, want pending_approval: the header discount takes Bolt to 80", patch)
	}
}

// One steep line discount needs approval even when the order's overall
// discount is within the limit, as at the till.
func TestSalesOrderConfirmGate_LineDiscountAboveTheLimit(t *testing.T) {
	svc, repo, ctx := salesOrderApprovalFixture(t)
	repo.Seed("Product", map[string]any{"id": "p2", "tenant_id": "t1", "company_id": "c1", "name": "Nut"})
	svc.auth = cappedAuthPort{maxDiscount: 10}
	order := approvalOrder(100)
	order["items"] = []any{
		map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 100.0, "subtotal": 100.0},
		map[string]any{"product_id": "p2", "quantity": 1.0, "unit_price": 900.0, "subtotal": 810.0, "discount": 10.0, "discount_type": "percent"},
	}
	order["subtotal"], order["total"] = 910.0, 910.0
	delete(order, "customer_id") // no credit limit in play
	patch := map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, order, patch); err != nil || patch["status"] != salesOrderConfirmed {
		t.Fatalf("10%% line within a 10%% limit: err=%v patch=%+v", err, patch)
	}
	order["items"].([]any)[1].(map[string]any)["discount"] = 12.0
	order["items"].([]any)[1].(map[string]any)["subtotal"] = 792.0
	order["subtotal"], order["total"] = 892.0, 892.0 // 10.8% of the order, 12% of the line
	patch = map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, order, patch); err != nil {
		t.Fatal(err)
	}
	if patch["status"] != salesOrderPendingApproval || !strings.Contains(patch["approval_note"].(string), "12% discount") {
		t.Fatalf("patch = %+v, want pending_approval for the 12%% line", patch)
	}
}

// An unpaid invoice with no due date (an on-account till sale) is due on its
// date, as the customer statement reads it.
func TestSalesOrderConfirmGate_HoldsOnAnOverdueInvoiceWithoutADueDate(t *testing.T) {
	svc, repo, ctx := salesOrderApprovalFixture(t)
	repo.Seed("Invoice", map[string]any{"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1",
		"invoice_type": "sales", "status": "sent", "balance_due": 50.0, "invoice_date": time.Now().AddDate(0, -6, 0)})
	repo.Seed("SystemSetting", map[string]any{"id": "s-2", "tenant_id": "t1", "company_id": "c1", "category": "sales", "setting_key": "overdue_hold_days", "setting_value": `30`})
	patch := map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, approvalOrder(100), patch); err != nil {
		t.Fatal(err)
	}
	if patch["status"] != salesOrderPendingApproval || !strings.Contains(patch["approval_note"].(string), "more than 30 days overdue") {
		t.Fatalf("patch = %+v, want pending_approval for the six-month-old invoice", patch)
	}
}

// An order billed on a draft invoice is not cancelled under it: the draft
// could never be issued. Once that invoice is cancelled, the order can be.
func TestCancellingAnOrderWithALiveInvoice(t *testing.T) {
	svc, repo, ctx := salesOrderApprovalFixture(t)
	order := approvalOrder(100)
	order["status"] = salesOrderConfirmed
	repo.Seed(entitySalesOrder, order)
	repo.Seed("Invoice", map[string]any{"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "sales_order_id": "so-1",
		"invoice_type": "sales", "status": "draft"})
	if _, err := svc.salesOrders.Update(ctx, "so-1", map[string]any{"status": salesOrderCancelled}); err == nil || !strings.Contains(err.Error(), "cancel that invoice") {
		t.Fatalf("err = %v, want the cancel refused while the draft invoice is open", err)
	}
	repo.Seed("Invoice", map[string]any{"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "sales_order_id": "so-1",
		"invoice_type": "sales", "status": "cancelled"})
	if _, err := svc.salesOrders.Update(ctx, "so-1", map[string]any{"status": salesOrderCancelled}); err != nil {
		t.Fatalf("cancel after the invoice was cancelled: %v", err)
	}
}

// Typing a price below the product's list price is a discount: it counts
// against the confirming user's discount limit like one.
func TestSalesOrderConfirmGate_PriceTypedBelowTheListIsADiscount(t *testing.T) {
	svc, repo, ctx := salesOrderApprovalFixture(t)
	repo.Seed("Product", map[string]any{"id": "p3", "tenant_id": "t1", "company_id": "c1", "name": "Washer", "price": 100.0, "base_price": 100.0})
	svc.auth = cappedAuthPort{maxDiscount: 10}
	order := approvalOrder(95)
	order["items"] = []any{map[string]any{"product_id": "p3", "quantity": 1.0, "unit_price": 95.0, "subtotal": 95.0}}
	delete(order, "customer_id")
	patch := map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, order, patch); err != nil || patch["status"] != salesOrderConfirmed {
		t.Fatalf("5%% under the list within a 10%% limit: err=%v patch=%+v", err, patch)
	}
	order["items"] = []any{map[string]any{"product_id": "p3", "quantity": 1.0, "unit_price": 60.0, "subtotal": 60.0}}
	order["subtotal"], order["total"] = 60.0, 60.0
	patch = map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, order, patch); err != nil {
		t.Fatal(err)
	}
	if patch["status"] != salesOrderPendingApproval || !strings.Contains(patch["approval_note"].(string), "40% discount") {
		t.Fatalf("patch = %+v, want pending_approval for a price 40%% under the list", patch)
	}
}

// A line sent without a price takes the till's price, not zero.
func TestSalesOrderLineWithoutAPriceTakesTheListPrice(t *testing.T) {
	svc, repo, ctx := salesOrderApprovalFixture(t)
	repo.Seed("Product", map[string]any{"id": "p3", "tenant_id": "t1", "company_id": "c1", "name": "Washer", "price": 100.0, "base_price": 100.0})
	doc := map[string]any{
		"tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1",
		"items": []any{
			map[string]any{"product_id": "p3", "quantity": 2.0},
			map[string]any{"product_id": "p3", "quantity": 1.0, "unit_price": 0.0},
		},
	}
	hooks := salesDocumentHooks{listPrice: svc.salesDocumentListPrice}
	if err := hooks.fillListPrices(ctx, doc); err != nil {
		t.Fatal(err)
	}
	created := doc
	items := conv.ExtractItems(created["items"])
	if got := conv.ToFloat64(items[0].(map[string]any)["unit_price"]); got != 100 {
		t.Fatalf("unpriced line unit_price = %v, want the list price 100", got)
	}
	if got := conv.ToFloat64(items[1].(map[string]any)["unit_price"]); got != 0 {
		t.Fatalf("a line sent at 0 = %v, want it kept at 0", got)
	}
}

func TestSalesOrderApprovalBatchesPricesAndKeepsLargestLineDiscount(t *testing.T) {
	svc, repo, ctx := salesOrderApprovalFixture(t)
	counting := &readCountingCRUD{CRUDPort: crud.NewCRUDPort(repo), gets: map[string]int{}, lists: map[string]int{}}
	svc.catalogLookup = plugincaps.NewCRUDCatalogLookup(counting)
	svc.pricing = testPricingEngine(counting)
	svc.auth = cappedAuthPort{maxDiscount: 10}
	items := make([]any, 100)
	for i := range items {
		id, variant := fmt.Sprintf("item-%d", i), fmt.Sprintf("red-%d", i)
		repo.Seed("Product", map[string]any{
			"id": id, "name": id, "tenant_id": "t1", "company_id": "c1", "price": 50.0,
		})
		repo.Seed("ProductVariant", map[string]any{
			"id": variant, "product_id": id, "tenant_id": "t1", "company_id": "c1", "is_active": true,
			"pricing_mode": "fixed", "price": 100.0,
		})
		price := 100.0
		if i == len(items)-1 {
			price = 60
		}
		items[i] = map[string]any{
			"product_id": id, "product_variant_id": variant, "quantity": 1.0, "unit_price": price, "subtotal": price,
		}
	}
	order := approvalOrder(9960)
	order["items"] = items
	delete(order, "customer_id")
	patch := map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, order, patch); err != nil {
		t.Fatal(err)
	}
	if patch["status"] != salesOrderPendingApproval || !strings.Contains(conv.AsString(patch["approval_note"]), "40% discount") {
		t.Fatalf("expected approval for the last line's discount, got %v", patch)
	}
	if counting.lists["Product"] != 1 || counting.lists["ProductVariant"] != 1 || counting.lists["PriceList"] != 1 ||
		counting.gets["Product"] != 0 || counting.gets["ProductVariant"] != 0 || counting.gets["Company"] != 1 {
		t.Fatalf("approval pricing reads = lists %v, gets %v", counting.lists, counting.gets)
	}
}

func TestSalesOrderApprovalRejectsVariantOfAnotherProduct(t *testing.T) {
	svc, repo, ctx := salesOrderApprovalFixture(t)
	repo.Seed("ProductVariant", map[string]any{
		"id": "foreign", "product_id": "another", "tenant_id": "t1", "company_id": "c1", "is_active": true,
	})
	order := approvalOrder(100)
	conv.ExtractItems(order["items"])[0].(map[string]any)["product_variant_id"] = "foreign"
	patch := map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, order, patch); !apperr.IsNotFound(err) {
		t.Fatalf("expected variant mismatch to stop confirmation, got %v", err)
	}
}
