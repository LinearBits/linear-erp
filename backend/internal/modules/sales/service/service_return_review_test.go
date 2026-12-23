package service

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/service/sale"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestReturnReloadsDuplicateGiftCardRedemptionsOnce(t *testing.T) {
	for _, tc := range []struct {
		name          string
		priorRefunded float64
		amount        float64
	}{
		{"full return", 0, 30},
		{"after partial return", 15, 15},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newReturnHarness(t, permissiveAuthPort{})
			ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
			h.repo.Seed("GiftCard", map[string]any{
				"id": "g1", "tenant_id": "t1", "company_id": "c1", "code": "GC1", "card_number": "GC1",
				"current_balance": 0.0, "balance": 0.0, "status": "ACTIVE",
			})
			if tc.priorRefunded > 0 {
				h.repo.Seed("Payment", map[string]any{
					"id": "prior-refund", "tenant_id": "t1", "company_id": "c1", "reference_type": "sale", "reference_id": "s1",
					"payment_type": paymentTypeReturnRefund, "status": "completed", "amount": tc.priorRefunded, "payment_method": "gift_card",
					"raw_payload": map[string]any{"gift_cards": []any{map[string]any{"key": "g1", "amount": tc.priorRefunded}}},
				})
			}
			saleRow := map[string]any{
				"id": "s1", "tenant_id": "t1", "company_id": "c1", "currency": "USD",
				"raw_payload": map[string]any{"payment_details": map[string]any{"gift_card_redemptions": []any{
					map[string]any{"card_id": "g1", "amount": 10.0}, map[string]any{"card_id": "g1", "amount": 20.0},
				}}},
			}
			history, err := h.svc.loadSaleRefundHistory(ctx, h.svc.Repo(), "t1", "c1", saleRow)
			if err != nil {
				t.Fatal(err)
			}
			entries, err := h.svc.reloadReturnGiftCards(ctx, h.svc.Repo(), returnPayout{
				tenantID: "t1", companyID: "c1", returnID: "r2", sale: saleRow, history: history,
			}, tc.amount)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 || entries[0]["key"] != "g1" || entries[0]["amount"] != tc.amount {
				t.Fatalf("reload entries = %v, want one card for %.2f", entries, tc.amount)
			}
			card, err := h.svc.Repo().Get(ctx, "GiftCard", "g1")
			if err != nil || card["current_balance"] != tc.amount {
				t.Fatalf("card balance = %v, err = %v; want %.2f", card["current_balance"], err, tc.amount)
			}
		})
	}
}

func TestReturnGiftCardReloadCannotExceedOriginalRedemption(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	h.repo.Seed("GiftCard", map[string]any{
		"id": "g1", "tenant_id": "t1", "company_id": "c1", "card_number": "GC1",
		"current_balance": 0.0, "balance": 0.0, "status": "ACTIVE",
	})
	saleRow := map[string]any{
		"id": "s1", "tenant_id": "t1", "company_id": "c1", "currency": "USD",
		"raw_payload": map[string]any{"payment_details": map[string]any{"gift_card_redemptions": []any{
			map[string]any{"card_id": "g1", "amount": 10.0},
		}}},
	}
	entries, err := h.svc.reloadReturnGiftCards(ctx, h.svc.Repo(), returnPayout{
		tenantID: "t1", companyID: "c1", returnID: "r1", sale: saleRow, history: &saleRefundHistory{reloaded: map[string]float64{}},
	}, 10.01)
	if !apperr.IsClientStatus(err) || len(entries) != 0 {
		t.Fatalf("over-reload = %v, %v; want validation", entries, err)
	}
	card, err := h.svc.Repo().Get(ctx, "GiftCard", "g1")
	if err != nil || card["current_balance"] != 0.0 {
		t.Fatalf("rejected over-reload changed card balance: %v, %v", card, err)
	}
}

