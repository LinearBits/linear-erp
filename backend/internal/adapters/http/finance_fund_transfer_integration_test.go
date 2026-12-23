//go:build integration

package http_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// A payment goes to the account it names; one that names none still goes to
// the posting account of its method. Voiding it takes the money out of the
// same account, and a posted payment's account cannot be edited.
func TestPaymentNamesItsMoneyAccount(t *testing.T) {
	f := newCashFixture(t)
	savings := f.addAccount("1015", "Savings account", "asset", "cash")
	card := f.addAccount("2050-CC", "Company credit card", "liability", "credit_card")
	customer := f.create("Customer", map[string]any{"full_name": "Payer"})
	supplier := f.create("Vendor", map[string]any{"name": "Supplier"})

	pay := func(row map[string]any) (map[string]any, error) {
		row["status"], row["paid_at"] = "completed", "2026-03-02T00:00:00Z"
		return f.fin.Payments().Create(f.ctx, row)
	}
	usual, err := pay(map[string]any{"payment_type": "receipt", "customer_id": customer, "amount": 40.0, "payment_method": "bank_transfer"})
	f.must("receipt without an account", err)
	if usual["payment_account_id"] != nil {
		t.Fatalf("a payment without an account names %v", usual["payment_account_id"])
	}
	f.wantBalance("a payment without an account", "1010", 40)

	named, err := pay(map[string]any{"payment_type": "receipt", "customer_id": customer, "amount": 100.0, "payment_method": "cheque",
		"payment_account_id": "1015", "reference_number": "CHQ-77"})
	f.must("receipt into savings", err)
	if named["payment_account_id"] != savings {
		t.Fatalf("the payment keeps %v, want the account's id %s", named["payment_account_id"], savings)
	}
	f.wantBalance("receipt into savings", "1015", 100)
	f.wantBalance("receipt into savings leaves the bank alone", "1010", 40)

	_, err = pay(map[string]any{"payment_type": "disbursement", "supplier_id": supplier, "amount": 30.0, "payment_method": "card", "payment_account_id": card})
	f.must("pay a supplier with the company card", err)
	f.wantBalance("paid with the company card", "2050-CC", -30)
	f.wantBalance("paid with the company card leaves card clearing alone", "1030", 0)

	for name, row := range map[string]map[string]any{
		"an expense account":        {"payment_type": "receipt", "customer_id": customer, "amount": 1.0, "payment_method": "cash", "payment_account_id": "6700"},
		"receivables":               {"payment_type": "receipt", "customer_id": customer, "amount": 1.0, "payment_method": "cash", "payment_account_id": "1100"},
		"a credit card for receipt": {"payment_type": "receipt", "customer_id": customer, "amount": 1.0, "payment_method": "card", "payment_account_id": card},
		"an unknown account":        {"payment_type": "receipt", "customer_id": customer, "amount": 1.0, "payment_method": "cash", "payment_account_id": uuid.NewString()},
	} {
		if _, err := pay(row); !apperr.IsBadRequest(err) {
			t.Errorf("%s: err = %v, want a refusal", name, err)
		}
	}

	keyed := func(account any) (map[string]any, error) {
		return pay(map[string]any{"payment_type": "receipt", "customer_id": customer, "amount": 25.0, "payment_method": "bank_transfer",
			"payment_account_id": account, "idempotency_key": "receipt-1"})
	}
	first, err := keyed("1015")
	f.must("receipt with a key", err)
	again, err := keyed(savings)
	f.must("the same receipt sent again", err)
	if again["id"] != first["id"] {
		t.Fatalf("the receipt sent again is %v, want %v", again["id"], first["id"])
	}
	if _, err := keyed("1010"); !apperr.IsConflict(err) {
		t.Fatalf("the same key into another account: %v", err)
	}
	f.wantBalance("a receipt sent three times", "1015", 125)
	_, err = f.fin.VoidPaymentAccounting(f.ctx, financetypes.VoidPaymentAccountingRequest{PaymentID: crud.Stringify(first["id"]), Reason: "a test of the key"})
	f.must("void the keyed receipt", err)

	id := crud.Stringify(named["id"])
	if _, err := f.fin.Payments().Update(f.ctx, id, map[string]any{"payment_account_id": f.account("1010")}); !apperr.IsConflict(err) {
		t.Fatalf("moving a posted payment to another account: %v", err)
	}
	_, err = f.fin.VoidPaymentAccounting(f.ctx, financetypes.VoidPaymentAccountingRequest{PaymentID: id, Reason: "bounced"})
	f.must("void the receipt", err)
	f.wantBalance("voided receipt", "1015", 0)
	f.wantBalance("voided receipt leaves the bank alone", "1010", 40)
	f.balanced()

	// A pending payment can still change its account, and posts to the last one.
	draft, err := f.fin.Payments().Create(f.ctx, map[string]any{"payment_type": "receipt", "customer_id": customer, "amount": 12.0,
		"payment_method": "cash", "status": "pending", "payment_account_id": savings})
	f.must("pending receipt", err)
	_, err = f.fin.Payments().Update(f.ctx, crud.Stringify(draft["id"]), map[string]any{"payment_account_id": "1020", "status": "completed", "paid_at": "2026-03-03T00:00:00Z"})
	f.must("complete it into petty cash", err)
	f.wantBalance("completed into petty cash", "1020", 12)
}

