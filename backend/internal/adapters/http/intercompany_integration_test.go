//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	authcapabilities "github.com/LinearBits/linear-erp/internal/modules/auth/capabilities"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// sisterBooks are two companies of one workspace that know each other, and a
// person who keeps the books of both.
type sisterBooks struct {
	ours, theirs       *financeBooks
	customer, supplier string // theirs as our customer; ours as their supplier
	userID, theirName  string
	usCtx, themCtx     context.Context
}

func (s *sisterBooks) user(t *testing.T, name string, roles map[*financeBooks]string) string {
	t.Helper()
	b := s.ours
	id := uuid.NewString()
	b.exec(b.ctx, `INSERT INTO workspace_members (id, tenant_id, email, password_hash, full_name, status) VALUES ($1, $2, $3, 'x', $4, 'active')`,
		id, b.tenantID, id+"@example.test", name)
	for books, role := range roles {
		b.exec(b.ctx, `INSERT INTO user_roles (id, member_id, tenant_id, company_id, role_type, warehouse_ids, is_active, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, '{}', true, NOW(), NOW())`, uuid.NewString(), id, b.tenantID, books.companyID, role)
	}
	return id
}

func (b *financeBooks) as(userID, role string) context.Context {
	return tenant.WithScope(b.ctx, tenant.Scope{TenantID: b.tenantID, CompanyID: b.companyID, UserID: userID, Role: role})
}

func newSisterBooks(t *testing.T, currency string) *sisterBooks {
	t.Helper()
	auth := &lateAuthPort{permissiveIntegrationAuthPort{}}
	b := newFinanceBooks(t, auth)
	s := &sisterBooks{ours: b, theirs: b.company("Sister Trading", currency, b.tenantID), theirName: "Sister Trading"}
	s.userID = s.user(t, "Group Accountant", map[*financeBooks]string{s.ours: "accountant", s.theirs: "accountant"})
	auth.AuthorizationPort = authcapabilities.NewAuthorizationPort(b.crud, authcapabilities.NewAuthcorePermissionEngine())
	b.deps.Registry.Register(plugincaps.CapCompanyActing, authcapabilities.NewCompanyActingPort(b.crud))
	s.customer = s.ours.create("Customer", map[string]any{"full_name": "Sister as customer"})
	s.supplier = s.theirs.create("Vendor", map[string]any{"name": "Us as supplier"})
	s.usCtx, s.themCtx = s.ours.as(s.userID, "accountant"), s.theirs.as(s.userID, "accountant")
	s.ok(t, s.usCtx, "setSisterCompany", map[string]any{"company_id": s.theirs.companyID, "customer_id": s.customer})
	s.ok(t, s.themCtx, "setSisterCompany", map[string]any{"company_id": s.ours.companyID, "supplier_id": s.supplier})
	return s
}

func (s *sisterBooks) ok(t *testing.T, ctx context.Context, name string, payload map[string]any) map[string]any {
	t.Helper()
	out, err := s.ours.call(ctx, name, payload)
	require.NoError(t, err, name)
	return out
}

func (s *sisterBooks) refused(t *testing.T, ctx context.Context, name string, payload map[string]any, status int, words string) {
	t.Helper()
	_, err := s.ours.call(ctx, name, payload)
	require.Error(t, err, name)
	require.Equal(t, status, apperr.HTTPStatus(err), "%s: %v", name, err)
	require.Contains(t, err.Error(), words)
}

func (s *sisterBooks) unbalanced() int {
	return s.ours.count(`SELECT COUNT(*) FROM (SELECT journal_id FROM transaction_ledgers WHERE tenant_id = $1
		GROUP BY journal_id HAVING SUM(debit) <> SUM(credit)) x`, s.ours.tenantID)
}

func atOnce(n int, fn func() error) []error {
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = fn()
		}()
	}
	wg.Wait()
	return errs
}

func (s *sisterBooks) statements(t *testing.T, from, to string) (map[string]any, map[string]map[string]any) {
	t.Helper()
	report := s.ok(t, s.usCtx, "getConsolidatedStatements", map[string]any{"company_ids": []string{}, "date_from": from, "date_to": to})
	require.Empty(t, report["missing_rates"])
	lines := map[string]map[string]any{}
	var taken float64
	for _, raw := range report["trial_balance"].([]any) {
		line := raw.(map[string]any)
		key := line["code"].(string)
		if key == "" {
			key = line["name"].(string)
		}
		lines[key] = line
		taken += line["elimination"].(float64)
	}
	require.InDelta(t, 0, taken, 0.005, "what is taken out adds up to nothing")
	require.InDelta(t, amount(report, "total_debit"), amount(report, "total_credit"), 0.0001)
	return report, lines
}