// TestReturnJournalMirrorsSaleJournalForEveryTenderMix runs the tender mixes of
// the sale-journal test through checkout's tender resolution and the sale
// journal, then returns everything (and half) with original_payment: the
// return journal balances, debits revenue and tax exactly as the sale credited
// them, and gives each tender back to its own account, so a full return nets
// every account to zero except a tip (not refunded).
func TestReturnJournalMirrorsSaleJournalForEveryTenderMix(t *testing.T) {
	cases := []struct {
		name string
		p    saleParams
		tip  float64
	}{
		{name: "cash with change", p: saleParams{Subtotal: dec(100), Tax: dec(15), Total: dec(115), PaymentMethod: "cash", AmountReceived: dec(200)}},
		{name: "split cash and card, cash gives change", p: saleParams{Subtotal: dec(80), Total: dec(80), PaymentMethod: "split",
			PaymentDetails: []byte(`{"split_payments":[{"method":"card","amount":50},{"method":"cash","amount":40}]}`)}},
		{name: "gift card redemption plus card", p: saleParams{Subtotal: dec(60), Total: dec(60), PaymentMethod: "card",
			PaymentDetails: []byte(`{"gift_card_redemptions":[{"card_id":"g1","amount":25}]}`)}},
		{name: "loyalty points plus cash", p: saleParams{Subtotal: dec(30), Total: dec(30), PaymentMethod: "cash",
			PaymentDetails: []byte(`{"loyalty":{"points_redeemed":500}}`)}},
		{name: "on account (credit)", p: saleParams{Subtotal: dec(40), Total: dec(40), PaymentMethod: "account_credit", CustomerID: "c1"}},
		{name: "card with tip", p: saleParams{Subtotal: dec(50), Tax: dec(5), Total: dec(55), TipAmount: dec(8), PaymentMethod: "card"}, tip: 8},
		{name: "discount and coupon", p: saleParams{Subtotal: dec(100), Discount: dec(25), Tax: dec(7.5), Total: dec(82.5), PaymentMethod: "cash",
			AmountReceived: dec(100), CouponCode: "SAVE10"}},
		{name: "tax of a fractional net", p: saleParams{Subtotal: dec(86.96), Tax: dec(13.04), Total: dec(100), PaymentMethod: "cash"}},
		{name: "multiple tax rules", p: saleParams{Subtotal: dec(200), Tax: dec(24), Total: dec(224), PaymentMethod: "card",
			Items: []types.ProcessSaleItem{{TaxTotal: dec(14), Taxes: []types.SaleLineTax{{RuleID: "vat14", Amount: 14}}}, {TaxTotal: dec(5), Taxes: []types.SaleLineTax{{RuleID: "levy5", Amount: 5}}}, {TaxTotal: dec(5), Taxes: []types.SaleLineTax{{RuleID: "vat14", Amount: 5}}}}}},
		{name: "rounding thirds of a cent", p: saleParams{Subtotal: dec(10), Tax: dec(1.43), Total: dec(11.43), PaymentMethod: "split",
			PaymentDetails: []byte(`{"split_payments":[{"method":"card","amount":3.81},{"method":"mobile_payment","amount":3.81},{"method":"cash","amount":3.81}]}`)}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.p.InvoiceNumber = "S-1"
			c.p.CustomerID = "cust-1"
			resolved, err := resolveSaleTenders(c.p, defaultLoyaltyRedemptionRate)
			if err != nil {
				t.Fatalf("resolveSaleTenders: %v", err)
			}
			_, _, saleNet := journalTotals(saleJournalLines(resolved, nil))

			h := newReturnHarness(t, permissiveAuthPort{})
			ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
			saleRow := map[string]any{
				"id": "s1", "tenant_id": "t1", "company_id": "c1", "status": "completed", "customer_id": "cust-1",
				"total": resolved.Total.InexactFloat64(), "payment_method": c.p.PaymentMethod,
			}
			if len(c.p.PaymentDetails) > 0 {
				var details map[string]any
				if err := json.Unmarshal(c.p.PaymentDetails, &details); err != nil {
					t.Fatal(err)
				}
				saleRow["raw_payload"] = map[string]any{"payment_details": details}
			}
			h.repo.Seed("Sale", saleRow)
			for i, tl := range resolved.Tenders {
				h.repo.Seed("Payment", map[string]any{
					"id": "pay-" + string(rune('a'+i)), "tenant_id": "t1", "company_id": "c1", "reference_type": "sale", "reference_id": "s1",
					"payment_type": "sale_payment", "status": "completed", "payment_method": tl.Method, "amount": tl.Amount.InexactFloat64(),
				})
			}
			saleTax := resolved.Tax.InexactFloat64()
			for _, share := range []float64{1, 0.5} {
				net := money.Round(resolved.Total.InexactFloat64()*share, 2)
				tax := money.Round(saleTax*share, 2)
				_, tenders, err := h.svc.allocateReturnRefund(ctx, h.svc.Repo(), "t1", "c1", saleRow, ProcessReturnRequest{RefundMethod: refundOriginalPayment}, net)
				if err != nil {
					t.Fatalf("allocate %.0f%%: %v", share*100, err)
				}
				for _, tt := range tenders {
					if tt.Method == "store_credit" {
						t.Fatalf("a gift card or points portion became store credit: %+v", tenders)
					}
				}
				lines := returnJournalLines("R-1", 2, tax, 0, tenders, nil)
				debit, credit, ret := journalTotals(lines)
				if math.Abs(debit-credit) > 0.001 {
					t.Fatalf("unbalanced return: debit %v credit %v (%+v)", debit, credit, lines)
				}
				if math.Abs(ret[saleAcctTaxPayable]-tax) > 0.001 || math.Abs(ret[saleAcctRevenue]-(net-tax)) > 0.001 {
					t.Fatalf("return tax %v revenue %v, want %v and %v (%+v)", ret[saleAcctTaxPayable], ret[saleAcctRevenue], tax, net-tax, lines)
				}
				for _, l := range lines {
					if l.Debit < 0 || l.Credit < 0 || l.Debit != money.Round(l.Debit, 2) || l.Credit != money.Round(l.Credit, 2) {
						t.Errorf("malformed line %+v", l)
					}
				}
				if share != 1 {
					continue
				}
				var tenderNet float64
				for acct, v := range saleNet {
					sum := v + ret[acct]
					switch acct {
					case saleAcctRevenue, saleAcctTaxPayable:
						if math.Abs(sum) > 0.001 {
							t.Errorf("%s nets to %v after a full return", acct, sum)
						}
					case saleAcctTipsPayable:
						if math.Abs(sum+c.tip) > 0.001 {
							t.Errorf("tips payable nets to %v, want the tip %v kept", sum, -c.tip)
						}
					default:
						if sum < -0.001 {
							t.Errorf("%s refunded more than it took: %v", acct, sum)
						}
						tenderNet += sum
					}
				}
				if math.Abs(tenderNet-c.tip) > 0.001 {
					t.Errorf("tender accounts net to %v after a full return, want the tip %v", tenderNet, c.tip)
				}
			}
		})
	}
}