// Money moved between two own accounts posts one balanced journal with its
// fee, once per idempotency key, and voiding it puts both accounts back.
func TestTransferFundsAndVoid(t *testing.T) {
	f := newCashFixture(t)
	req := map[string]any{
		"from_account_id": f.account("1010"), "to_account_id": "1040", "amount": 200, "fee_amount": 3.5,
		"date": "2026-03-05", "reference": "ATM 14:02", "idempotency_key": "trf-1",
	}
	var first, again financetypes.FundTransfer
	f.must("transfer", f.call(f.ctx, "transferFunds", req, &first))
	if first.TransferNumber != "TRF-000001" || first.Currency != "USD" || first.FeeAccountID != f.account("6700") || first.AlreadyRecorded {
		t.Fatalf("transfer = %+v", first)
	}
	f.wantBalance("transfer", "1010", -203.5)
	f.wantBalance("transfer", "1040", 200)
	f.wantBalance("transfer", "6700", 3.5)
	f.must("repeat", f.call(f.ctx, "transferFunds", req, &again))
	if !again.AlreadyRecorded || again.ID != first.ID || again.JournalID != first.JournalID {
		t.Fatalf("a repeated transfer = %+v", again)
	}
	f.wantBalance("repeated transfer", "1040", 200)
	req["amount"] = 201
	if err := f.call(f.ctx, "transferFunds", req, nil); !apperr.IsConflict(err) {
		t.Fatalf("the key of another transfer: %v", err)
	}
	req["amount"], req["to_account_id"] = 200, "1000"
	if err := f.call(f.ctx, "transferFunds", req, nil); !apperr.IsConflict(err) {
		t.Fatalf("the key of a transfer into another account: %v", err)
	}
	req["to_account_id"] = "1040"
	for field, value := range map[string]any{"fee_account_id": "6500", "date": "2026-03-04", "reference": "ATM 15:10"} {
		if err := f.call(f.ctx, "transferFunds", with(req, field, value), nil); !apperr.IsConflict(err) {
			t.Fatalf("the key of a transfer with another %s: %v", field, err)
		}
	}

	// The list a person reads: the transfer is there, for this company only.
	rows, _, err := f.crud.List(f.ctx, "FundTransfer", map[string]any{"from_account_id": f.account("1010")}, 10, 0)
	f.must("list transfers", err)
	if len(rows) != 1 || rows[0]["transfer_number"] != "TRF-000001" {
		t.Fatalf("transfers = %+v", rows)
	}

	void := map[string]any{"transfer_id": first.ID, "reason": "typed the wrong amount"}
	other := newCashFixture(t)
	if err := other.call(other.ctx, "voidFundTransfer", void, nil); !apperr.IsNotFound(err) {
		t.Fatalf("another tenant voids the transfer: %v", err)
	}
	if err := f.call(f.as(f.tenantID, uuid.NewString(), "it-accountant"), "voidFundTransfer", void, nil); err == nil {
		t.Fatal("another company voids the transfer")
	}
	if rows, _, err := other.crud.List(other.ctx, "FundTransfer", map[string]any{}, 10, 0); err != nil || len(rows) != 0 {
		t.Fatalf("another tenant's list = %+v, %v", rows, err)
	}
	var voided financetypes.FundTransfer
	f.must("void", f.call(f.ctx, "voidFundTransfer", void, &voided))
	if voided.Status != "voided" || voided.VoidJournalID == "" {
		t.Fatalf("voided = %+v", voided)
	}
	f.must("void again", f.call(f.ctx, "voidFundTransfer", void, &voided))
	for _, code := range []string{"1010", "1040", "6700"} {
		f.wantBalance("voided transfer", code, 0)
	}
	if n := f.count(`SELECT COUNT(*) FROM journals WHERE tenant_id = $1 AND reference_type = 'fund_transfer'`, f.tenantID); n != 2 {
		t.Fatalf("journals of the transfer = %d, want it and its reversal", n)
	}
	if n := f.count(`SELECT COUNT(*) FROM audit_logs WHERE tenant_id = $1 AND entity_type = 'FundTransfer'`, f.tenantID); n != 2 {
		t.Fatalf("audit rows = %d, want one per change", n)
	}
	f.balanced()

	f.lockPeriod("January", "2026-01-01", "2026-01-31")
	for name, change := range map[string]map[string]any{
		"the same account":   {"to_account_id": f.account("1010")},
		"receivables":        {"to_account_id": "1100"},
		"an expense account": {"from_account_id": "6700"},
		"no key":             {"idempotency_key": ""},
		"a negative fee":     {"fee_amount": -1},
		"half a cent":        {"amount": 10.005},
		"tomorrow":           {"date": time.Now().UTC().AddDate(0, 0, 2).Format(time.DateOnly)},
		"a locked period":    {"date": "2026-01-10"},
		"a revenue fee":      {"fee_account_id": "4900"},
	} {
		bad := map[string]any{"from_account_id": f.account("1010"), "to_account_id": "1040", "amount": 10, "fee_amount": 1,
			"date": "2026-03-05", "idempotency_key": "bad-" + name}
		for k, v := range change {
			bad[k] = v
		}
		if err := f.call(f.ctx, "transferFunds", bad, nil); !apperr.IsBadRequest(err) && !apperr.IsConflict(err) {
			t.Errorf("%s: err = %v, want a refusal", name, err)
		}
	}
	if n := f.count(`SELECT COUNT(*) FROM fund_transfers WHERE tenant_id = $1`, f.tenantID); n != 1 {
		t.Fatalf("refused transfers left rows: %d", n)
	}
}