func object(raw any) map[string]any { return raw.(map[string]any) }

// An invoice to a sister company becomes its draft bill once, whoever asks and
// however often; issued there, the statements of both take the pair out.
func TestSisterInvoiceIsDraftedAsTheOtherCompanysBill(t *testing.T) {
	s := newSisterBooks(t, "USD")
	invoice := s.ours.issue("2025-01-10", 1000, map[string]any{"customer_id": s.customer, "due_at": "2025-02-09"})
	number := s.ours.get("Invoice", invoice)["invoice_number"].(string)

	about := s.ok(t, s.usCtx, "getSisterDocument", map[string]any{"invoice_id": invoice})
	require.Equal(t, []any{true, true, "no_bill", true, s.theirName}, []any{about["sister"], about["known"], about["state"], about["can_draft"], about["name"]})

	bills := make([]string, 4)
	var next int
	var mu sync.Mutex
	for _, err := range atOnce(len(bills), func() error {
		out, err := s.ours.call(s.usCtx, "draftSisterBill", map[string]any{"invoice_id": invoice})
		if err == nil {
			mu.Lock()
			bills[next] = object(out["bill"])["id"].(string)
			next++
			mu.Unlock()
		}
		return err
	}) {
		require.NoError(t, err)
	}
	for _, id := range bills {
		require.Equal(t, bills[0], id)
	}
	again := s.ok(t, s.themCtx, "draftSisterBill", map[string]any{"invoice_id": invoice, "company_id": s.ours.companyID})
	require.Equal(t, []any{true, false, bills[0]}, []any{again["already_there"], again["differs"], object(again["bill"])["id"]}, "asked from the other company")
	require.Equal(t, 1, s.ours.count(`SELECT COUNT(*) FROM invoices WHERE tenant_id = $1 AND company_id = $2`, s.ours.tenantID, s.theirs.companyID))

	bill := s.theirs.get("Invoice", bills[0])
	require.Equal(t, []any{"draft", "purchase", number, s.supplier, "2025-01-10"},
		[]any{bill["status"], bill["invoice_type"], bill["supplier_invoice_ref"], bill["supplier_id"], fmt.Sprint(bill["invoice_date"])[:10]})
	require.InDelta(t, 1140, amount(bill, "total"), 0.001)
	require.InDelta(t, 140, amount(bill, "tax"), 0.001)

	report, lines := s.statements(t, "2025-01-01", "2025-12-31")
	require.InDelta(t, 1140, lines["1100"]["total"].(float64), 0.001, "a draft is in nobody's books")
	require.Len(t, report["mismatches"], 2, "%v", report["mismatches"])
	require.Len(t, s.ok(t, s.usCtx, "getSisterDocuments", nil)["rows"], 1)

	_, err := s.theirs.fin.Invoices().Update(s.themCtx, bills[0], map[string]any{"status": "sent"})
	require.NoError(t, err)
	report, lines = s.statements(t, "2025-01-01", "2025-12-31")
	require.Empty(t, report["mismatches"])
	require.InDelta(t, 0, lines["1100"]["total"].(float64), 0.001)
	require.InDelta(t, 0, lines["2000"]["total"].(float64), 0.001)
	require.InDelta(t, 0, statementFigure(t, report["total_profit_loss"], "total_revenue"), 0.001)
	require.InDelta(t, 0, statementFigure(t, report["total_profit_loss"], "net_profit"), 0.001)
	require.InDelta(t, -1000, statementFigure(t, report["elimination_profit_loss"], "total_revenue"), 0.001)
	require.Empty(t, s.ok(t, s.usCtx, "getSisterDocuments", nil)["rows"])
	matched := s.ok(t, s.themCtx, "getSisterDocument", map[string]any{"invoice_id": bills[0]})
	require.Equal(t, []any{"matched", number}, []any{matched["state"], object(matched["other"])["number"]})

	// A credit note comes off the bill made from the invoice it credits.
	note, err := s.ours.fin.Invoices().Create(s.usCtx, map[string]any{
		"invoice_type": "credit_note", "customer_id": s.customer, "credited_invoice_id": invoice, "status": "sent", "invoice_date": "2025-01-20",
		"items": []any{map[string]any{"description": "Service", "quantity": 1, "unit_price": 200, "credited_invoice_line": 0}},
	})
	require.NoError(t, err)
	credit := object(s.ok(t, s.usCtx, "draftSisterBill", map[string]any{"invoice_id": note["id"]})["bill"])
	require.Equal(t, []any{"draft", "purchase_credit_note"}, []any{credit["status"], credit["type"]})
	require.InDelta(t, 228, credit["total"].(float64), 0.001)
	_, err = s.theirs.fin.Invoices().Update(s.themCtx, credit["id"].(string), map[string]any{"status": "sent"})
	require.NoError(t, err)
	report, lines = s.statements(t, "2025-01-01", "2025-12-31")
	require.Empty(t, report["mismatches"])
	require.InDelta(t, 0, lines["1100"]["total"].(float64), 0.001)
	require.InDelta(t, 912, lines["1100"]["amounts"].([]any)[0].(float64), 0.001)

	// Cancelled there, it is listed, and the invoice can be billed anew.
	second := s.ours.issue("2025-01-25", 50, map[string]any{"customer_id": s.customer})
	first := object(s.ok(t, s.usCtx, "draftSisterBill", map[string]any{"invoice_id": second})["bill"])["id"].(string)
	_, err = s.theirs.fin.Invoices().Update(s.themCtx, first, map[string]any{"status": "cancelled"})
	require.NoError(t, err)
	rows := s.ok(t, s.usCtx, "getSisterDocuments", nil)["rows"].([]any)
	require.Len(t, rows, 1)
	require.Equal(t, "cancelled", object(rows[0])["state"])
	require.NotEqual(t, first, object(s.ok(t, s.usCtx, "draftSisterBill", map[string]any{"invoice_id": second})["bill"])["id"])
}