// A gift-card-paid portion goes back onto the card that paid it; a second
// return only fills what the card still paid, then the other tenders.
func TestProcessReturn_GiftCardPortionIsLoadedBackOntoTheCard(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	h.seedSale(
		map[string]any{"payment_method": "gift_card", "amount": 60.0},
		map[string]any{"payment_method": "cash", "amount": 50.0},
	)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	if _, err := crud.NewCRUDPort(h.repo).Update(ctx, "Sale", "s1", map[string]any{
		"payment_method": "split",
		"raw_payload":    map[string]any{"payment_details": map[string]any{"gift_card_redemptions": []any{map[string]any{"card_id": "g1", "amount": 60.0}}}},
		"items":          sale["items"],
	}); err != nil {
		t.Fatal(err)
	}
	h.repo.Seed("GiftCard", map[string]any{"id": "g1", "tenant_id": "t1", "company_id": "c1", "code": "GC1", "card_number": "GC1", "current_balance": 0.0, "balance": 0.0, "status": "EXHAUSTED"})
	h.returns.resp = oneLineValidation(55, 5)

	first, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "gc-1", RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Refunds) != 1 || first.Refunds[0].Method != "gift_card" || first.Refunds[0].Amount != 55 || first.Refunds[0].Status != "completed" {
		t.Fatalf("first refunds %+v", first.Refunds)
	}
	if bal := conv.ToFloat64(listRows(t, h, "GiftCard", map[string]any{"id": "g1"})[0]["current_balance"]); bal != 55 {
		t.Fatalf("card balance %v, want 55", bal)
	}
	credit := 0.0
	for _, l := range h.post.entries[0].Lines {
		if l.AccountID == saleAcctGiftCard {
			credit += l.Credit
		}
	}
	if credit != 55 {
		t.Fatalf("gift card liability credited %v, want 55 (%+v)", credit, h.post.entries[0].Lines)
	}

	second, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "gc-2", RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	byMethod := map[string]float64{}
	for _, r := range second.Refunds {
		byMethod[r.Method] += r.Amount
	}
	if byMethod["gift_card"] != 5 || byMethod["cash"] != 50 {
		t.Fatalf("second refunds %+v", second.Refunds)
	}
	if bal := conv.ToFloat64(listRows(t, h, "GiftCard", map[string]any{"id": "g1"})[0]["current_balance"]); bal != 60 {
		t.Fatalf("card balance %v, want the 60 it paid", bal)
	}
}

