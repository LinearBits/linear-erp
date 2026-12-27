package service

import (
	"context"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

func invoiceStaff(ctx context.Context, role string) context.Context {
	return tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1", UserID: "u-" + role, Role: role})
}

// A sales.credit_check rule of the company's own decides on an invoice raised
// without an order: it may refuse one within the limit and approve one past it.
func TestDirectInvoiceFollowsTheCompanysCreditRule(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	repo := svc.Repo()
	for id, extra := range map[string]map[string]any{
		"cust-cr":   {"full_name": "Ada", "credit_limit": 100.0, "account_balance": 40.0, "customer_type": "wholesale"},
		"cust-free": {"full_name": "Bo", "account_balance": 40.0},
		"cust-ex":   {"full_name": "Cy", "credit_limit": 1200.0, "account_balance": 746.07},
	} {
		extra["id"], extra["tenant_id"], extra["company_id"] = id, "tenant-1", "company-1"
		if _, err := repo.Create(ctx, "Customer", extra); err != nil {
			t.Fatal(err)
		}
	}
	setting := func(key, value string) {
		t.Helper()
		if _, err := repo.Create(ctx, "SystemSetting", map[string]any{"id": "s-" + key, "tenant_id": "tenant-1", "company_id": "company-1", "category": "sales", "setting_key": key, "setting_value": value}); err != nil {
			t.Fatal(err)
		}
	}
	invoice := func(customer string, total float64) map[string]any {
		return map[string]any{"invoice_type": "sales", "invoice_number": "INV-1", "customer_id": customer, "company_id": "company-1", "total": total}
	}
	clerk, supervisor := invoiceStaff(ctx, "sales_rep"), invoiceStaff(ctx, "supervisor")
	check := func(ctx context.Context, doc map[string]any) error {
		return svc.checkSalesInvoiceCredit(ctx, doc, invoicekind.Sales)
	}
	refused := func(name string, err error, words string) {
		t.Helper()
		if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), words) {
			t.Errorf("%s: err = %v, want %q", name, err, words)
		}
	}

	rules := useCompanyRules(t, map[string]func(map[string]any) map[string]any{
		"sales.credit_check": func(in map[string]any) map[string]any {
			switch total := in["order_total"].(float64); {
			case total == 20:
				return map[string]any{"approved": false, "rejection_reason": "Wholesale invoices are paid up front."}
			case total == 21:
				return map[string]any{"approved": false, "rejection_reason": ""}
			case total > 500:
				return map[string]any{"approved": false, "rejection_reason": "Nothing over 500"}
			}
			return map[string]any{"approved": true, "rejection_reason": ""}
		},
	})
	// The setting that checks invoices is off: the rule decides all the same.
	refused("within the limit", check(clerk, invoice("cust-cr", 20)), "This invoice needs a supervisor: Wholesale invoices are paid up front. Save it as a draft")
	want := map[string]any{
		"customer_id": "cust-cr", "order_total": 20.0, "credit_limit": 100.0, "has_credit_limit": true, "open_balance": 40.0,
		"available_credit": 60.0, "risk_tier": "low", "overdue_days": 0,
	}
	if in := rules.asked["sales.credit_check"][0]; !reflect.DeepEqual(in, want) {
		t.Errorf("asked with %+v, want %+v", in, want)
	}
	refused("no reason given", check(clerk, invoice("cust-cr", 21)), "your credit rule does not approve it for Ada")
	if err := check(clerk, invoice("cust-ex", 453.93)); err != nil {
		t.Error(err)
	}
	if in := rules.asked["sales.credit_check"][2]; in["available_credit"] != 453.93 {
		t.Errorf("1,200 less 746.07 is asked about as %v", in["available_credit"])
	}
	if err := check(supervisor, invoice("cust-cr", 20)); err != nil {
		t.Errorf("a supervisor approves it by issuing it: %v", err)
	}
	setting("credit_check_invoices", "true")
	if err := check(clerk, invoice("cust-cr", 200)); err != nil {
		t.Errorf("past the limit, approved by the rule: %v", err)
	}
	if svc.invoiceCreditLimitEnforced(clerk, invoice("cust-cr", 200)) {
		t.Error("the balance refresh undoes what the rule approved")
	}
	refused("past the limit", check(clerk, invoice("cust-cr", 600)), "past their credit limit of 100.00 (they owe 40.00): Nothing over 500")
	// A customer without a limit has as good as endless credit, so a rule that
	// compares with what is left lets them through, and one that reads something
	// else about them, a late invoice say, can still refuse.
	for id, due := range map[string]string{"late": "2026-11-20", "later": "2026-11-28", "next": "2027-01-10"} {
		if _, err := repo.Create(ctx, "Invoice", map[string]any{
			"id": id, "tenant_id": "tenant-1", "company_id": "company-1", "customer_id": "cust-free", "invoice_type": "sales",
			"status": "sent", "balance_due": 5.0, "due_at": due,
		}); err != nil {
			t.Fatal(err)
		}
	}
	svc.deps.Clock = pluginkit.FixedClock{Fixed: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}
	asked := len(rules.asked["sales.credit_check"])
	refused("without a limit", check(clerk, invoice("cust-free", 20)), "This invoice needs a supervisor: Wholesale invoices are paid up front. Save it as a draft")
	want = map[string]any{
		"customer_id": "cust-free", "order_total": 20.0, "credit_limit": 0.0, "has_credit_limit": false, "open_balance": 40.0,
		"available_credit": 1e12 - 40, "risk_tier": "medium", "overdue_days": 11,
	}
	if in := rules.asked["sales.credit_check"][asked:]; len(in) != 1 || !reflect.DeepEqual(in[0], want) {
		t.Errorf("without a limit, asked with %+v, want %+v", in, want)
	}
	if err := check(clerk, invoice("cust-free", 200)); err != nil {
		t.Errorf("without a limit, approved by the rule: %v", err)
	}
	ordered := invoice("cust-cr", 20)
	ordered["sales_order_id"] = "so-1"
	if err := check(clerk, ordered); err != nil {
		t.Errorf("an order's invoice was judged with the order: %v", err)
	}
	setting("credit_limit_action", `"block"`)
	refused("refused outright", check(supervisor, invoice("cust-cr", 20)), "This invoice cannot be issued: Wholesale invoices are paid up front")

	// A rule that gives no answer leaves the company's settings in charge.
	useCompanyRules(t, map[string]func(map[string]any) map[string]any{
		"sales.credit_check": func(map[string]any) map[string]any { return map[string]any{} },
	})
	for _, customer := range []string{"cust-cr", "cust-free"} {
		if err := check(clerk, invoice(customer, 20)); err != nil {
			t.Errorf("no answer, nothing held against %s: %v", customer, err)
		}
	}
	refused("no answer, past the limit", check(clerk, invoice("cust-cr", 200)), "past their credit limit of 100.00")
}