// A bill the other company typed in is linked by the invoice's number, and
// told apart when it says another amount.
func TestSisterInvoiceFindsTheBillThatIsThere(t *testing.T) {
	s := newSisterBooks(t, "USD")
	invoice := s.ours.issue("2025-01-10", 1000, map[string]any{"customer_id": s.customer})
	number := s.ours.get("Invoice", invoice)["invoice_number"].(string)
	typed := s.theirs.issue("2025-01-11", 900, map[string]any{"invoice_type": "purchase", "supplier_id": s.supplier, "supplier_invoice_ref": strings.ToLower(number)})
	rows := s.ok(t, s.themCtx, "getSisterDocuments", nil)["rows"].([]any)
	require.Len(t, rows, 2, "no bill is known for the invoice, and no invoice for the bill")

	out := s.ok(t, s.usCtx, "draftSisterBill", map[string]any{"invoice_id": invoice})
	require.Equal(t, []any{true, true, typed}, []any{out["already_there"], out["differs"], object(out["bill"])["id"]})
	report, lines := s.statements(t, "2025-01-01", "2025-12-31")
	require.InDelta(t, 100, lines["4000"]["total"].(float64)*-1, 0.001, "900 of the 1,000 is in both companies' books")
	require.InDelta(t, 240, lines["1100"]["total"].(float64), 0.001)
	kinds := map[string]float64{}
	for _, raw := range report["mismatches"].([]any) {
		kinds[object(raw)["kind"].(string)] = object(raw)["difference"].(float64)
	}
	require.Equal(t, map[string]float64{"invoices": 240, "sales": 100}, kinds)
}