type recordedRestore struct {
	points   float64
	saleID   string
	returnID string
}

type returnPointsRecorder struct {
	crudLoyaltyPointsPort
	mu       sync.Mutex
	awards   int
	restores []recordedRestore
	// left, when set, is how many of the sale's redeemed points loyalty can
	// still give back.
	left *float64
}

func (p *returnPointsRecorder) AwardPoints(context.Context, string, string, float64, string, string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.awards++
	return nil
}

func (p *returnPointsRecorder) RestoreReturnPoints(_ context.Context, _, _, _, saleID, returnID string, points float64) (float64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.restores = append(p.restores, recordedRestore{points, saleID, returnID})
	if p.left != nil {
		return math.Min(points, *p.left), nil
	}
	return points, nil
}

// A points-paid portion gives the redeemed points back pro rata, never store
// credit, and the journal reverses the loyalty expense.
func TestProcessReturn_LoyaltyPortionRestoresPoints(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	h.seedSale(
		map[string]any{"payment_method": "loyalty_points", "amount": 10.0},
		map[string]any{"payment_method": "cash", "amount": 100.0},
	)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	if _, err := crud.NewCRUDPort(h.repo).Update(ctx, "Sale", "s1", map[string]any{
		"raw_payload": map[string]any{"payment_details": map[string]any{"loyalty": map[string]any{"points_redeemed": 1000.0}}},
		"items":       sale["items"],
	}); err != nil {
		t.Fatal(err)
	}
	loyalty := &returnPointsRecorder{}
	h.svc.loyaltyPoints = loyalty
	h.returns.resp = oneLineValidation(55, 5)
	out, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "lp-1", RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	byMethod := map[string]float64{}
	for _, r := range out.Refunds {
		byMethod[r.Method] += r.Amount
	}
	if byMethod["loyalty_points"] != 10 || byMethod["cash"] != 45 || byMethod["store_credit"] != 0 {
		t.Fatalf("refunds %+v", out.Refunds)
	}
	// Given back as a return restore, never as an earn (no tier progress).
	if loyalty.awards != 0 || len(loyalty.restores) != 1 || loyalty.restores[0] != (recordedRestore{1000, "s1", out.ReturnID}) {
		t.Fatalf("points given back: awards %d, restores %+v", loyalty.awards, loyalty.restores)
	}
	var loyaltyCredit float64
	for _, l := range h.post.entries[0].Lines {
		if l.AccountID == saleAcctLoyalty {
			loyaltyCredit += l.Credit
		}
	}
	if loyaltyCredit != 10 {
		t.Fatalf("loyalty expense reversed %v, want 10", loyaltyCredit)
	}
}

