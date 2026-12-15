package service

import (
	"errors"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// exchangeReturn books a return whose 40 of exchange credit no exchange sale
// spent (the replacement sale failed after the return committed) and 15 cash.
func exchangeReturn(t *testing.T, h *returnHarness) string {
	t.Helper()
	h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
	h.returns.resp = oneLineValidation(55, 5)
	out, err := h.svc.ProcessReturn(testutil.ScopedContext(t, "t1", "c1", "u1", "admin"), ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "exch", ExchangeCredit: 40, RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.ReturnID
}

func storedRefunds(t *testing.T, h *returnHarness, returnID string) map[string]float64 {
	t.Helper()
	rows := listRows(t, h, "Return", map[string]any{"id": returnID})
	if len(rows) != 1 {
		t.Fatalf("returns = %d", len(rows))
	}
	out := map[string]float64{}
	for _, refund := range returnRefundTendersOf(asObject(rows[0]["raw_payload"])) {
		out[refund.Method] += refund.Amount
	}
	return out
}

// The stranded credit is paid out of the drawer once: its own cash movement
// (not the return's), the exchange-credit payment cancelled, the return's
// refunds rewritten, and the ledger entry that clears the credit.
func TestRefundExchangeCredit_PaysTheUnspentCreditInCashOnce(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	returnID := exchangeReturn(t, h)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	cashBefore, journalsBefore := len(h.cash.calls), len(h.post.entries)

	held, err := h.svc.GetSaleExchangeCredit(ctx, SaleExchangeCreditRequest{SaleID: "s1"})
	if err != nil || len(held.Credits) != 1 || held.Credits[0].ReturnID != returnID || held.Credits[0].Amount != 40 || held.Total != 40 || !held.HasCustomer {
		t.Fatalf("exchange credit held = %+v, err %v; want the return's 40", held, err)
	}

	out, err := h.svc.RefundExchangeCredit(ctx, RefundExchangeCreditRequest{
		ReturnID: returnID, RefundMethod: "cash", RegisterID: "reg-1", SessionID: "sess-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.NetRefund != 40 || len(out.Refunds) != 1 || out.Refunds[0].Method != "cash" || out.Refunds[0].Amount != 40 {
		t.Fatalf("refund = %+v", out)
	}
	if len(h.cash.calls) != cashBefore+1 {
		t.Fatalf("drawer movements = %d, want one more than %d", len(h.cash.calls), cashBefore)
	}
	movement := h.cash.calls[len(h.cash.calls)-1]
	if movement.Amount != 40 || movement.Type != "refund" || movement.IdempotencyKey == "return-cash:"+returnID ||
		!strings.Contains(movement.IdempotencyKey, returnID) {
		t.Fatalf("drawer movement = %+v, want 40 out under a key of its own", movement)
	}
	if got := storedRefunds(t, h, returnID); got["cash"] != 55 || got[exchangeCreditTender] != 0 || len(got) != 1 {
		t.Fatalf("return refunds = %v, want 55 cash and no exchange credit", got)
	}
	// The payment that said "credit applied to the exchange sale" no longer counts.
	var exchangePayments, cashRefunds float64
	for _, p := range listRows(t, h, "Payment", map[string]any{"reference_id": "s1", "payment_type": paymentTypeReturnRefund}) {
		if crud.Stringify(p["status"]) == "cancelled" {
			continue
		}
		switch crud.Stringify(p["payment_method"]) {
		case exchangeCreditTender:
			exchangePayments += conv.ToFloat64(p["amount"])
		case "cash":
			cashRefunds += conv.ToFloat64(p["amount"])
		}
	}
	if exchangePayments != 0 || cashRefunds != 55 {
		t.Fatalf("refund payments: exchange credit %v, cash %v; want 0 and 55", exchangePayments, cashRefunds)
	}
	if len(h.post.entries) != journalsBefore+1 {
		t.Fatalf("journals = %d, want one more than %d", len(h.post.entries), journalsBefore)
	}
	entry := h.post.entries[len(h.post.entries)-1]
	var debit, credit float64
	for _, l := range entry.Lines {
		switch l.AccountID {
		case saleAcctUndeposited:
			debit += l.Debit
		case saleAcctCash:
			credit += l.Credit
		}
	}
	if debit != 40 || credit != 40 || len(entry.Lines) != 2 {
		t.Fatalf("journal lines = %+v, want Dr undeposited 40 / Cr cash 40", entry.Lines)
	}

	// Nothing is left: the sale reports no credit, and asking again refunds nothing more.
	if after, err := h.svc.GetSaleExchangeCredit(ctx, SaleExchangeCreditRequest{SaleID: "s1"}); err != nil || len(after.Credits) != 0 || after.Total != 0 {
		t.Fatalf("exchange credit after the refund = %+v, err %v", after, err)
	}
	_, err = h.svc.RefundExchangeCredit(ctx, RefundExchangeCreditRequest{
		ReturnID: returnID, RefundMethod: "cash", RegisterID: "reg-1", SessionID: "sess-1",
	})
	if apperr.HTTPStatus(err) != 409 || len(h.cash.calls) != cashBefore+1 {
		t.Fatalf("second refund: err = %v, drawer movements = %d", err, len(h.cash.calls))
	}
}

// As store credit it goes to the sale's customer, recorded apart from any
// store credit the return itself issued.
func TestRefundExchangeCredit_AsStoreCredit(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	h.repo.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1", "full_name": "Ada", "store_credit_balance": 0.0})
	returnID := exchangeReturn(t, h)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")

	out, err := h.svc.RefundExchangeCredit(ctx, RefundExchangeCreditRequest{ReturnID: returnID, RefundMethod: "store_credit"})
	if err != nil {
		t.Fatal(err)
	}
	if out.NetRefund != 40 || len(out.Refunds) != 1 || out.Refunds[0].Method != "store_credit" {
		t.Fatalf("refund = %+v", out)
	}
	customer := listRows(t, h, "Customer", map[string]any{"id": "cust-1"})[0]
	if conv.ToFloat64(customer["store_credit_balance"]) != 40 {
		t.Fatalf("store credit balance = %v, want 40", customer["store_credit_balance"])
	}
	if got := storedRefunds(t, h, returnID); got["store_credit"] != 40 || got["cash"] != 15 || got[exchangeCreditTender] != 0 {
		t.Fatalf("return refunds = %v", got)
	}
}

// Credit an exchange sale already spent is not there to refund; only what is
// left is paid, and a cashier without refund authority needs a supervisor.
func TestRefundExchangeCredit_OnlyWhatIsLeftAndOnlyWithAuthority(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	returnID := exchangeReturn(t, h)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	ret := listRows(t, h, "Return", map[string]any{"id": returnID})[0]
	raw := asObject(ret["raw_payload"])
	setExchangeClaims(raw, []exchangeClaim{{SaleID: "s2", Amount: 25}}, 2)
	if _, err := h.repo.Update(ctx, "Return", returnID, map[string]any{"raw_payload": raw}); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []RefundExchangeCreditRequest{
		{ReturnID: returnID, RefundMethod: "card"},
		{ReturnID: returnID, RefundMethod: "original_payment"},
		{ReturnID: "", RefundMethod: "cash"},
	} {
		if _, err := h.svc.RefundExchangeCredit(ctx, bad); apperr.HTTPStatus(err) != 422 && apperr.HTTPStatus(err) != 400 {
			t.Fatalf("%+v: err = %v, want a validation refusal", bad, err)
		}
	}
	// Cash leaves a drawer: without the paying session it is refused.
	if _, err := h.svc.RefundExchangeCredit(ctx, RefundExchangeCreditRequest{ReturnID: returnID, RefundMethod: "cash"}); err == nil ||
		!strings.Contains(err.Error(), "open register session") {
		t.Fatalf("cash without a session: err = %v", err)
	}
	if _, err := h.svc.RefundExchangeCredit(ctx, RefundExchangeCreditRequest{ReturnID: "missing", RefundMethod: "cash"}); apperr.HTTPStatus(err) != 404 {
		t.Fatalf("unknown return: err = %v", err)
	}

	out, err := h.svc.RefundExchangeCredit(ctx, RefundExchangeCreditRequest{
		ReturnID: returnID, RefundMethod: "cash", RegisterID: "reg-1", SessionID: "sess-1",
	})
	if err != nil || out.NetRefund != 15 {
		t.Fatalf("refund = %+v, err = %v; want the 15 no sale claimed", out, err)
	}
	if got := storedRefunds(t, h, returnID); got[exchangeCreditTender] != 25 || got["cash"] != 30 {
		t.Fatalf("return refunds = %v, want 25 exchange credit (spent) and 30 cash", got)
	}

	cashier := newReturnHarness(t, returnCashierAuth{})
	cashierReturn := func() string {
		cashier.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
		cashier.repo.Seed("Return", map[string]any{
			"id": "r1", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1", "status": "completed",
			"return_number": "RET-000001", "total": 40.0,
			"raw_payload": map[string]any{"refunds": []any{map[string]any{"method": exchangeCreditTender, "amount": 40.0}}},
		})
		return "r1"
	}()
	_, err = cashier.svc.RefundExchangeCredit(ctx, RefundExchangeCreditRequest{
		ReturnID: cashierReturn, RefundMethod: "cash", RegisterID: "reg-1", SessionID: "sess-1",
	})
	if apperr.HTTPStatus(err) != 403 || len(cashier.cash.calls) != 0 {
		t.Fatalf("cashier without refund authority: err = %v, drawer movements = %d", err, len(cashier.cash.calls))
	}
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || asObject(appErr.Details)["reason"] != "approval_required" {
		t.Fatalf("refusal details = %+v, want approval_required", err)
	}
}

func TestProcessReturn_AcceptsExchangeCreditRefundMethod(t *testing.T) {
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")
	h := newReturnHarness(t, permissiveAuthPort{})
	h.returns.resp = oneLineValidation(25, 0)
	h.seedSale(map[string]any{"payment_method": "cash", "amount": 50.0})

	res, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "exch-method-1", RefundMethod: exchangeCreditTender,
		RegisterID: "reg-1", SessionID: "sess-1",
		Reason: "exchange", Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	})
	if err != nil {
		t.Fatalf("ProcessReturn(exchange_credit): %v", err)
	}
	if len(res.Refunds) != 1 || res.Refunds[0].Method != exchangeCreditTender || res.Refunds[0].Amount != 25 {
		t.Fatalf("refunds = %+v, want [{exchange_credit 25}]", res.Refunds)
	}
	held, err := h.svc.GetSaleExchangeCredit(ctx, SaleExchangeCreditRequest{SaleID: "s1"})
	if err != nil {
		t.Fatalf("GetSaleExchangeCredit: %v", err)
	}
	if held.Total != 25 || len(held.Credits) != 1 || held.Credits[0].ReturnID != res.ReturnID {
		t.Fatalf("held exchange credit = %+v, want total=25 return=%s", held, res.ReturnID)
	}
}
