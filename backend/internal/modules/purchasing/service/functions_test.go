package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type purchasingFixture struct {
	repo     *testutil.MockEntityRepository
	registry pluginkit.ServiceRegistry
	fns      *functions.Registry
	budget   *overBudget
	domain   *DomainService
	// otherApprover is whether a user besides the caller holds an approver role.
	otherApprover bool
}

// newPurchasingFixture seeds an active vendor and a PO po-1 in status with
// two lines (10 x 30 and 2 x 100 less 40 discount).
func newPurchasingFixture(t *testing.T, status string) *purchasingFixture {
	t.Helper()
	return newPurchasingFixtureAs(t, status, allowAll{})
}

func newPurchasingFixtureAs(t *testing.T, status string, auth plugincaps.AuthorizationPort) *purchasingFixture {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "currency": "USD"})
	repo.Seed("Vendor", map[string]any{"id": "v-1", "name": "Acme", "status": "active"})
	repo.Seed("Product", map[string]any{"id": "p-1", "name": "Flour"}, map[string]any{"id": "p-2", "name": "Sugar"})
	repo.Seed("PurchaseOrder", map[string]any{
		"id": "po-1", "order_number": "PO-1", "supplier_id": "v-1", "status": status,
		"total": 10.0, "tax_total": 50.0, "discount_total": 20.0, "company_id": "c1",
	})
	repo.Seed("PurchaseOrderItem",
		map[string]any{"id": "poi-1", "purchase_order_id": "po-1", "product_id": "p-1", "quantity": 10.0, "unit_price": 30.0},
		map[string]any{"id": "poi-2", "purchase_order_id": "po-1", "product_id": "p-2", "quantity": 2.0, "unit_price": 100.0, "discount_amount": 40.0},
	)
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, auth)
	registry.Register(plugincaps.CapVendorLookup, plugincaps.VendorLookupPort(repoVendors{repo: repo}))
	budget := &overBudget{}
	registry.Register(plugincaps.CapBudgeting, plugincaps.BudgetingPort(budget))
	fns := functions.NewRegistry()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: registry, TxMgr: testutil.NoOpTxManager{}})
	f := &purchasingFixture{repo: repo, registry: registry, fns: fns, budget: budget}
	domain := NewDomain(deps, nil, NewService(deps), nil)
	f.domain = domain
	domain.otherApproverExists = func(context.Context, []string, []string) (bool, error) { return f.otherApprover, nil }
	RegisterFunctions(fns, domain)
	return f
}

// adminCtx is the company administrator of c1 (by default nobody else can
// approve its orders: purchasingFixture.otherApprover).
func adminCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{CompanyID: "c1", UserID: "u-approver", Role: "company_admin"})
}

func (f *purchasingFixture) act(ctx context.Context, action string) (map[string]any, error) {
	raw, _ := json.Marshal(map[string]any{"purchase_order_id": "po-1", "action": action})
	out, err := f.fns.Dispatch(ctx, "approvePurchaseOrder", raw)
	if err != nil {
		return nil, err
	}
	m, _ := out.(map[string]any)
	return m, nil
}

func (f *purchasingFixture) status(t *testing.T) string {
	t.Helper()
	po, err := crud.NewCRUDPort(f.repo).Get(context.Background(), "PurchaseOrder", "po-1")
	if err != nil {
		t.Fatal(err)
	}
	return po["status"].(string)
}