// A loyalty refund whose points cannot all go back (the sale's redeemed
// points were already restored) is refused, never recorded as paid in full.
func TestProcessReturn_LoyaltyPortionRefusedWhenPointsCannotAllGoBack(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	h.seedSale(
		map[string]any{"payment_method": "loyalty_points", "amount": 10.0},
		map[string]any{"payment_method": "cash", "amount": 100.0},
	)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	if _, err := crud.NewCRUDPort(h.repo).Update(ctx, "Sale", "s1", map[string]any{
		"raw_payload": map[string]any{"payment_details": map[string]any{"loyalty": map[string]any{"points_redeemed": 1000.0}}},
		"items":       sale["items"],
	}); err != nil {
		t.Fatal(err)
	}
	left := 400.0
	h.svc.loyaltyPoints = &returnPointsRecorder{left: &left}
	h.returns.resp = oneLineValidation(55, 5)
	_, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "lp-2", RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	})
	if !apperr.IsConflict(err) {
		t.Fatalf("err = %v, want conflict", err)
	}
}

// With the loyalty app off, a sale part paid in points cannot be returned:
// the till is told to turn the app back on, not refused as if forbidden.
func TestProcessReturn_LoyaltyPortionNeedsTheApp(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	h.seedSale(
		map[string]any{"payment_method": "loyalty_points", "amount": 10.0},
		map[string]any{"payment_method": "cash", "amount": 100.0},
	)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
	if _, err := crud.NewCRUDPort(h.repo).Update(ctx, "Sale", "s1", map[string]any{
		"raw_payload": map[string]any{"payment_details": map[string]any{"loyalty": map[string]any{"points_redeemed": 1000.0}}},
		"items":       sale["items"],
	}); err != nil {
		t.Fatal(err)
	}
	h.svc.loyaltyPoints = pluginkit.LoyaltyPointsFromRegistry(appsOffRegistry{pluginkit.NewServiceRegistry()})
	h.returns.resp = oneLineValidation(55, 5)
	_, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "lp-off", RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}}, RefundMethod: "cash",
	})
	if !apperr.IsConflict(err) || !strings.Contains(err.Error(), "Loyalty app") {
		t.Fatalf("err = %v, want a conflict naming the Loyalty app", err)
	}
}

// An on-account refund lowers the receivable and settles what the sale's
// invoice still shows as due; what that invoice no longer owed comes off the
// customer's other open invoices.
func TestProcessReturn_OnAccountRefundCreditsTheInvoice(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	h.repo.ListFilterFunc = gtAwareFilter
	h.seedSale(map[string]any{"payment_method": "account_credit", "amount": 110.0})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	h.repo.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "account_balance": 190.0})
	h.repo.Seed("Invoice",
		map[string]any{"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1", "sale_id": "s1", "status": "partially_paid", "total": 110.0, "amount_paid": 80.0, "balance_due": 30.0},
		map[string]any{"id": "inv-2", "tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1", "sale_id": "s9", "status": "sent", "total": 160.0, "amount_paid": 0.0, "balance_due": 160.0},
	)
	h.returns.resp = oneLineValidation(55, 5)
	out, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "ar-1", Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Refunds) != 1 || out.Refunds[0].Method != "account_credit" || out.Refunds[0].Amount != 55 {
		t.Fatalf("refunds %+v", out.Refunds)
	}
	cust := listRows(t, h, "Customer", map[string]any{"id": "cust-1"})[0]
	if conv.ToFloat64(cust["account_balance"]) != 135 {
		t.Fatalf("receivable %v, want 135", cust["account_balance"])
	}
	inv1 := listRows(t, h, "Invoice", map[string]any{"id": "inv-1"})[0]
	if conv.ToFloat64(inv1["balance_due"]) != 0 || inv1["status"] != "paid" || conv.ToFloat64(inv1["amount_paid"]) != 110 {
		t.Fatalf("sale invoice %+v", inv1)
	}
	inv2 := listRows(t, h, "Invoice", map[string]any{"id": "inv-2"})[0]
	if conv.ToFloat64(inv2["balance_due"]) != 135 {
		t.Fatalf("other invoice %+v, want 25 applied", inv2)
	}
	var ar float64
	for _, l := range h.post.entries[0].Lines {
		if l.AccountID == saleAcctReceivable {
			ar += l.Credit - l.Debit
		}
	}
	if ar != 55 {
		t.Fatalf("receivable credited %v in the journal, want 55", ar)
	}
}