// A pricing.min_price_guard rule of the company's own names the minimum price
// of any product on an invoice raised without an order, or refuses the price.
func TestDirectInvoiceFollowsTheCompanysMinimumPriceRule(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	for id, row := range map[string]map[string]any{
		"p-bolt": {"name": "Bolt", "min_price": 90.0}, "p-nut": {"name": "Nut"}, "p-gem": {"name": "Gem"},
		"p-oil": {"name": "Oil", "min_price": 30.0},
	} {
		row["id"], row["tenant_id"], row["company_id"] = id, "tenant-1", "company-1"
		if _, err := svc.Repo().Create(ctx, "Product", row); err != nil {
			t.Fatal(err)
		}
	}
	rules := useCompanyRules(t, map[string]func(map[string]any) map[string]any{
		"pricing.min_price_guard": func(in map[string]any) map[string]any {
			// The rule's steps hand on what they were asked with.
			out := maps.Clone(in)
			switch out["allowed"] = true; in["product_id"] {
			case "p-nut":
				out["min_price"] = 8.0
			case "p-gem":
				out["allowed"], out["floor_price"], out["reason"] = in["quantity"].(float64) >= 10, 0.0, "sold_by_the_ten"
			case "p-bolt":
				out["floor_price"] = 50.0
			}
			return out
		},
	})
	check := func(role, product string, quantity, price float64) error {
		return svc.checkSalesInvoiceMinPrice(invoiceStaff(ctx, role), map[string]any{
			"customer_id": "c", "items": []map[string]any{{"product_id": product, "quantity": quantity, "unit_price": price}},
		}, invoicekind.Sales)
	}
	for _, tc := range []struct {
		name, product   string
		quantity, price float64
		words           string
	}{
		{"a minimum the product does not have", "p-nut", 2, 7, "Nut below the minimum price"},
		{"at the rule's minimum", "p-nut", 2, 8, ""},
		{"below the product's minimum, above the rule's", "p-bolt", 1, 60, ""},
		{"below the rule's", "p-bolt", 1, 40, "Bolt below the minimum price"},
		{"allowed below the product's minimum, whatever it is", "p-oil", 1, 5, ""},
		{"a price the rule does not allow", "p-gem", 2, 500, "This invoice needs a supervisor: Gem: sold by the ten. Save it as a draft"},
		{"one it allows", "p-gem", 10, 1, ""},
	} {
		err := check("cashier", tc.product, tc.quantity, tc.price)
		if tc.words == "" && err != nil || tc.words != "" && (!apperr.IsBadRequest(err) || !strings.Contains(err.Error(), tc.words)) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.words)
		}
	}
	want := map[string]any{"product_id": "p-nut", "min_price": 0.0, "final_price": 7.0, "quantity": 2.0}
	if in := rules.asked["pricing.min_price_guard"][0]; !reflect.DeepEqual(in, want) {
		t.Errorf("asked with %+v, want %+v", in, want)
	}
	if err := check("cashier", "p-gem", 3, 1.1); err == nil {
		t.Error("the rule allows a gem only by the ten")
	}
	questions := rules.asked["pricing.min_price_guard"]
	if in := questions[len(questions)-1]; in["final_price"] != 1.1 {
		t.Errorf("three for 3.30 are asked about at %v each", in["final_price"])
	}
	if err := check("supervisor", "p-gem", 2, 500); err != nil {
		t.Errorf("a supervisor approves it by issuing it: %v", err)
	}
}

