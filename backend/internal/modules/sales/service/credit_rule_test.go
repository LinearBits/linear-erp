package service

import (
	"context"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// creditRuleFixture is the shop of salesOrderApprovalFixture: Ada may buy on
// account up to 1000 and owes 800, on an invoice due 40 days ago.
func creditRuleFixture(t *testing.T, customer map[string]any) (*DefaultService, *testutil.MockEntityRepository, context.Context) {
	t.Helper()
	svc, repo, ctx := salesOrderApprovalFixture(t)
	today := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	svc.deps.Clock = pluginkit.FixedClock{Fixed: today}
	repo.Seed("Invoice", map[string]any{
		"id": "inv-late", "tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1", "invoice_type": "sales", "status": "overdue",
		"balance_due": 500.0, "due_at": today.AddDate(0, 0, -40).Truncate(24 * time.Hour),
	})
	// Not issued yet, so nothing is late about it.
	repo.Seed("Invoice", map[string]any{
		"id": "inv-draft", "tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1", "invoice_type": "sales", "status": "draft",
		"balance_due": 900.0, "due_at": today.AddDate(0, 0, -90).Truncate(24 * time.Hour),
	})
	change := map[string]any{"allow_credit": true}
	maps.Copy(change, customer)
	if _, err := repo.Update(ctx, "Customer", "cust-1", change); err != nil {
		t.Fatal(err)
	}
	return svc, repo, ctx
}

func creditRule(output map[string]any) map[string]func(map[string]any) map[string]any {
	return map[string]func(map[string]any) map[string]any{salesCreditCheckLogicKey: always(output)}
}

func onAccount(amount int64) saleParams {
	return saleParams{
		TenantID: "t1", CompanyID: "c1", CustomerID: "cust-1", Currency: "EGP", SaleID: "sale-1",
		PaymentMethod: "account_credit", Total: decimal.NewFromInt(amount), AmountToAcct: decimal.NewFromInt(amount),
	}
}

func TestCreditRule_DecidesOnChargesAtTheTill(t *testing.T) {
	const late = "Late payers pay first."
	yes, no := map[string]any{"approved": true, "limit_remaining": 0.0}, map[string]any{"approved": false, "rejection_reason": late}
	noLimit := map[string]any{"credit_limit": nil}
	for _, tc := range []struct {
		name     string
		source   string
		customer map[string]any
		answer   map[string]any
		amount   int64
		told     map[string]any
		refused  string
		names    string
	}{
		{
			name: "within the limit the rule may still say no, in its own words", source: "company", answer: no, amount: 100,
			told: map[string]any{
				"customer_id": "cust-1", "order_total": 100.0, "credit_limit": 1000.0, "has_credit_limit": true, "open_balance": 800.0,
				"available_credit": 200.0, "risk_tier": "medium", "overdue_days": 40,
			},
			refused: "Account credit declined: Late payers pay first (Ada owes 800.00 and has 200.00 left of a credit limit of 1000.00)", names: salesCreditCheckLogicKey,
		},
		{
			name: "what the rule says is left is said", source: "company", amount: 100,
			answer:  map[string]any{"approved": false, "limit_remaining": 50.0},
			refused: "the company's credit rule does not allow it (Ada owes 800.00 and has 50.00 left of a credit limit of 1000.00)", names: salesCreditCheckLogicKey,
		},
		{name: "past the limit the rule may say yes", source: "company", answer: yes, amount: 900},
		{
			name: "a customer without a limit has no credit left", source: "company", customer: noLimit, answer: no, amount: 100,
			told: map[string]any{
				"customer_id": "cust-1", "order_total": 100.0, "credit_limit": 0.0, "has_credit_limit": false, "open_balance": 800.0,
				"available_credit": -800.0, "risk_tier": "medium", "overdue_days": 40,
			},
			refused: "Late payers pay first (Ada owes 800.00 and has no credit limit)", names: salesCreditCheckLogicKey,
		},
		{name: "and may be allowed", source: "company", customer: noLimit, answer: yes, amount: 100},
		{
			name: "who may not buy on account is not put to the rule", source: "company", customer: map[string]any{"allow_credit": false}, answer: yes, amount: 100,
			refused: "This customer cannot buy on account.",
		},
		{name: "a rule that cannot run leaves it to the limit", source: "company", answer: map[string]any{}, amount: 100},
		{
			name: "which holds", source: "company", answer: map[string]any{}, amount: 300,
			refused: "Account credit declined: Order exceeds available credit",
		},
		{
			name: "also for a customer without one", source: "company", customer: noLimit, answer: map[string]any{}, amount: 100,
			refused: "This customer has no credit limit set, so they cannot buy on account.",
		},
		{
			name: "the platform's table is asked and answers as before", source: "platform", answer: no, amount: 100,
			told: map[string]any{
				"customer_id": "cust-1", "order_total": 100.0, "credit_limit": 1000.0, "open_balance": 800.0, "available_credit": 200.0, "risk_tier": "medium",
			},
			refused: "Account credit declined: Late payers pay first.",
		},
		{
			name: "and not about a customer without a limit", source: "platform", customer: noLimit, answer: yes, amount: 100,
			refused: "This customer has no credit limit set, so they cannot buy on account.",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, ctx := creditRuleFixture(t, tc.customer)
			rules := publish(t, tc.source, creditRule(tc.answer))
			got, err := svc.validateSaleAccountCredit(ctx, onAccount(tc.amount))
			wantRefusal(t, err, tc.refused)
			if tc.refused != "" {
				wantRule(t, err, tc.names)
			}
			if tc.told != nil && !reflect.DeepEqual(rules.last(t, salesCreditCheckLogicKey), tc.told) {
				t.Errorf("the rule was told %v, want %v", rules.last(t, salesCreditCheckLogicKey), tc.told)
			}
			ruled := tc.source == "company" && tc.refused == "" && len(tc.answer) > 0
			if ruled != (got.CreditRuledAt != nil) || ruled && *got.CreditRuledAt != 800 {
				t.Errorf("CreditRuledAt = %v, want it set to 800: %v", got.CreditRuledAt, ruled)
			}
		})
	}
}