// supervisorApproverAuth: the caller cannot refund; every approver is a
// supervisor who may refund up to 500.
type supervisorApproverAuth struct{ returnCashierAuth }

func (supervisorApproverAuth) RoleLimitsForUser(context.Context, plugincaps.AuthorizeRequest) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{CanRefund: true, MaxRefundAmount: 500}, nil
}

// An approver is held to their own refund limit, not only their permission.
func TestProcessReturn_ApproverRefundLimit(t *testing.T) {
	approval.SetSigningSecret("test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })

	h := newReturnHarness(t, supervisorApproverAuth{})
	h.repo.Seed("Sale", map[string]any{
		"id": "s1", "tenant_id": "t1", "company_id": "c1", "status": "completed", "invoice_number": "INV-1",
		"payment_method": "cash", "total": 1100.0, "customer_id": "cust-1",
		"items": []any{map[string]any{"product_id": "p1", "quantity": 2.0, "unit_price": 500.0, "line_total": 1000.0, "tax_total": 100.0, "warehouse_id": "w1"}},
	})
	h.repo.Seed("Payment", map[string]any{"id": "pay-a", "tenant_id": "t1", "company_id": "c1", "reference_type": "sale", "reference_id": "s1",
		"payment_type": "sale_payment", "status": "completed", "payment_method": "cash", "amount": 1100.0})
	h.repo.Seed("StockMovement", map[string]any{
		"id": "sm-s1-big", "tenant_id": "t1", "company_id": "c1", "reference_type": "sale", "reference_id": "s1",
		"product_id": "p1", "movement_type": "sale", "unit_cost": 6.0, "quantity": -2.0,
	})
	ctx := testutil.ScopedContext(t, "t1", "c1", "cashier-1", "cashier")
	issue := func(amount float64) string {
		tok, err := approval.Issue("sup-1", "t1", "c1", approval.Binding{Action: approval.ActionProcessReturn, ResourceID: "s1", Amount: &amount}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}

	h.returns.resp = oneLineValidation(550, 50)
	_, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "big", RegisterID: "reg-1", SessionID: "sess-1", ApprovalToken: issue(550),
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	})
	var appErr *apperr.AppError
	if !apperr.IsForbidden(err) || !errors.As(err, &appErr) {
		t.Fatalf("a supervisor approved 550 over their 500 limit: %v", err)
	}
	if d, _ := appErr.Details.(map[string]any); d["reason"] != "approver_limit_exceeded" {
		t.Fatalf("details %+v", appErr.Details)
	}

	h.returns.resp = oneLineValidation(440, 40)
	out, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "small", RegisterID: "reg-1", SessionID: "sess-1", ApprovalToken: issue(440),
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	})
	if err != nil {
		t.Fatalf("a supervisor could not approve 440: %v", err)
	}
	if out.Return["approved_by"] != "sup-1" {
		t.Fatalf("approver %+v", out.Return["approved_by"])
	}
}

// A gift card sold on the sale is not returnable (its value sits on a card
// the customer keeps); nothing is written.
func TestProcessReturn_RefusesGiftCardLines(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
	h.repo.Seed("Product", map[string]any{"id": "gc", "tenant_id": "t1", "company_id": "c1", "product_type": "gift_card"})
	h.returns.resp = &plugincaps.ValidateReturnResponse{
		Valid: true, NetRefund: 50, Subtotal: 50, TotalRefund: 50,
		Items: []plugincaps.ValidatedReturnItem{{ProductID: "gc", Quantity: 1, UnitPrice: 50, LineRefund: 50, Subtotal: 50, NetRefund: 50}},
	}
	_, err := h.svc.ProcessReturn(testutil.ScopedContext(t, "t1", "c1", "u1", "admin"), ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "gc-line", RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "gc", Quantity: 1}},
	})
	if !isValidationErr(err) {
		t.Fatalf("gift card line returned: %v", err)
	}
	if n := len(listRows(t, h, "Return", nil)); n != 0 {
		t.Fatalf("refused return written: %d", n)
	}
}