// limitAuthz lets everyone write invoices, with the discount limit of limits.
type limitAuthz struct {
	authztest.DenyAll
	limits plugincaps.RoleLimits
}

func (a limitAuthz) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return a.limits, nil
}

// salesPolicy puts a discount to the company's rule as the sales module does.
type salesPolicy struct{ plugincaps.SalesPolicyPort }

func (salesPolicy) EvaluateDiscountApproval(ctx context.Context, pct float64, role string, total float64) plugincaps.DiscountApprovalResult {
	limit, _ := plugincaps.DiscountLimitFromContext(ctx)
	r, _ := logicinvoke.ResolveOptional(ctx, "sales.discount_approval", map[string]any{
		"discount_pct": pct, "role": role, "role_limit_pct": limit, "sale_total": total,
	})
	if len(r.Output) == 0 {
		return plugincaps.DiscountApprovalResult{RequiresManager: true}
	}
	out := plugincaps.DiscountApprovalResult{UsedLogic: true}
	out.AutoApprove, _ = r.Output["auto_approve"].(bool)
	out.RequiresManager, _ = r.Output["requires_manager"].(bool)
	out.RejectionReason, _ = r.Output["rejection_reason"].(string)
	return out
}

// A sales.discount_approval rule of the company's own decides on every discount
// of an invoice raised without an order: it lets one past the limit of the
// person's role, or asks for a manager within it.
func TestDirectInvoiceFollowsTheCompanysDiscountRule(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	overridePort(svc.deps.Registry, plugincaps.CapSalesPolicy, salesPolicy{})
	svc.authz = limitAuthz{limits: plugincaps.RoleLimits{MaxDiscountPercent: 10, DiscountTier: "cashier"}}
	invoice := func(header float64, line map[string]any) map[string]any {
		line["quantity"], line["unit_price"] = 2.0, 50.0
		return map[string]any{"company_id": "company-1", "total": 90.0, "discount": header, "items": []map[string]any{line}}
	}
	check := func(ctx context.Context, doc map[string]any) error {
		return svc.checkSalesInvoiceDiscount(ctx, doc, invoicekind.Sales)
	}
	clerk := invoiceStaff(ctx, "cashier")
	if err := check(clerk, invoice(60, map[string]any{})); err != nil {
		t.Fatalf("no rule of the company's own: %v", err)
	}
	rules := useCompanyRules(t, map[string]func(map[string]any) map[string]any{
		"sales.discount_approval": func(in map[string]any) map[string]any {
			switch pct := in["discount_pct"].(float64); {
			case pct == 5:
				return map[string]any{"auto_approve": false, "requires_manager": false}
			case pct == 7:
				return nil
			case pct > 20:
				return map[string]any{"auto_approve": pct <= 30, "requires_manager": true, "rejection_reason": "Ask Sam about 20% and more."}
			}
			return map[string]any{"auto_approve": true, "requires_manager": false}
		},
	})
	for _, tc := range []struct {
		name  string
		doc   map[string]any
		words string
		asked float64
	}{
		{"no discount", invoice(0, map[string]any{}), "", 0},
		{"within the limit", invoice(10, map[string]any{}), "", 10},
		{"held within the limit", invoice(5, map[string]any{}), "This invoice needs a manager: a 5% discount has to be approved. Save it as a draft", 5},
		{"a rule that cannot answer", invoice(7, map[string]any{}), "", 7},
		{"past the limit", invoice(15, map[string]any{}), "", 15},
		{"a line's percentage and the invoice's amount", invoice(10, map[string]any{"discount": 10.0, "discount_type": "percent"}), "", 20},
		{"approved, by a manager", invoice(25, map[string]any{}),
			"This invoice needs a manager or administrator whose discount limit covers 25%, and yours is 10%: Ask Sam about 20% and more. Save it as a draft", 25},
		{"not approved", invoice(0, map[string]any{"discount": 40.0}), "covers 40%", 40},
	} {
		asked := len(rules.asked["sales.discount_approval"])
		err := check(clerk, tc.doc)
		if tc.words == "" && err != nil || tc.words != "" && (!apperr.IsBadRequest(err) || !strings.Contains(err.Error(), tc.words)) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.words)
		}
		questions := rules.asked["sales.discount_approval"][asked:]
		if tc.asked == 0 {
			if len(questions) != 0 {
				t.Errorf("%s: asked %+v", tc.name, questions)
			}
			continue
		}
		if want := (map[string]any{"discount_pct": tc.asked, "role": "cashier", "role_limit_pct": 10.0, "sale_total": 90.0}); len(questions) != 1 || !reflect.DeepEqual(questions[0], want) {
			t.Errorf("%s: asked %+v, want %+v", tc.name, questions, want)
		}
	}

	ordered := invoice(60, map[string]any{})
	ordered["sales_order_id"] = "so-1"
	if err := check(clerk, ordered); err != nil {
		t.Errorf("an order's discount was approved with the order: %v", err)
	}
	if err := check(tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"}), invoice(60, map[string]any{})); err != nil {
		t.Errorf("an invoice the app repeats: %v", err)
	}
	svc.authz = limitAuthz{limits: plugincaps.RoleLimits{MaxDiscountPercent: 50, DiscountTier: "manager"}}
	for author, words := range map[string]string{
		"u-cashier": "", "": "", "u-manager": "This invoice needs another manager: Ask Sam about 20% and more. Save it as a draft for them",
	} {
		draft := invoice(40, map[string]any{})
		draft["created_by_id"] = author
		if err := check(invoiceStaff(ctx, "manager"), draft); words == "" && err != nil || words != "" && (err == nil || !strings.Contains(err.Error(), words)) {
			t.Errorf("a manager whose limit covers it issues the draft of %q: err = %v, want %q", author, err, words)
		}
	}
	written := context.WithValue(ctx, newInvoiceKey{}, true)
	if err := check(invoiceStaff(written, "manager"), invoice(40, map[string]any{})); err == nil || !strings.Contains(err.Error(), "needs another manager") {
		t.Errorf("a manager's own new invoice: %v", err)
	}
	if err := check(invoiceStaff(written, "manager"), invoice(10, map[string]any{})); err != nil {
		t.Errorf("a manager's own, and the rule lets it go: %v", err)
	}
	if err := check(invoiceStaff(written, "admin"), invoice(40, map[string]any{})); err != nil {
		t.Errorf("an administrator's own: %v", err)
	}
	if err := check(invoiceStaff(ctx, "manager"), invoice(60, map[string]any{})); err == nil || !strings.Contains(err.Error(), "covers 60%, and yours is 50%") {
		t.Errorf("a manager past their own limit: %v", err)
	}
	if err := check(invoiceStaff(ctx, "supervisor"), invoice(25, map[string]any{})); err == nil || !strings.Contains(err.Error(), "needs a manager: Ask Sam about 20% and more. Save") {
		t.Errorf("a supervisor where the rule asks for a manager: %v", err)
	}
	svc.deps.Registry.Deregister(plugincaps.CapSalesPolicy)
	if err := check(clerk, invoice(60, map[string]any{})); err != nil {
		t.Errorf("without the Sales app: %v", err)
	}
}