// A sister invoice is settled like any other: the money that left one and came
// in at the other matches as well. A bill booked to the balance sheet still
// answers for the sale, so the group's profit stays the sum of the companies'.
func TestSisterInvoiceSettledByOrdinaryPayments(t *testing.T) {
	s := newSisterBooks(t, "USD")
	invoice := s.ours.issue("2025-01-10", 1000, map[string]any{"customer_id": s.customer})
	number := s.ours.get("Invoice", invoice)["invoice_number"].(string)
	made, err := s.theirs.fin.Invoices().Create(s.themCtx, map[string]any{
		"invoice_type": "purchase", "supplier_id": s.supplier, "supplier_invoice_ref": number, "status": "sent", "invoice_date": "2025-01-10",
		"items": []any{map[string]any{"description": "Service", "quantity": 1, "unit_price": 1000, "tax_rate": 14, "account_id": s.theirs.account("1300")}},
	})
	require.NoError(t, err)
	bill := made["id"].(string)
	out := s.ok(t, s.usCtx, "draftSisterBill", map[string]any{"invoice_id": invoice})
	require.Equal(t, []any{true, false}, []any{out["already_there"], out["differs"]})
	report, lines := s.statements(t, "2025-01-01", "2025-12-31")
	require.Empty(t, report["mismatches"])
	require.InDelta(t, 1000, lines["1300"]["total"].(float64), 0.001)
	require.InDelta(t, -1000, lines["5000"]["total"].(float64), 0.001)
	require.InDelta(t, 1000, statementFigure(t, report["total_profit_loss"], "net_profit"), 0.001)

	s.ours.mustPay(map[string]any{"payment_type": "receipt", "reference_type": "invoice", "reference_id": invoice, "amount": 640, "status": "completed", "paid_at": "2025-01-20"})
	report, _ = s.statements(t, "2025-01-01", "2025-12-31")
	require.Len(t, report["mismatches"], 1)
	gap := object(report["mismatches"].([]any)[0])
	require.Equal(t, []any{"invoices", s.ours.companyID, 500.0, 1140.0, -640.0}, []any{gap["kind"], gap["company_id"], gap["amount"], gap["other_amount"], gap["difference"]})
	paid := s.theirs.mustPay(map[string]any{"payment_type": "disbursement", "reference_type": "invoice", "reference_id": bill, "amount": 640, "status": "completed", "paid_at": "2025-01-20"})
	report, lines = s.statements(t, "2025-01-01", "2025-12-31")
	require.Empty(t, report["mismatches"])
	require.InDelta(t, -500, lines["1100"]["elimination"].(float64), 0.001)
	require.InDelta(t, 0, lines["2000"]["total"].(float64), 0.001)

	_, err = s.ours.call(s.themCtx, "voidPaymentAccounting", map[string]any{"payment_id": paid["id"], "reason": "bounced"})
	require.NoError(t, err)
	report, _ = s.statements(t, "2025-01-01", "2030-12-31")
	require.Len(t, report["mismatches"], 1, "a payment taken back is owed again")
}