func TestApprovePurchaseOrder_Transitions(t *testing.T) {
	cases := []struct {
		from, action, want string
		wantErr            string
	}{
		{"draft", "submit", "submitted", ""},
		{"rejected", "submit", "submitted", ""},
		{"submitted", "approve", "approved", ""},
		{"draft", "approve", "approved", ""},
		{"submitted", "reject", "rejected", ""},
		{"approved", "send", "sent", ""},
		{"approved", "cancel", "cancelled", ""},
		{"sent", "cancel", "cancelled", ""},
		{"partially_received", "close", "closed", ""},
		// sent is reachable only from approved: approval and budget come first.
		{"draft", "send", "", "only approved purchase orders can be sent"},
		{"submitted", "send", "", "only approved purchase orders can be sent"},
		{"approved", "approve", "", "already approved"},
		{"draft", "reject", "", "only submitted"},
		{"received", "cancel", "", "cannot be cancelled"},
		{"approved", "close", "", "only partially received"},
		{"draft", "receive", "", "action must be one of"},
	}
	for _, tc := range cases {
		t.Run(tc.from+"/"+tc.action, func(t *testing.T) {
			f := newPurchasingFixture(t, tc.from)
			out, err := f.act(adminCtx(), tc.action)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				if got := f.status(t); got != tc.from {
					t.Fatalf("status moved to %q on a refused action", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("Dispatch: %v", err)
			}
			po, _ := out["purchase_order"].(map[string]any)
			if out["success"] != true || po["status"] != tc.want || f.status(t) != tc.want {
				t.Fatalf("result = %#v, stored %q, want %q", out, f.status(t), tc.want)
			}
		})
	}
}

func TestApprovePurchaseOrder_ApproveStampsApprover(t *testing.T) {
	f := newPurchasingFixture(t, "submitted")
	out, err := f.act(adminCtx(), "approve")
	if err != nil {
		t.Fatal(err)
	}
	po := out["purchase_order"].(map[string]any)
	if po["approved_by"] != "u-approver" || po["approved_at"] == nil {
		t.Fatalf("approval stamp missing: %#v", po)
	}
}

func TestApprovePurchaseOrder_RefusesUnorderable(t *testing.T) {
	t.Run("no lines", func(t *testing.T) {
		f := newPurchasingFixture(t, "draft")
		f.repo.Seed("PurchaseOrder", map[string]any{"id": "po-2", "order_number": "PO-2", "supplier_id": "v-1", "status": "draft"})
		raw, _ := json.Marshal(map[string]any{"purchase_order_id": "po-2", "action": "submit"})
		if _, err := f.fns.Dispatch(context.Background(), "approvePurchaseOrder", raw); err == nil || !strings.Contains(err.Error(), "at least one line") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("suspended supplier", func(t *testing.T) {
		f := newPurchasingFixture(t, "submitted")
		if _, err := crud.NewCRUDPort(f.repo).Update(context.Background(), "Vendor", "v-1", map[string]any{"status": "suspended"}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.act(adminCtx(), "approve"); err == nil || !strings.Contains(err.Error(), "not active") {
			t.Fatalf("err = %v", err)
		}
		if f.status(t) != "submitted" {
			t.Fatal("a refused approval must not move the order")
		}
	})
	t.Run("cancel after goods arrived", func(t *testing.T) {
		// A receipt moves the order to partially_received in its own transaction.
		f := newPurchasingFixture(t, "partially_received")
		if _, err := crud.NewCRUDPort(f.repo).Update(context.Background(), "PurchaseOrderItem", "poi-1", map[string]any{"received_quantity": 1.0}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.act(adminCtx(), "cancel"); err == nil || !strings.Contains(err.Error(), "close it instead") {
			t.Fatalf("err = %v", err)
		}
	})
}

type allowAll struct{ authztest.DenyAll }

func (allowAll) CheckPermission(context.Context, string, string) error { return nil }

func (allowAll) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	return item
}

type repoVendors struct {
	plugincaps.VendorLookupPort
	repo *testutil.MockEntityRepository
}

func (v repoVendors) GetVendor(ctx context.Context, id string) (*plugincaps.VendorInfo, error) {
	row, err := crud.NewCRUDPort(v.repo).Get(ctx, "Vendor", id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, apperr.NotFound("Vendor", id)
	}
	return &plugincaps.VendorInfo{VendorID: id, Status: row["status"].(string), Active: row["status"] == "active"}, nil
}

// SupplierPrices lists none unless the repository has some for the supplier.
func (v repoVendors) SupplierPrices(ctx context.Context, queries []plugincaps.SupplierPriceQuery) ([]*plugincaps.SupplierPrice, error) {
	out := make([]*plugincaps.SupplierPrice, len(queries))
	for i, q := range queries {
		rows, _, err := crud.NewCRUDPort(v.repo).List(ctx, "VendorItem", map[string]any{
			"vendor_id": q.VendorID, "product_id": q.ProductID, "currency": q.Currency,
		}, 1, 0)
		if err != nil {
			return nil, err
		}
		if len(rows) > 0 {
			out[i] = &plugincaps.SupplierPrice{UnitPrice: rows[0]["unit_price"].(float64), SupplierSKU: rows[0]["supplier_sku"].(string)}
		}
	}
	return out, nil
}

type denyApprove struct{ authztest.DenyAll }

func (denyApprove) CheckPermission(_ context.Context, resource, action string) error {
	if action == plugincaps.ActionApprove {
		return apperr.Forbidden("missing " + resource + ":" + action)
	}
	return nil
}

func TestApprovePurchaseOrder_DecisionsNeedApprovePermission(t *testing.T) {
	for _, action := range []string{"approve", "reject", "close"} {
		f := newPurchasingFixtureAs(t, "submitted", denyApprove{})
		if _, err := f.act(adminCtx(), action); !apperr.IsForbidden(err) {
			t.Fatalf("%s without purchaseorder:approve: err = %v, want forbidden", action, err)
		}
	}
	// Cancelling an approved (or sent) order is an approver's call.
	for _, status := range []string{"approved", "sent"} {
		f := newPurchasingFixtureAs(t, status, denyApprove{})
		if _, err := f.act(adminCtx(), "cancel"); !apperr.IsForbidden(err) {
			t.Fatalf("cancel of a(n) %s order without purchaseorder:approve: err = %v, want forbidden", status, err)
		}
		if f.status(t) != status {
			t.Fatalf("a refused cancel moved the order to %s", f.status(t))
		}
	}
	// A buyer withdraws their own draft or submission.
	for _, status := range []string{"draft", "submitted", "rejected"} {
		f := newPurchasingFixtureAs(t, status, denyApprove{})
		if _, err := f.act(adminCtx(), "cancel"); err != nil {
			t.Fatalf("an editor may cancel a(n) %s order: %v", status, err)
		}
		if f.status(t) != "cancelled" {
			t.Fatalf("status = %s, want cancelled", f.status(t))
		}
	}
	f := newPurchasingFixtureAs(t, "draft", denyApprove{})
	if _, err := f.act(adminCtx(), "submit"); err != nil {
		t.Fatalf("a clerk may submit: %v", err)
	}
}

func TestRegisterFunctions_permissions(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, NewDomain(depstest.Complete(pluginkit.ServiceDeps{}), nil, nil, nil))
	for fn, want := range map[string]string{
		"approvePurchaseOrder":            plugincaps.ActionEdit,
		"emailPurchaseOrder":              plugincaps.ActionEdit,
		"getPurchaseOrderApproveOutcomes": plugincaps.ActionApprove,
		"getPurchaseOrderMetrics":         plugincaps.ActionView,
	} {
		p, ok := reg.GetPermission(fn)
		if !ok || p.Resource != "purchaseorder" || p.Action != want {
			t.Fatalf("%s permission = %+v (%v), want %s", fn, p, ok, want)
		}
	}
}

type overBudget struct {
	plugincaps.BudgetingPort
	req  plugincaps.BudgetCheckRequest
	reqs []plugincaps.BudgetCheckRequest
}

func (o *overBudget) CheckBudget(_ context.Context, req plugincaps.BudgetCheckRequest) (plugincaps.BudgetCheckResult, error) {
	o.req = req
	o.reqs = append(o.reqs, req)
	return plugincaps.BudgetCheckResult{OverBudget: true, Warnings: []string{"Budget \"Stock\" exceeded"}}, nil
}

// The budget is charged the PO value the server derives from the stored lines
// (never a client total), and its warnings come back to the approver.
func TestApprovePurchaseOrder_BudgetUsesDerivedTotal(t *testing.T) {
	f := newPurchasingFixture(t, "submitted")
	out, err := f.act(adminCtx(), "approve")
	if err != nil {
		t.Fatal(err)
	}
	// lines 300 + (200-40) = 460, less header discount 20 → 440 net of tax.
	if f.budget.req.Amount != 440 || f.budget.req.DocumentID != "po-1" || f.budget.req.DocumentType != plugincaps.BudgetDocPurchaseOrder {
		t.Fatalf("budget request = %+v", f.budget.req)
	}
	if w, _ := out["budget_warnings"].([]string); len(w) != 1 {
		t.Fatalf("budget warnings missing: %#v", out)
	}
	// They also stay on the order, for an approval nobody is waiting on (its
	// approval chain) and for whoever opens the order later.
	stored, _ := f.repo.Get(context.Background(), "PurchaseOrder", "po-1")
	raw, _ := stored["raw_payload"].(map[string]any)
	if w, _ := raw["budget_warnings"].([]string); len(w) != 1 {
		t.Fatalf("budget warnings not stored on the order: %#v", stored["raw_payload"])
	}
}

// Each line is charged to its product's inventory account, sharing the net
// value (after the header discount) by line value.
func TestApprovePurchaseOrder_BudgetChargesEachProductsInventoryAccount(t *testing.T) {
	f := newPurchasingFixture(t, "submitted")
	f.repo.Seed("Product", map[string]any{"id": "p-1", "company_id": "c1", "inventory_account": plugincaps.RawMaterialsInventoryAccount})
	out, err := f.act(adminCtx(), "approve")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]float64{}
	for _, r := range f.budget.reqs {
		got[r.AccountSymbol] = r.Amount
	}
	// net 440: p-1 300/460 → 286.96, p-2 160/460 → 153.04.
	if len(got) != 2 || got[plugincaps.RawMaterialsInventoryAccount] != 286.96 || got[plugincaps.InventoryAccount] != 153.04 {
		t.Fatalf("budget charges = %v", got)
	}
	if f.budget.reqs[0].AccountSymbol != plugincaps.InventoryAccount || f.budget.reqs[1].AccountSymbol != plugincaps.RawMaterialsInventoryAccount {
		t.Fatalf("budget accounts were checked in item order: %s, %s", f.budget.reqs[0].AccountSymbol, f.budget.reqs[1].AccountSymbol)
	}
	if !f.budget.reqs[0].Date.Equal(f.budget.reqs[1].Date) {
		t.Fatalf("one approval used different budget dates: %v and %v", f.budget.reqs[0].Date, f.budget.reqs[1].Date)
	}
	// The budget period is the company's day of approval (a company without
	// a timezone keeps UTC), not the instant.
	po, _ := out["purchase_order"].(map[string]any)
	approvedAt, _ := po["approved_at"].(string)
	instant, err := time.Parse(time.RFC3339, approvedAt)
	if err != nil {
		t.Fatal(err)
	}
	if want := instant.UTC().Truncate(24 * time.Hour); !f.budget.reqs[0].Date.Equal(want) {
		t.Fatalf("budget date %v differs from the approval day %v", f.budget.reqs[0].Date, want)
	}
}

type fixedRate struct {
	plugincaps.FinancePostPort
	rate float64
}

func (r fixedRate) BaseCurrencyRate(context.Context, plugincaps.BaseCurrencyRateRequest) (plugincaps.BaseCurrencyRate, error) {
	return plugincaps.BaseCurrencyRate{Rate: r.rate, Foreign: true}, nil
}

func TestApprovePurchaseOrder_BudgetInBaseCurrency(t *testing.T) {
	f := newPurchasingFixture(t, "submitted")
	if _, err := crud.NewCRUDPort(f.repo).Update(context.Background(), "Company", "c1", map[string]any{"currency": "EGP"}); err != nil {
		t.Fatal(err)
	}
	if _, err := crud.NewCRUDPort(f.repo).Update(context.Background(), "PurchaseOrder", "po-1", map[string]any{"currency": "USD"}); err != nil {
		t.Fatal(err)
	}
	f.registry.Register(plugincaps.CapFinancePost, plugincaps.FinancePostPort(fixedRate{rate: 50}))
	if _, err := f.act(adminCtx(), "approve"); err != nil {
		t.Fatal(err)
	}
	if f.budget.req.Amount != 22000 {
		t.Fatalf("budget amount = %v, want 440 USD x 50 = 22000", f.budget.req.Amount)
	}
	po, err := crud.NewCRUDPort(f.repo).Get(context.Background(), "PurchaseOrder", "po-1")
	if err != nil {
		t.Fatal(err)
	}
	if po["exchange_rate"] != 50.0 {
		t.Fatalf("stored approval exchange rate = %v, want 50", po["exchange_rate"])
	}
}

func TestGetPurchaseOrderMetrics_ScopeFromContext(t *testing.T) {
	stub := &stubMetricsRepo{}
	reg := functions.NewRegistry()
	RegisterFunctions(reg, NewDomain(depstest.Complete(pluginkit.ServiceDeps{}), stub, nil, nil))
	raw := []byte(`{}`)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1"})
	out, err := reg.Dispatch(ctx, "getPurchaseOrderMetrics", raw)
	if err != nil {
		t.Fatal(err)
	}
	if stub.tenantID != "t-1" || stub.companyID != "c-1" {
		t.Fatalf("scope = %s/%s", stub.tenantID, stub.companyID)
	}
	m := out.(map[string]any)
	if m["total_count"] != int64(3) {
		t.Fatalf("out = %#v", out)
	}
	// Orders in two currencies are totalled per currency, not added up.
	if byCurrency, _ := m["amounts_by_currency"].(map[string]float64); byCurrency["EGP"] != 1000 || byCurrency["USD"] != 500 {
		t.Fatalf("amounts_by_currency = %#v, want EGP 1000 and USD 500", m["amounts_by_currency"])
	}
	if _, err := reg.Dispatch(context.Background(), "getPurchaseOrderMetrics", []byte(`{}`)); err == nil {
		t.Fatal("metrics without a company scope must fail")
	}
	// The scope is never taken from the body.
	if _, err := reg.Dispatch(ctx, "getPurchaseOrderMetrics", []byte(`{"company_id":"other"}`)); err == nil {
		t.Fatal("a body scope must be refused")
	}
}