// A transfer dated in a period locked since is voided with a reversal dated
// today: the locked month keeps its balances.
func TestVoidFundTransferOfLockedPeriod(t *testing.T) {
	f := newCashFixture(t)
	var trf financetypes.FundTransfer
	f.must("transfer", f.call(f.ctx, "transferFunds", map[string]any{"from_account_id": "1010", "to_account_id": "1000",
		"amount": 50, "date": "2026-02-10", "idempotency_key": "k"}, &trf))
	f.lockPeriod("February", "2026-02-01", "2026-02-28")
	f.must("void", f.call(f.ctx, "voidFundTransfer", map[string]any{"transfer_id": trf.ID, "reason": "duplicate"}, nil))
	if n := f.count(`SELECT COUNT(*) FROM journals WHERE tenant_id = $1 AND reference_id = $2 AND journal_date <= '2026-02-28'`, f.tenantID, trf.ID); n != 1 {
		t.Fatalf("journals dated in the locked month = %d, want the original only", n)
	}
	f.wantBalance("voided", "1000", 0)
}

// Money changed into another currency: each side is worth its own rate of the
// day, and what the bank kept in its rate is an exchange loss.
func TestTransferFundsBetweenCurrencies(t *testing.T) {
	f := newCashFixture(t)
	euros := f.addAccount("1016", "Euro account", "asset", "cash")
	req := map[string]any{"from_account_id": "1010", "to_account_id": euros, "amount": 125, "received_currency": "EUR",
		"received_amount": 98, "date": "2026-03-05", "idempotency_key": "fx-1"}
	if err := f.call(f.ctx, "transferFunds", req, nil); !apperr.IsBadRequest(err) {
		t.Fatalf("without a rate: %v", err)
	}
	_, err := f.db.Exec(f.raw, `INSERT INTO exchange_rates (id, tenant_id, company_id, from_currency, to_currency, rate, effective_date)
		VALUES ($1, $2, $3, 'EUR', 'USD', 1.25, '2026-03-01')`, uuid.NewString(), f.tenantID, f.companyID)
	f.must("seed rate", err)
	f.must("buy euros", f.call(f.ctx, "transferFunds", req, nil))
	f.wantBalance("bought euros", "1010", -125)
	f.wantBalance("bought euros", "1016", 122.5)
	f.wantBalance("bought euros", "6950", 2.5)
	f.must("sell euros", f.call(f.ctx, "transferFunds", map[string]any{"from_account_id": euros, "to_account_id": "1010", "amount": 98,
		"currency": "EUR", "received_currency": "USD", "received_amount": 124, "fee_amount": 2, "date": "2026-03-06", "idempotency_key": "fx-2"}, nil))
	f.wantBalance("sold euros", "1016", -2.5)
	f.wantBalance("sold euros", "1010", -1)
	f.wantBalance("sold euros", "6700", 2.5)
	f.wantBalance("sold euros", "6950", 1)
	delete(req, "received_amount")
	req["idempotency_key"] = "fx-3"
	if err := f.call(f.ctx, "transferFunds", req, nil); !apperr.IsBadRequest(err) {
		t.Fatalf("no received amount between currencies: %v", err)
	}
	f.balanced()
}

