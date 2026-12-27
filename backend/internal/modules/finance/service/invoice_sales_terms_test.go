package service

import (
	"context"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A direct sales invoice without terms or a due date used to fall due the day
// it was issued; it now follows the customer's terms, else the company's
// default, else Net 30, as invoices made from orders do.
func TestDirectSalesInvoiceTakesTheTermsPrecedence(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	repo := svc.Repo()
	line := []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 10}}

	created, err := svc.Invoices().Create(ctx, map[string]any{"customer_id": "customer-1", "items": line})
	if err != nil {
		t.Fatal(err)
	}
	if created["payment_terms"] != "net_30" {
		t.Fatalf("nothing set: terms = %v, want net_30", created["payment_terms"])
	}

	if _, err := repo.Create(ctx, "SystemSetting", map[string]any{"tenant_id": "tenant-1", "company_id": "company-1", "category": "sales", "setting_key": "default_payment_terms", "setting_value": `"net_15"`}); err != nil {
		t.Fatal(err)
	}
	created, err = svc.Invoices().Create(ctx, map[string]any{"customer_id": "customer-1", "items": line})
	if err != nil || created["payment_terms"] != "net_15" {
		t.Fatalf("company default: terms = %v, %v", created["payment_terms"], err)
	}

	if _, err := repo.Create(ctx, "Customer", map[string]any{"id": "cust-own", "tenant_id": "tenant-1", "company_id": "company-1", "payment_terms": "net_60"}); err != nil {
		t.Fatal(err)
	}
	created, err = svc.Invoices().Create(ctx, map[string]any{"customer_id": "cust-own", "items": line})
	if err != nil || created["payment_terms"] != "net_60" {
		t.Fatalf("customer terms: terms = %v, %v", created["payment_terms"], err)
	}

	// Terms given are kept, and must be terms an invoice can fall due by.
	created, err = svc.Invoices().Create(ctx, map[string]any{"customer_id": "cust-own", "items": line, "payment_terms": "immediate"})
	if err != nil || created["payment_terms"] != "immediate" {
		t.Fatalf("given terms: terms = %v, %v", created["payment_terms"], err)
	}
	if _, err := svc.Invoices().Create(ctx, map[string]any{"customer_id": "customer-1", "items": line, "payment_terms": "whenever"}); err == nil ||
		!strings.Contains(err.Error(), "payment_terms") {
		t.Fatalf("unknown terms: err = %v", err)
	}
}