// An invoice names the company's own rules that decided on it, and a draft
// priced again without the tax rule no longer names that one.
func TestInvoiceKeepsTheRulesThatDecidedOnIt(t *testing.T) {
	tax := logicinvoke.Decision{Key: "tax.determine_rate", Source: "company", Revision: 1, Outcome: "5% tax"}
	terms := logicinvoke.Decision{Key: "finance.payment_terms", Source: "company", Revision: 2, Outcome: "applied"}
	doc := map[string]any{"raw_payload": map[string]any{"note": "kept"}}
	storeInvoiceDecisions(doc, []logicinvoke.Decision{tax, terms})
	if got := logicinvoke.DecisionsFromPayload(doc["raw_payload"]); !reflect.DeepEqual(got, []logicinvoke.Decision{tax, terms}) {
		t.Fatalf("stored %+v", got)
	}
	storeInvoiceDecisions(doc, nil)
	if got := logicinvoke.DecisionsFromPayload(doc["raw_payload"]); !reflect.DeepEqual(got, []logicinvoke.Decision{terms}) {
		t.Fatalf("after pricing without the tax rule: %+v", got)
	}
	if invoicePayload(doc)["note"] != "kept" {
		t.Fatalf("payload = %+v", doc["raw_payload"])
	}
	plain := map[string]any{"total": 1.0}
	if storeInvoiceDecisions(plain, nil); len(plain) != 1 {
		t.Fatalf("no rule decided, yet the invoice became %+v", plain)
	}
}