// One company pays for the other in both sets of books, is paid back, and
// either can take it back; what does not go through in one goes in neither.
func TestSisterPaymentBooksBothCompanies(t *testing.T) {
	s := newSisterBooks(t, "EUR")
	s.ours.create("ExchangeRate", map[string]any{"from_currency": "EUR", "to_currency": "USD", "rate": 1.2, "effective_date": "2025-01-01"})
	s.theirs.create("ExchangeRate", map[string]any{"from_currency": "USD", "to_currency": "EUR", "rate": 0.8, "effective_date": "2025-01-01"})
	landlord := s.theirs.create("Vendor", map[string]any{"name": "Secret Landlord"})
	bill := s.theirs.issue("2025-01-05", 500, map[string]any{"invoice_type": "purchase", "supplier_id": landlord})

	choices := s.ok(t, s.usCtx, "getSisterPaymentChoices", map[string]any{"company_id": s.theirs.companyID})
	require.Len(t, choices["bills"], 1)
	require.Equal(t, "Secret Landlord", object(choices["bills"].([]any)[0])["supplier"])

	pay := map[string]any{"company_id": s.theirs.companyID, "kind": "bill", "bill_id": bill, "account_id": s.ours.account("1010"), "amount": 200,
		"date": "2025-01-15", "reference": "WIRE-7", "idempotency_key": "bill-1"}
	for _, err := range atOnce(4, func() error { _, err := s.ours.call(s.usCtx, "recordSisterPayment", pay); return err }) {
		require.NoError(t, err)
	}
	require.Equal(t, 1, s.ours.count(`SELECT COUNT(*) FROM intercompany_payments WHERE tenant_id = $1`, s.ours.tenantID), "one payment, asked for four times at once")
	require.Equal(t, 1, s.ours.count(`SELECT COUNT(*) FROM payments WHERE tenant_id = $1`, s.ours.tenantID))
	changed := map[string]any{}
	for k, v := range pay {
		changed[k] = v
	}
	changed["amount"] = 201
	s.refused(t, s.usCtx, "recordSisterPayment", changed, http.StatusConflict, "different payment")

	require.InDelta(t, 240, s.ours.balance("1180", ""), 0.001, "200 euros at 1.2")
	require.InDelta(t, -240, s.ours.balance("1010", ""), 0.001)
	require.InDelta(t, -200, s.theirs.balance("2180", ""), 0.001)
	require.InDelta(t, -300, s.theirs.balance("2000", ""), 0.001)
	require.InDelta(t, 300, amount(s.theirs.get("Invoice", bill), "balance_due"), 0.001)
	over := map[string]any{"company_id": s.theirs.companyID, "kind": "bill", "bill_id": bill, "account_id": s.ours.account("1010"), "amount": 301, "idempotency_key": "bill-2"}
	s.refused(t, s.usCtx, "recordSisterPayment", over, http.StatusUnprocessableEntity, "left to pay")

	s.ok(t, s.usCtx, "recordSisterPayment", map[string]any{"company_id": s.theirs.companyID, "kind": "expense", "partner_account_id": s.theirs.account("6100"),
		"account_id": s.ours.account("1010"), "amount": 100, "date": "2025-01-16", "idempotency_key": "rent"})
	require.InDelta(t, 80, s.theirs.balance("6100", ""), 0.001, "100 dollars at 0.8")
	s.ok(t, s.usCtx, "recordSisterPayment", map[string]any{"company_id": s.theirs.companyID, "kind": "advance", "partner_account_id": s.theirs.account("1010"),
		"account_id": s.ours.account("1010"), "amount": 50, "date": "2025-01-16", "idempotency_key": "cash"})

	report, lines := s.statements(t, "2025-01-01", "2025-01-31")
	require.Empty(t, report["mismatches"])
	require.InDelta(t, 0, lines["1180"]["total"].(float64), 0.001)
	require.InDelta(t, 0, lines["2180"]["total"].(float64), 0.001)
	rateLine := lines["Exchange difference on balances between companies"]
	require.InDelta(t, 390-320*1.2, rateLine["total"].(float64), 0.001, "the 150 dollars are 120 euros there and 144 dollars back here")

	// Paid back in dollars at the rate of the day, 0.9: the 0.1 is an exchange loss there.
	s.theirs.create("ExchangeRate", map[string]any{"from_currency": "USD", "to_currency": "EUR", "rate": 0.9, "effective_date": "2025-02-01"})
	back := map[string]any{"company_id": s.ours.companyID, "kind": "repayment", "partner_account_id": s.ours.account("1010"), "currency": "USD",
		"account_id": s.theirs.account("1010"), "amount": 60, "date": "2025-02-10", "idempotency_key": "back"}
	repaid := s.ok(t, s.themCtx, "recordSisterPayment", back)
	require.InDelta(t, 330, s.ours.balance("1180", ""), 0.001)
	require.InDelta(t, -272, s.theirs.balance("2180", ""), 0.001, "relieved at what it was booked at")
	require.InDelta(t, 40-54, s.theirs.balance("1010", ""), 0.001)
	require.InDelta(t, 6, s.theirs.balance("6950", ""), 0.001)
	back["amount"], back["idempotency_key"] = 91, "too much"
	s.refused(t, s.themCtx, "recordSisterPayment", back, http.StatusUnprocessableEntity, "Only USD 90.00 is owed")
	require.Zero(t, s.unbalanced())

	list := s.ok(t, s.themCtx, "getSisterPayments", nil)["items"].([]any)
	require.Len(t, list, 4)
	byKind := map[string]map[string]any{}
	for _, raw := range list {
		byKind[object(raw)["kind"].(string)] = object(raw)
	}
	require.Equal(t, []any{false, true, "Books Co"}, []any{byKind["bill"]["paid"], byKind["bill"]["can_void"], byKind["bill"]["name"]})
	require.Equal(t, true, byKind["repayment"]["paid"])

	// What was paid back since is taken back first; then both sides go.
	s.refused(t, s.usCtx, "voidSisterPayment", map[string]any{"payment_id": byKind["expense"]["id"], "reason": "wrong"}, http.StatusConflict, "Take the repayment back first")
	partnerPayment := ""
	require.NoError(t, s.ours.db.QueryRow(s.ours.ctx, `SELECT partner_payment_id FROM intercompany_payments WHERE id = $1`, byKind["bill"]["id"]).Scan(&partnerPayment))
	s.refused(t, s.themCtx, "voidPaymentAccounting", map[string]any{"payment_id": partnerPayment, "reason": "wrong"}, http.StatusConflict, "Between companies")
	for _, id := range []any{repaid["id"], byKind["expense"]["id"], byKind["advance"]["id"], byKind["bill"]["id"]} {
		voided := s.ok(t, s.themCtx, "voidSisterPayment", map[string]any{"payment_id": id, "reason": "wrong"})
		require.Equal(t, []any{"voided", false}, []any{voided["status"], voided["can_void"]})
		require.Equal(t, true, s.ok(t, s.usCtx, "voidSisterPayment", map[string]any{"payment_id": id, "reason": "again"})["already_recorded"])
	}
	for _, code := range []string{"1180", "1010"} {
		require.InDelta(t, 0, s.ours.balance(code, ""), 0.001, code)
	}
	for _, code := range []string{"2180", "1010", "6100"} {
		require.InDelta(t, 0, s.theirs.balance(code, ""), 0.001, code)
	}
	require.InDelta(t, 500, amount(s.theirs.get("Invoice", bill), "balance_due"), 0.001)
	require.Zero(t, s.unbalanced())

	// A period closed in one of the two refuses both.
	s.theirs.create("FiscalPeriod", map[string]any{"name": "January", "start_date": "2025-01-01", "end_date": "2025-01-31", "status": "locked"})
	pay["idempotency_key"] = "closed"
	_, err := s.ours.call(s.usCtx, "recordSisterPayment", pay)
	require.Error(t, err)
	require.InDelta(t, 0, s.ours.balance("1180", ""), 0.001)
	require.Equal(t, 4, s.ours.count(`SELECT COUNT(*) FROM intercompany_payments WHERE tenant_id = $1`, s.ours.tenantID))
}