// One transfer sent twice at the same moment, and voided twice at the same
// moment, moves the money once each time.
func TestTransferFundsConcurrently(t *testing.T) {
	f := newCashFixture(t)
	both := func(name string, payload func(i int) map[string]any) []error {
		return f.atOnce(4, func(i int) error { return f.call(f.ctx, name, payload(i), nil) })
	}
	for _, err := range both("transferFunds", func(int) map[string]any {
		return map[string]any{"from_account_id": "1010", "to_account_id": "1000", "amount": 75, "date": "2026-03-05", "idempotency_key": "once"}
	}) {
		f.must("concurrent transfer", err)
	}
	f.wantBalance("sent at once", "1000", 75)
	for _, err := range both("transferFunds", func(i int) map[string]any {
		return map[string]any{"from_account_id": "1010", "to_account_id": "1000", "amount": 5, "date": "2026-03-05", "idempotency_key": fmt.Sprintf("own-%d", i)}
	}) {
		f.must("different transfers at once", err)
	}
	f.wantBalance("four different transfers", "1000", 95)
	if n := f.count(`SELECT COUNT(DISTINCT transfer_number) FROM fund_transfers WHERE tenant_id = $1`, f.tenantID); n != 5 {
		t.Fatalf("transfer numbers = %d, want 5", n)
	}
	var id string
	f.must("transfer id", f.db.QueryRow(f.raw, `SELECT id FROM fund_transfers WHERE tenant_id = $1 AND amount = 75`, f.tenantID).Scan(&id))
	for _, err := range both("voidFundTransfer", func(int) map[string]any { return map[string]any{"transfer_id": id, "reason": "twice"} }) {
		f.must("concurrent void", err)
	}
	f.wantBalance("voided at once", "1000", 20)
	f.balanced()
}