func TestCreditNoteWindow(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	repo := svc.Repo()
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	if _, err := repo.Create(ctx, "Invoice", map[string]any{"id": "inv-old", "tenant_id": "tenant-1", "company_id": "company-1", "invoice_date": "2026-08-01"}); err != nil {
		t.Fatal(err)
	}
	note := map[string]any{"credited_invoice_id": "inv-old"}
	if err := svc.checkCreditNoteWindow(ctx, "company-1", note, now); err != nil {
		t.Fatalf("no window by default: %v", err)
	}
	if _, err := repo.Create(ctx, "SystemSetting", map[string]any{"tenant_id": "tenant-1", "company_id": "company-1", "category": "sales", "setting_key": "credit_note_window_days", "setting_value": `30`}); err != nil {
		t.Fatal(err)
	}
	if err := svc.checkCreditNoteWindow(ctx, "company-1", note, now); err == nil {
		t.Fatal("a credit note for a 70-day-old invoice passed a 30-day window")
	}
	if err := svc.checkCreditNoteWindow(ctx, "company-1", note, time.Date(2026, 8, 20, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("within the window: %v", err)
	}
	// Supplier bills are not touched.
	bill := map[string]any{"invoice_type": "purchase"}
	if err := svc.applySalesInvoiceTerms(ctx, bill, invoicekind.Purchase); err != nil || bill["payment_terms"] != nil {
		t.Fatalf("bill: %v %v", bill, err)
	}
}

func TestCreditNoteWindowAlsoAppliesAtIssue(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	if _, err := svc.Repo().Create(ctx, "Invoice", map[string]any{
		"id": "original", "tenant_id": "tenant-1", "company_id": "company-1", "invoice_date": "2026-10-20",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Repo().Create(ctx, "SystemSetting", map[string]any{
		"id": "credit-window", "tenant_id": "tenant-1", "company_id": "company-1", "category": "sales",
		"setting_key": "credit_note_window_days", "setting_value": `30`,
	}); err != nil {
		t.Fatal(err)
	}
	note := map[string]any{"credited_invoice_id": "original", "invoice_type": "credit_note", "invoice_number": "CN-1", "total": 5.0,
		"items": []map[string]any{{"description": "Correction", "quantity": 1.0, "unit_price": 5.0}}}
	if err := svc.checkCreditNoteWindow(ctx, "company-1", note, time.Date(2026, 11, 19, 23, 59, 0, 0, time.UTC)); err != nil {
		t.Fatalf("last calendar day of window: %v", err)
	}
	svc.deps.Clock = pluginkit.FixedClock{Fixed: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)}
	if err := svc.issueInvoice(ctx, note, invoicekind.SalesCredit); err == nil || !strings.Contains(err.Error(), "30 days") {
		t.Fatalf("issuing an expired draft credit note: %v", err)
	}
}

func TestForeignInvoiceCreditCheckUsesBaseCurrency(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	repo := svc.Repo()
	if _, err := repo.Create(ctx, "Customer", map[string]any{
		"id": "cust-fx", "tenant_id": "tenant-1", "company_id": "company-1", "credit_limit": 100.0, "account_balance": 80.0,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Create(ctx, "SystemSetting", map[string]any{
		"id": "credit-check", "tenant_id": "tenant-1", "company_id": "company-1", "category": "sales",
		"setting_key": "credit_check_invoices", "setting_value": `true`,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Create(ctx, "ExchangeRate", map[string]any{
		"id": "rate-eur", "tenant_id": "tenant-1", "company_id": "company-1", "from_currency": "EUR",
		"to_currency": "USD", "rate": 1.2, "effective_date": "2026-11-30",
	}); err != nil {
		t.Fatal(err)
	}
	svc.financeRepo = &stubFinanceRepo{entityRepo: repo}
	invoice := map[string]any{"invoice_type": "sales", "customer_id": "cust-fx", "currency": "EUR", "invoice_date": "2026-12-01", "total": 18.0}
	if err := svc.checkSalesInvoiceCredit(ctx, invoice, invoicekind.Sales); err == nil || !strings.Contains(err.Error(), "needs a supervisor") {
		t.Fatalf("invoice for EUR 18 would put the account over USD 100: %v", err)
	}
}

// Direct invoices skipped the credit limit; with the check on they follow the
// company's credit limit action.
func TestDirectSalesInvoiceCreditCheck(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	repo := svc.Repo()
	if _, err := repo.Create(ctx, "Customer", map[string]any{"id": "cust-cr", "tenant_id": "tenant-1", "company_id": "company-1", "full_name": "Ada", "credit_limit": 100.0, "account_balance": 80.0}); err != nil {
		t.Fatal(err)
	}
	over := map[string]any{"invoice_type": "sales", "customer_id": "cust-cr", "total": 50.0}
	within := map[string]any{"invoice_type": "sales", "customer_id": "cust-cr", "total": 20.0}
	fromOrder := map[string]any{"invoice_type": "sales", "customer_id": "cust-cr", "total": 50.0, "sales_order_id": "so-1"}
	if err := svc.checkSalesInvoiceCredit(ctx, over, invoicekind.Sales); err != nil {
		t.Fatalf("check off by default: %v", err)
	}
	// The balance refresh after the save enforces the limit exactly when
	// this policy refuses: it used to refuse every over-limit invoice.
	row := map[string]any{"invoice_type": "sales", "customer_id": "cust-cr", "company_id": "company-1"}
	if svc.invoiceCreditLimitEnforced(ctx, row) {
		t.Fatal("check off: the refresh must not enforce the limit")
	}
	setting := func(id, key, value string) {
		if _, err := repo.Create(ctx, "SystemSetting", map[string]any{"id": id, "tenant_id": "tenant-1", "company_id": "company-1", "category": "sales", "setting_key": key, "setting_value": value}); err != nil {
			t.Fatal(err)
		}
	}
	setting("s-cc", "credit_check_invoices", "true")
	clerk := tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1", UserID: "u2", Role: "sales_rep"})
	super := tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1", UserID: "u3", Role: "supervisor"})
	if err := svc.checkSalesInvoiceCredit(clerk, over, invoicekind.Sales); err == nil || !strings.Contains(err.Error(), "needs a supervisor") {
		t.Fatalf("approval, sales rep: err = %v", err)
	}
	if err := svc.checkSalesInvoiceCredit(super, over, invoicekind.Sales); err != nil {
		t.Fatalf("approval, supervisor: %v", err)
	}
	if !svc.invoiceCreditLimitEnforced(clerk, row) || svc.invoiceCreditLimitEnforced(super, row) {
		t.Fatal("approval: enforced for a sales rep, not for the supervisor who may issue it")
	}
	if svc.invoiceCreditLimitEnforced(clerk, map[string]any{"invoice_type": "sales", "customer_id": "cust-cr", "company_id": "company-1", "sales_order_id": "so-1"}) {
		t.Fatal("an order's invoice was checked at confirmation")
	}
	if err := svc.checkSalesInvoiceCredit(clerk, within, invoicekind.Sales); err != nil {
		t.Fatalf("within the limit: %v", err)
	}
	if err := svc.checkSalesInvoiceCredit(clerk, fromOrder, invoicekind.Sales); err != nil {
		t.Fatalf("an order's invoice was checked at confirmation: %v", err)
	}
	setting("s-ca", "credit_limit_action", `"block"`)
	if err := svc.checkSalesInvoiceCredit(super, over, invoicekind.Sales); err == nil || !strings.Contains(err.Error(), "cannot be issued") {
		t.Fatalf("block, supervisor: err = %v", err)
	}
	if !svc.invoiceCreditLimitEnforced(super, row) {
		t.Fatal("block: enforced for everyone")
	}
}

// companyRules are rules the company published itself, by key. asked keeps
// what each of them was asked.
type companyRules struct {
	answers map[string]func(in map[string]any) map[string]any
	texts   []string
	asked   map[string][]map[string]any
}

func useCompanyRules(t *testing.T, answers map[string]func(in map[string]any) map[string]any, texts ...string) *companyRules {
	t.Helper()
	rules := &companyRules{answers: answers, texts: texts, asked: map[string][]map[string]any{}}
	runner.Register(rules)
	t.Cleanup(func() { runner.Register(nil) })
	return rules
}

func (r *companyRules) Execute(_ context.Context, key string, in map[string]any, _ string) (*runner.Result, error) {
	answer := r.answers[key]
	if answer == nil {
		return &runner.Result{}, nil
	}
	r.asked[key] = append(r.asked[key], maps.Clone(in))
	return &runner.Result{Output: answer(in), Trace: map[string]any{"source": "company", "revision": 3}}, nil
}
func (r *companyRules) HasTables(_ context.Context, key string) (bool, error) {
	return r.answers[key] != nil, nil
}
func (r *companyRules) IsPublished(_ context.Context, key string) (bool, error) {
	return r.answers[key] != nil, nil
}
func (r *companyRules) Own(_ context.Context, key string) (bool, error) {
	return r.answers[key] != nil, nil
}
func (r *companyRules) OwnTexts(context.Context, string) ([]string, error) { return r.texts, nil }

// The company's finance.payment_terms rule decides the terms of a customer
// without any, and the invoice stores that it did; a customer's own terms win.
func TestDirectSalesInvoiceTermsFromTheCompanyRule(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	useCompanyRules(t, map[string]func(map[string]any) map[string]any{
		"finance.payment_terms": func(map[string]any) map[string]any {
			return map[string]any{"due_days": 15.0, "payment_terms_label": "Net 15"}
		},
	})
	line := []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 10}}

	created, err := svc.Invoices().Create(ctx, map[string]any{"customer_id": "customer-1", "items": line})
	if err != nil {
		t.Fatal(err)
	}
	if created["payment_terms"] != "net_15" {
		t.Fatalf("terms = %v, want the rule's net_15", created["payment_terms"])
	}
	want := []logicinvoke.Decision{{Key: "finance.payment_terms", Source: "company", Revision: 3, Outcome: "applied"}}
	if got := logicinvoke.DecisionsFromPayload(created["raw_payload"]); !reflect.DeepEqual(got, want) {
		t.Fatalf("decisions = %+v, want %+v", got, want)
	}

	if _, err := svc.Repo().Create(ctx, "Customer", map[string]any{"id": "cust-own", "tenant_id": "tenant-1", "company_id": "company-1", "payment_terms": "net_60"}); err != nil {
		t.Fatal(err)
	}
	created, err = svc.Invoices().Create(ctx, map[string]any{"customer_id": "cust-own", "items": line})
	if err != nil || created["payment_terms"] != "net_60" {
		t.Fatalf("customer terms: terms = %v, %v", created["payment_terms"], err)
	}
	if got := logicinvoke.DecisionsFromPayload(created["raw_payload"]); got != nil {
		t.Fatalf("decisions = %+v, want none when the customer's own terms apply", got)
	}
}

// goldTerms gives gold customers "End of season" in 45 days, invoices over
// 1000 in euros 10 days, and everyone else Net 30.
func goldTerms(in map[string]any) map[string]any {
	switch {
	case in["customer_tier"] == "gold":
		return map[string]any{"due_days": 45.0, "payment_terms_label": "End of season"}
	case in["currency"] == "EUR" && in["invoice_total"].(float64) > 1000:
		return map[string]any{"due_days": 10.0, "payment_terms_label": ""}
	}
	return map[string]any{"due_days": 30.0, "payment_terms_label": "Net 30"}
}

func seedGoldCustomer(t *testing.T, svc *DefaultService, ctx context.Context) {
	t.Helper()
	if _, err := svc.Repo().Create(ctx, "Customer", map[string]any{
		"id": "cust-gold", "tenant_id": "tenant-1", "company_id": "company-1", "loyalty_tier": "Gold",
	}); err != nil {
		t.Fatal(err)
	}
}

// The rule reads the customer's tier, the invoice's currency and its total in
// the company's. The label it answers is what the invoice says, and its days
// are when the invoice falls due.
func TestSalesInvoiceTermsFollowTheTierCurrencyAndLabel(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	repo := svc.Repo()
	svc.financeRepo = &stubFinanceRepo{entityRepo: repo}
	rules := useCompanyRules(t, map[string]func(map[string]any) map[string]any{"finance.payment_terms": goldTerms}, "End of season", "Net 30")
	seedGoldCustomer(t, svc, ctx)
	line := func(price float64) []any {
		return []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": price}}
	}

	gold, err := svc.Invoices().Create(ctx, map[string]any{"customer_id": "cust-gold", "items": line(100)})
	if err != nil {
		t.Fatal(err)
	}
	if gold["payment_terms"] != "End of season" {
		t.Fatalf("terms = %v, want the rule's label", gold["payment_terms"])
	}
	in := rules.asked["finance.payment_terms"][0]
	if in["customer_id"] != "cust-gold" || in["customer_tier"] != "gold" || in["currency"] != "USD" || in["invoice_total"] != 114.0 || in["amount"] != 114.0 {
		t.Fatalf("asked with %+v", in)
	}
	gold["invoice_date"], gold["invoice_number"] = "2026-09-01", "INV-1"
	if err := setInvoiceDates(gold, time.Now()); err != nil {
		t.Fatal(err)
	}
	if due := gold["due_at"].(time.Time).Format(time.DateOnly); due != "2026-10-16" {
		t.Fatalf("due %s, want 45 days after the invoice", due)
	}

	// A copy brings the label along: the rule answers for it as well. Terms the
	// rule does not say are refused as before.
	copied, err := svc.Invoices().Create(ctx, map[string]any{"customer_id": "customer-1", "items": line(100), "payment_terms": "End of season"})
	if err != nil || copied["payment_terms"] != "net_30" {
		t.Fatalf("copied label: terms = %v, %v", copied["payment_terms"], err)
	}
	if _, err := svc.Invoices().Create(ctx, map[string]any{"customer_id": "customer-1", "items": line(100), "payment_terms": "whenever"}); err == nil {
		t.Fatal("terms nobody knows were taken")
	}

	// Without an exchange rate the total is no number the rule can weigh.
	euros := map[string]any{"customer_id": "customer-1", "items": line(1000), "currency": "EUR"}
	unrated, err := svc.Invoices().Create(ctx, maps.Clone(euros))
	if err != nil || unrated["payment_terms"] != "net_30" || logicinvoke.DecisionsFromPayload(unrated["raw_payload"]) != nil {
		t.Fatalf("no rate: terms = %v, %v, decided by %v", unrated["payment_terms"], err, logicinvoke.DecisionsFromPayload(unrated["raw_payload"]))
	}
	if _, err := repo.Create(ctx, "ExchangeRate", map[string]any{
		"id": "rate-eur", "tenant_id": "tenant-1", "company_id": "company-1", "from_currency": "EUR",
		"to_currency": "USD", "rate": 1.2, "effective_date": time.Now().AddDate(0, 0, -1).Format(time.DateOnly),
	}); err != nil {
		t.Fatal(err)
	}
	rated, err := svc.Invoices().Create(ctx, maps.Clone(euros))
	if err != nil || rated["payment_terms"] != "net_10" {
		t.Fatalf("euros: terms = %v, %v", rated["payment_terms"], err)
	}
	asked := rules.asked["finance.payment_terms"]
	if in := asked[len(asked)-1]; in["currency"] != "EUR" || in["invoice_total"] != 1368.0 {
		t.Fatalf("asked with %+v, want the total in dollars", in)
	}
}

// Nobody chose these terms, so they follow the draft until it is issued. Terms
// somebody chose stay.
func TestDraftInvoiceTermsFollowTheRuleUntilSomebodyChooses(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	useCompanyRules(t, map[string]func(map[string]any) map[string]any{"finance.payment_terms": goldTerms}, "End of season")
	seedGoldCustomer(t, svc, ctx)
	created, err := svc.Invoices().Create(ctx, map[string]any{
		"customer_id": "customer-1", "items": []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 10}},
	})
	if err != nil || created["payment_terms"] != "net_30" {
		t.Fatalf("created with %v, %v", created["payment_terms"], err)
	}
	id := created["id"].(string)
	update := func(patch map[string]any) map[string]any {
		t.Helper()
		row, err := svc.Invoices().Update(ctx, id, patch)
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	row := update(map[string]any{"customer_id": "cust-gold"})
	if days, err := invoiceTermDays(row); row["payment_terms"] != "End of season" || days != 45 || err != nil {
		t.Fatalf("another customer: terms = %v, %d days, %v", row["payment_terms"], days, err)
	}
	row = update(map[string]any{"payment_terms": "net_7"})
	if days, err := invoiceTermDays(row); days != 7 || err != nil {
		t.Fatalf("chosen terms fall due in %d days, %v", days, err)
	}
	if row = update(map[string]any{"discount": 1}); row["payment_terms"] != "net_7" {
		t.Fatalf("terms somebody chose became %v", row["payment_terms"])
	}
	if row = update(map[string]any{"payment_terms": nil, "discount": 2}); row["payment_terms"] != "End of season" {
		t.Fatalf("cleared terms became %v, want the rule's", row["payment_terms"])
	}
}

// A sales order that names no terms hands its invoice those of Settings. Nobody
// chose them, so a rule of the company's own answers for the invoice.
func TestOrderInvoiceTermsFollowTheRuleUnlessSomebodyChose(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	seedGoldCustomer(t, svc, ctx)
	for id, terms := range map[string]any{"so-open": nil, "so-agreed": "net_30"} {
		if _, err := svc.Repo().Create(ctx, "SalesOrder", map[string]any{
			"id": id, "tenant_id": "tenant-1", "company_id": "company-1", "payment_terms": terms,
		}); err != nil {
			t.Fatal(err)
		}
	}
	terms := func(order, given string) any {
		t.Helper()
		invoice := map[string]any{"customer_id": "cust-gold", "sales_order_id": order, "payment_terms": given, "total": 10.0}
		if err := svc.applySalesInvoiceTerms(ctx, invoice, invoicekind.Sales); err != nil {
			t.Fatal(err)
		}
		return invoice["payment_terms"]
	}
	if got := terms("so-open", "net_30"); got != "net_30" {
		t.Errorf("without a rule: %v", got)
	}
	useCompanyRules(t, map[string]func(map[string]any) map[string]any{"finance.payment_terms": goldTerms}, "End of season")
	for _, tc := range []struct{ name, order, given, want string }{
		{"the order names none", "so-open", "net_30", "End of season"},
		{"the order names them", "so-agreed", "net_30", "net_30"},
		{"chosen on the invoice", "so-open", "net_7", "net_7"},
		{"no order", "", "net_30", "net_30"},
	} {
		if got := terms(tc.order, tc.given); got != tc.want {
			t.Errorf("%s: %v, want %s", tc.name, got, tc.want)
		}
	}
}

// The platform's example answers for a company without a rule of its own: its
// label is not taken, and a draft keeps the terms it was created with.
func TestInvoiceTermsWithoutARuleOfTheCompanys(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	runner.Register(platformTerms{})
	t.Cleanup(func() { runner.Register(nil) })
	seedGoldCustomer(t, svc, ctx)
	created, err := svc.Invoices().Create(ctx, map[string]any{
		"customer_id": "customer-1", "items": []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 10}},
	})
	if err != nil || created["payment_terms"] != "net_30" || created["raw_payload"] != nil {
		t.Fatalf("terms = %v, payload %v, %v", created["payment_terms"], created["raw_payload"], err)
	}
	row, err := svc.Invoices().Update(ctx, created["id"].(string), map[string]any{"customer_id": "cust-gold"})
	if err != nil || row["payment_terms"] != "net_30" || row["raw_payload"] != nil {
		t.Fatalf("after another customer: terms = %v, payload %v, %v", row["payment_terms"], row["raw_payload"], err)
	}
}

// platformTerms answers goldTerms as the platform's example.
type platformTerms struct{}

func (platformTerms) Execute(_ context.Context, key string, in map[string]any, _ string) (*runner.Result, error) {
	if key != "finance.payment_terms" {
		return &runner.Result{}, nil
	}
	return &runner.Result{Output: goldTerms(in), Trace: map[string]any{"source": "platform"}}, nil
}
func (platformTerms) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (platformTerms) IsPublished(context.Context, string) (bool, error) { return true, nil }