// An exchange_credit tender must be funded by a completed exchange return and
// spend no more than it has left; what one sale leaves, the next may spend.
func TestClaimExchangeCredit(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	h.repo.Seed("Return", map[string]any{
		"id": "r1", "tenant_id": "t1", "company_id": "c1", "status": "completed", "return_number": "RET-1",
		"customer_id": "cust-1", "sale_id": "orig-1",
		"raw_payload": map[string]any{"refunds": []any{map[string]any{"method": exchangeCreditTender, "amount": 40.0}}},
	})
	exchangeSale := func(saleID string, amount float64, returnID string) saleParams {
		return saleParams{
			SaleID: saleID, TenantID: "t1", CompanyID: "c1", CustomerID: "cust-1",
			ExchangeReturnID: returnID, OriginalSaleID: "orig-1",
			Tenders: []sale.Tender{{Method: exchangeCreditTender, Amount: dec(amount)}, {Method: "cash", Amount: dec(10)}},
		}
	}
	repo := h.svc.Repo()
	if err := h.svc.claimExchangeCredit(ctx, repo, exchangeSale("x1", 40, "")); !isValidationErr(err) {
		t.Fatalf("unfunded exchange credit accepted: %v", err)
	}
	if err := h.svc.claimExchangeCredit(ctx, repo, exchangeSale("x1", 45, "r1")); !isValidationErr(err) {
		t.Fatalf("more credit than the return gave accepted: %v", err)
	}
	other := exchangeSale("x1", 40, "r1")
	other.CustomerID = "cust-2"
	if err := h.svc.claimExchangeCredit(ctx, repo, other); !isValidationErr(err) {
		t.Fatalf("another customer spent the exchange credit: %v", err)
	}
	if err := h.svc.claimExchangeCredit(ctx, repo, exchangeSale("x1", 25, "r1")); err != nil {
		t.Fatalf("funded exchange credit refused: %v", err)
	}
	if err := h.svc.claimExchangeCredit(ctx, repo, exchangeSale("x2", 20, "r1")); !isValidationErr(err) {
		t.Fatalf("more than the credit left accepted: %v", err)
	}
	if err := h.svc.claimExchangeCredit(ctx, repo, exchangeSale("x2", 15, "r1")); err != nil {
		t.Fatalf("the credit left refused: %v", err)
	}
	ret, _ := repo.Get(ctx, "Return", "r1")
	if raw := asObject(ret["raw_payload"]); len(exchangeClaims(raw)) != 2 || conv.ToFloat64(raw["exchange_credit_used"]) != 40 {
		t.Fatalf("claims = %v, want x1 and x2 using 40", raw)
	}
	if err := h.svc.claimExchangeCredit(ctx, repo, exchangeSale("x4", 1, "r1")); !isValidationErr(err) {
		t.Fatalf("spent exchange credit accepted: %v", err)
	}
	if err := h.svc.claimExchangeCredit(ctx, repo, saleParams{SaleID: "x3", TenantID: "t1", CompanyID: "c1",
		Tenders: []sale.Tender{{Method: "cash", Amount: dec(10)}}}); err != nil {
		t.Fatalf("plain sale refused: %v", err)
	}
	walkIn := exchangeSale("x-walk", 10, "r1")
	walkIn.CustomerID = ""
	walkIn.OriginalSaleID = "other-sale"
	h.repo.Seed("Return", map[string]any{
		"id": "r-walk", "tenant_id": "t1", "company_id": "c1", "status": "completed", "return_number": "RET-W",
		"customer_id": "", "sale_id": "walk-sale",
		"raw_payload": map[string]any{"refunds": []any{map[string]any{"method": exchangeCreditTender, "amount": 10.0}}},
	})
	walkIn.ExchangeReturnID = "r-walk"
	if err := h.svc.claimExchangeCredit(ctx, repo, walkIn); !isValidationErr(err) {
		t.Fatalf("walk-in exchange credited another sale's return: %v", err)
	}
}