// A payment another company makes does not go around either company's payment
// approvals.
func TestSisterPaymentKeepsToPaymentApprovals(t *testing.T) {
	s := newSisterBooks(t, "USD")
	s.theirs.create("ApprovalChain", map[string]any{
		"name": "Big payments", "record_type": "supplier_payment", "min_amount": 100, "is_active": true,
		"stages": []any{map[string]any{"name": "Owner", "approver": map[string]any{"type": "role", "role": "tenant_admin"}, "required_approvals": 1}},
	})
	pay := func(kind string, amount float64, key string) map[string]any {
		account := s.theirs.account("6100")
		if kind == "advance" {
			account = s.theirs.account("1010")
		}
		return map[string]any{"company_id": s.theirs.companyID, "kind": kind, "partner_account_id": account, "account_id": s.ours.account("1010"), "amount": amount, "idempotency_key": key}
	}
	s.refused(t, s.usCtx, "recordSisterPayment", pay("expense", 150, "a"), http.StatusUnprocessableEntity, "wait for approval in "+s.theirName)
	s.ok(t, s.usCtx, "recordSisterPayment", pay("expense", 99, "b"))
	s.ok(t, s.usCtx, "recordSisterPayment", pay("advance", 150, "c"))
}

// Someone without a role in the other company learns that a customer is
// another company of the workspace, and not which, nor anything in its books.
func TestSisterCompanyIsNotNamedToSomeoneWithoutARoleThere(t *testing.T) {
	s := newSisterBooks(t, "USD")
	invoice := s.ours.issue("2025-01-10", 1000, map[string]any{"customer_id": s.customer})
	bill := object(s.ok(t, s.usCtx, "draftSisterBill", map[string]any{"invoice_id": invoice})["bill"])["id"].(string)
	expense := s.theirs.account("6100")
	paid := s.ok(t, s.usCtx, "recordSisterPayment", map[string]any{"company_id": s.theirs.companyID, "kind": "expense", "partner_account_id": expense,
		"account_id": s.ours.account("1010"), "amount": 10, "idempotency_key": "x"})

	only := s.ours.as(s.user(t, "Our Accountant", map[*financeBooks]string{s.ours: "accountant"}), "accountant")
	secrets := []string{s.theirs.companyID, s.theirName, bill, expense, s.supplier}
	seen := func(name string, payload map[string]any) map[string]any {
		t.Helper()
		out := s.ok(t, only, name, payload)
		raw, err := json.Marshal(out)
		require.NoError(t, err)
		for _, secret := range secrets {
			require.NotContains(t, string(raw), secret, name)
		}
		return out
	}
	companies := seen("getSisterCompanies", nil)["companies"].([]any)
	require.Len(t, companies, 1)
	require.Equal(t, []any{false, s.customer}, []any{object(companies[0])["known"], object(companies[0])["customer_id"]})
	about := seen("getSisterDocument", map[string]any{"invoice_id": invoice})
	require.Equal(t, []any{true, false, false}, []any{about["sister"], about["known"], about["can_draft"]})
	require.EqualValues(t, 1, seen("getSisterDocuments", nil)["unreadable"])
	payment := object(seen("getSisterPayments", nil)["items"].([]any)[0])
	require.Equal(t, []any{false, false}, []any{payment["known"], payment["can_void"]})
	report := seen("getConsolidatedStatements", map[string]any{"company_ids": []string{}})
	require.EqualValues(t, 1, report["outside_links"], "it stays in the statements")

	for name, payload := range map[string]map[string]any{
		"draftSisterBill":         {"invoice_id": invoice},
		"setSisterCompany":        {"company_id": s.theirs.companyID, "customer_id": s.customer},
		"getSisterPaymentChoices": {"company_id": s.theirs.companyID},
		"recordSisterPayment": {"company_id": s.theirs.companyID, "kind": "advance", "partner_account_id": s.theirs.account("1010"),
			"account_id": s.ours.account("1010"), "amount": 10, "idempotency_key": "y"},
		"voidSisterPayment": {"payment_id": paid["id"], "reason": "no"},
	} {
		_, err := s.ours.call(only, name, payload)
		require.Equal(t, http.StatusForbidden, apperr.HTTPStatus(err), "%s: %v", name, err)
		require.NotContains(t, err.Error(), s.theirName, name)
	}
	var log string
	require.NoError(t, s.ours.db.QueryRow(s.ours.ctx, `SELECT COALESCE(string_agg(l::text, ' '), '') FROM audit_logs l WHERE tenant_id = $1 AND company_id = $2`,
		s.ours.tenantID, s.ours.companyID).Scan(&log))
	require.Contains(t, log, "record_sister_payment")
	for _, secret := range secrets {
		require.NotContains(t, log, secret, "the audit log")
	}

	// A cashier there may not read its bills, nor book in it.
	cashier := s.ours.as(s.user(t, "Our Accountant, Their Cashier", map[*financeBooks]string{s.ours: "accountant", s.theirs: "cashier"}), "accountant")
	about = s.ok(t, cashier, "getSisterDocument", map[string]any{"invoice_id": invoice})
	require.Equal(t, false, about["known"])
	s.refused(t, cashier, "recordSisterPayment", map[string]any{"company_id": s.theirs.companyID, "kind": "advance", "partner_account_id": s.theirs.account("1010"),
		"account_id": s.ours.account("1010"), "amount": 10, "idempotency_key": "z"}, http.StatusForbidden, "does not allow")
	s.refused(t, cashier, "voidSisterPayment", map[string]any{"payment_id": paid["id"], "reason": "no"}, http.StatusForbidden, "does not allow")
}

// Another workspace sees none of it, neither through the functions nor in the
// tables.
func TestSisterCompaniesStayInTheirWorkspace(t *testing.T) {
	s := newSisterBooks(t, "USD")
	invoice := s.ours.issue("2025-01-10", 1000, map[string]any{"customer_id": s.customer})
	s.ok(t, s.usCtx, "draftSisterBill", map[string]any{"invoice_id": invoice})
	paid := s.ok(t, s.usCtx, "recordSisterPayment", map[string]any{"company_id": s.theirs.companyID, "kind": "advance", "partner_account_id": s.theirs.account("1010"),
		"account_id": s.ours.account("1010"), "amount": 10, "idempotency_key": "x"})
	stranger := s.ours.company("Stranger Co", "USD", uuid.NewString())
	require.Equal(t, http.StatusForbidden, func() int {
		_, err := s.ours.call(s.usCtx, "setSisterCompany", map[string]any{"company_id": stranger.companyID, "customer_id": s.customer})
		return apperr.HTTPStatus(err)
	}())

	for _, table := range []string{"intercompany_partners", "intercompany_documents", "intercompany_payments"} {
		s.ours.onlyTenantRows(table, stranger.tenantID)
	}
	require.NotEmpty(t, paid["id"])
}
