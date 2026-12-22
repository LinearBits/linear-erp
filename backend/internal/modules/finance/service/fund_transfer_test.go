package service

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

func TestTransferAmountsPerCurrency(t *testing.T) {
	valid := types.TransferFundsRequest{FromAccountID: "a", ToAccountID: "b", Amount: 100, IdempotencyKey: "k"}
	with := func(change func(*types.TransferFundsRequest)) types.TransferFundsRequest {
		req := valid
		change(&req)
		return req
	}
	for name, tc := range map[string]struct {
		req      types.TransferFundsRequest
		received float64
		currency string
		refusal  string
	}{
		"same currency arrives in full": {req: valid, received: 100, currency: "KWD"},
		"named base currency":           {req: with(func(r *types.TransferFundsRequest) { r.Currency = " kwd " }), received: 100, currency: "KWD"},
		"three decimals in dinars":      {req: with(func(r *types.TransferFundsRequest) { r.Amount = 1.125 }), received: 1.125, currency: "KWD"},
		"three decimals in dollars":     {req: with(func(r *types.TransferFundsRequest) { r.Amount, r.Currency = 1.125, "USD" }), refusal: "minor units"},
		"another currency": {req: with(func(r *types.TransferFundsRequest) { r.ReceivedCurrency, r.ReceivedAmount = "USD", 325.5 }),
			received: 325.5, currency: "KWD"},
		"another currency, no amount": {req: with(func(r *types.TransferFundsRequest) { r.ReceivedCurrency = "USD" }), refusal: "Enter the USD amount"},
		"less arrives, same currency": {req: with(func(r *types.TransferFundsRequest) { r.ReceivedAmount = 97 }), refusal: "as the fee"},
	} {
		t.Run(name, func(t *testing.T) {
			in, err := parseTransferRequest(tc.req)
			if err != nil {
				t.Fatal(err)
			}
			err = in.inBase("KWD")
			if tc.refusal != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refusal) {
					t.Fatalf("err = %v, want %q", err, tc.refusal)
				}
				return
			}
			if err != nil || in.received != tc.received || in.currency != tc.currency {
				t.Fatalf("transfer = %+v, %v; want %v received", in, err, tc.received)
			}
		})
	}
}

// Every use of money accounts has its own set, and the accounts an expense is
// paid from stay cash and bank.
func TestMoneyAccountSetsStayApart(t *testing.T) {
	account := func(accountType, subtype string) map[string]any {
		return map[string]any{"account_type": accountType, "account_subtype": subtype}
	}
	card, clearing := account("liability", "credit_card"), account("Asset", " Card_Clearing ")
	if !transferAccounts.has(card) || !disbursementAccounts.has(card) || receiptAccounts.has(card) {
		t.Error("a company credit card is paid from and transferred to, never paid into by a customer")
	}
	if !transferAccounts.has(clearing) || !receiptAccounts.has(clearing) {
		t.Error("card clearing takes receipts and transfers whatever the case of its subtype")
	}
	for _, other := range []map[string]any{account("asset", "accounts_receivable"), account("expense", "cash"), account("asset", "credit_card"), account("asset", "")} {
		if transferAccounts.has(other) {
			t.Errorf("%v takes transfers", other)
		}
	}
	if len(expensePaymentAccountSubtypes) != 2 || !expensePaymentAccountSubtypes["cash"] || !expensePaymentAccountSubtypes["bank"] {
		t.Errorf("expenses are paid from %v, want cash and bank only", expensePaymentAccountSubtypes)
	}
}