// A yen return journals whole yen, and role limits and approvals compare in
// whole yen too.
func TestReturnMoneyFollowsTheSaleCurrency(t *testing.T) {
	lines := returnJournalLines("R-JPY", 0, 90.6, 0, []returnRefundTender{{Method: "cash", Amount: 1000.4}}, nil)
	for _, l := range lines {
		if l.Debit != math.Trunc(l.Debit) || l.Credit != math.Trunc(l.Credit) {
			t.Fatalf("yen journal line %+v is not in whole yen", l)
		}
	}
	if exceedsLimit(500.4, 500, 0) {
		t.Fatal("500.4 yen rounds to the 500 yen limit")
	}
	if !exceedsLimit(500.004, 500, 3) {
		t.Fatal("500.004 dinar is over a 500 dinar limit")
	}
}

// A cash, store-credit or card refund of a points-paid sale gives the points
// share back as points first: the till never pays points out as money.
func TestProcessReturn_PointsShareGoesBackAsPointsWhateverTheMethod(t *testing.T) {
	for _, method := range []string{"cash", "store_credit", "card"} {
		t.Run(method, func(t *testing.T) {
			h := newReturnHarness(t, permissiveAuthPort{})
			paidBy := "cash"
			if method == "card" {
				paidBy = "card"
			}
			h.seedSale(
				map[string]any{"payment_method": paidBy, "amount": 100.0},
				map[string]any{"payment_method": "loyalty_points", "amount": 10.0},
			)
			h.repo.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "name": "Points Customer"})
			ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
			sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
			if _, err := crud.NewCRUDPort(h.repo).Update(ctx, "Sale", "s1", map[string]any{
				"customer_id": "cust-1",
				"raw_payload": map[string]any{"payment_details": map[string]any{"loyalty": map[string]any{"points_redeemed": 1000.0}}},
				"items":       sale["items"],
			}); err != nil {
				t.Fatal(err)
			}
			loyalty := &returnPointsRecorder{}
			h.svc.loyaltyPoints = loyalty
			h.returns.resp = oneLineValidation(55, 5)
			out, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
				SaleID: "s1", IdempotencyKey: "lp-m-" + method, RegisterID: "reg-1", SessionID: "sess-1", RefundMethod: method,
				Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
			})
			if err != nil {
				t.Fatal(err)
			}
			byMethod := map[string]float64{}
			for _, r := range out.Refunds {
				byMethod[r.Method] += r.Amount
			}
			if byMethod["loyalty_points"] != 10 || byMethod[method] != 45 || len(byMethod) != 2 {
				t.Fatalf("refunds %+v, want 10 as points and 45 by %s", out.Refunds, method)
			}
			if len(loyalty.restores) != 1 || loyalty.restores[0].points != 1000 {
				t.Fatalf("points given back: %+v", loyalty.restores)
			}
		})
	}
}

// An exchange holds only money as exchange credit: the points share goes back
// as points first, since credit not spent on the replacement is later paid
// out as money.
func TestAllocateReturnRefund_ExchangeHoldsNoPoints(t *testing.T) {
	for name, req := range map[string]ProcessReturnRequest{
		"exchange_credit method":            {RefundMethod: exchangeCreditTender},
		"exchange held, rest in cash":       {RefundMethod: "cash", ExchangeCredit: 55},
		"original_payment with an exchange": {RefundMethod: refundOriginalPayment, ExchangeCredit: 20},
	} {
		t.Run(name, func(t *testing.T) {
			h := newReturnHarness(t, permissiveAuthPort{})
			h.seedSale(
				map[string]any{"payment_method": "cash", "amount": 100.0},
				map[string]any{"payment_method": "loyalty_points", "amount": 10.0},
			)
			ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
			sale := listRows(t, h, "Sale", map[string]any{"id": "s1"})[0]
			sale["customer_id"] = "cust-1"
			_, out, err := h.svc.allocateReturnRefund(ctx, crud.NewCRUDPort(h.repo), "t1", "c1", sale, req, 55)
			if err != nil {
				t.Fatal(err)
			}
			byMethod := map[string]float64{}
			for _, r := range out {
				byMethod[r.Method] += r.Amount
			}
			if byMethod["loyalty_points"] != 10 || byMethod[exchangeCreditTender]+byMethod["cash"] != 45 {
				t.Fatalf("refunds %+v, want 10 as points and 45 as money", out)
			}
		})
	}
}