// A charge the company's rule let through is not held by the limit when it is
// booked. The rule is asked again only when the customer owes something else by
// then, as after a sale at another till.
func TestCreditRule_StillDecidesWhenTheChargeIsBooked(t *testing.T) {
	book := func(t *testing.T, owedBefore float64, rule func(map[string]any) map[string]any) (*publishedRules, *fakeReceivables, error) {
		t.Helper()
		svc, repo, ctx := creditRuleFixture(t, nil)
		// The earlier invoice, one from another till, and the sale's own.
		for id, due := range map[string]float64{"inv-late": owedBefore, "inv-sale": 400} {
			repo.Seed("Invoice", map[string]any{
				"id": id, "tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1", "invoice_type": "sales", "status": "sent", "balance_due": due,
			})
		}
		if _, err := repo.Update(ctx, "Invoice", "inv-draft", map[string]any{"balance_due": 0.0}); err != nil {
			t.Fatal(err)
		}
		port := crud.NewCRUDPort(repo)
		receivables := newFakeReceivables(port)
		svc.receivables = receivables
		rules := publish(t, "company", map[string]func(map[string]any) map[string]any{salesCreditCheckLogicKey: rule})
		p, err := svc.validateSaleAccountCredit(ctx, onAccount(400))
		if err != nil {
			t.Fatal(err)
		}
		p.Now = time.Now()
		return rules, receivables, svc.createCustomerCharge(ctx, port, p)
	}
	upTo := func(most float64) func(map[string]any) map[string]any {
		return func(in map[string]any) map[string]any {
			owes, _ := in["open_balance"].(float64)
			return map[string]any{"approved": owes <= most, "rejection_reason": "Owes too much"}
		}
	}

	rules, receivables, err := book(t, 800, upTo(800))
	if err != nil || !reflect.DeepEqual(receivables.refreshes, []bool{false}) || len(rules.asked[salesCreditCheckLogicKey]) != 1 {
		t.Fatalf("booking 400 past the limit: %v, refreshes %v, asked %d times", err, receivables.refreshes, len(rules.asked[salesCreditCheckLogicKey]))
	}
	rules, _, err = book(t, 850, upTo(800))
	wantRefusal(t, err, "Account credit declined: Owes too much (Ada owes 850.00")
	wantRule(t, err, salesCreditCheckLogicKey)
	if owes := rules.last(t, salesCreditCheckLogicKey)["open_balance"]; owes != 850.0 {
		t.Fatalf("asked again about %v owed, want 850", owes)
	}
	if _, _, err = book(t, 850, upTo(900)); err != nil {
		t.Fatalf("a rule that still allows it: %v", err)
	}
}

func TestCreditRule_DecidesOnOrders(t *testing.T) {
	const late = "Late payers pay first."
	noLimit := map[string]any{"credit_limit": nil}
	told := func(total, limit, owes, left float64) map[string]any {
		return map[string]any{
			"customer_id": "cust-1", "order_total": total, "credit_limit": limit, "has_credit_limit": limit > 0, "open_balance": owes,
			"available_credit": left, "risk_tier": "medium", "overdue_days": 40,
		}
	}
	for _, tc := range []struct {
		name     string
		source   string
		customer map[string]any
		ordered  float64
		answer   map[string]any
		total    float64
		told     map[string]any
		note     string
	}{
		{
			name: "within the limit the rule may still hold it, in its own words", source: "company", total: 100,
			answer: map[string]any{"approved": false, "rejection_reason": late, "limit_remaining": 200.0},
			told:   told(100, 1000, 800, 200),
			note:   "Late payers pay first (Ada owes 800.00 and has 200.00 left of a credit limit of 1000.00)",
		},
		{
			name: "orders not invoiced yet count", source: "company", ordered: 20, total: 100,
			answer: map[string]any{"approved": false, "rejection_reason": late, "limit_remaining": 0.0},
			told:   told(100, 1000, 820, 180),
			note:   "Late payers pay first (Ada owes 800.00, has 20.00 on confirmed orders not invoiced yet and has 180.00 left of a credit limit of 1000.00)",
		},
		{name: "past the limit the rule may let it go", source: "company", answer: map[string]any{"approved": true}, total: 5000},
		{
			name: "a customer without a limit is put to it", source: "company", customer: noLimit, total: 6000,
			answer: map[string]any{"approved": false, "rejection_reason": late, "limit_remaining": orderCreditWithoutLimit - 800},
			told:   told(6000, 0, 800, orderCreditWithoutLimit-800),
			note:   "Late payers pay first (Ada owes 800.00 and has no credit limit)",
		},
		{
			name: "with what the rule still gives them", source: "company", customer: noLimit, total: 6000,
			answer: map[string]any{"approved": false, "limit_remaining": 150.0},
			note:   "the company's credit rule does not allow it (Ada owes 800.00 and has 150.00 left)",
		},
		{name: "a rule that cannot run holds no order of theirs", source: "company", customer: noLimit, answer: map[string]any{}, total: 6000},
		{
			name: "and leaves the others to their limit", source: "company", answer: map[string]any{}, total: 300,
			note: "the order takes Ada past their credit limit of 1000.00 (they owe 800.00)",
		},
		{
			name: "the platform's table answers as before", source: "platform", total: 100,
			answer: map[string]any{"approved": false, "rejection_reason": late},
			told: map[string]any{
				"customer_id": "cust-1", "order_total": 100.0, "credit_limit": 1000.0, "open_balance": 800.0, "available_credit": 200.0, "risk_tier": "medium",
			},
			note: "the order takes Ada past their credit limit of 1000.00 (they owe 800.00)",
		},
		{name: "and not about a customer without a limit", source: "platform", customer: noLimit, answer: map[string]any{"approved": false}, total: 6000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, ctx := creditRuleFixture(t, tc.customer)
			if tc.ordered > 0 {
				repo.Seed("SalesOrder", map[string]any{
					"id": "so-open", "tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1", "status": "confirmed", "total": tc.ordered,
				})
			}
			rules := publish(t, tc.source, creditRule(tc.answer))
			patch := map[string]any{"status": salesOrderConfirmed}
			if err := svc.salesOrderConfirmGate(ctx, approvalOrder(tc.total), patch); err != nil {
				t.Fatal(err)
			}
			note, _ := patch["approval_note"].(string)
			if held := patch["status"] == salesOrderPendingApproval; held != (tc.note != "") || !strings.Contains(note, tc.note) {
				t.Fatalf("the order is %v, %q; want %q", patch["status"], note, tc.note)
			}
			if tc.told != nil && !reflect.DeepEqual(rules.last(t, salesCreditCheckLogicKey), tc.told) {
				t.Errorf("the rule was told %v, want %v", rules.last(t, salesCreditCheckLogicKey), tc.told)
			}
		})
	}
}

// Where the company refuses such orders, the refusal says what the rule says
// and names it.
func TestCreditRule_RefusesAnOrderInItsOwnWords(t *testing.T) {
	svc, repo, ctx := creditRuleFixture(t, nil)
	repo.Seed("SystemSetting", map[string]any{"id": "s-1", "tenant_id": "t1", "company_id": "c1", "category": "sales", "setting_key": "credit_limit_action", "setting_value": `"block"`})
	publish(t, "company", creditRule(map[string]any{"approved": false, "rejection_reason": "Late payers pay first"}))
	err := svc.salesOrderConfirmGate(ctx, approvalOrder(100), map[string]any{"status": salesOrderConfirmed})
	wantRefusal(t, err, "This order cannot be confirmed: Late payers pay first (Ada owes 800.00")
	wantRule(t, err, salesCreditCheckLogicKey)
}

// An order in another currency is put to the rule in the company's own.
func TestCreditRule_SeesAnOrderInTheCompanysCurrency(t *testing.T) {
	svc, _, ctx := creditRuleFixture(t, nil)
	rules := publish(t, "company", creditRule(map[string]any{"approved": true}))
	order := approvalOrder(100)
	order["currency"] = "USD"
	svc.financeLookup = fixedRate{rate: 50}
	if err := svc.salesOrderConfirmGate(ctx, order, map[string]any{"status": salesOrderConfirmed}); err != nil {
		t.Fatal(err)
	}
	if total := rules.last(t, salesCreditCheckLogicKey)["order_total"]; total != 5000.0 {
		t.Fatalf("the rule was told %v, want 5000", total)
	}
}
