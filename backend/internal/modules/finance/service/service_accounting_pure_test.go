package service

import (
	"testing"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

func TestIsDisbursementPayment(t *testing.T) {
	if !isDisbursementPayment(&financetypes.Payment{Direction: "out"}) {
		t.Fatal("an outgoing payment is a disbursement")
	}
	if isDisbursementPayment(&financetypes.Payment{Direction: "in", SupplierID: "sup-1"}) {
		t.Fatal("an incoming payment is not a disbursement")
	}
}

func TestPaymentMethodPostingSymbol(t *testing.T) {
	for method, want := range map[string]string{"cash": "cash", "card": "card_clearing", "bank_transfer": "bank", "cheque": "bank"} {
		if got, err := paymentMethodPostingSymbol(method); err != nil || got != want {
			t.Errorf("%s = %q %v, want %s", method, got, err, want)
		}
	}
	if _, err := paymentMethodPostingSymbol("store_credit"); err == nil {
		t.Error("store credit is not a cash, card or bank payment")
	}
}

func TestFinanceServiceCoverage_LedgerEntriesBalance(t *testing.T) {
	entries := buildSalesInvoiceLedgerEntries("t1", "c1", 100, 0, "INV-1", "cust-1", "ar-1", "rev-1", "")
	if len(entries) != 2 || entries[0].Debit != entries[1].Credit {
		t.Fatalf("unbalanced ledger entries: %+v", entries)
	}
}

func TestBuildSalesInvoiceLedgerEntries(t *testing.T) {
	entries := buildSalesInvoiceLedgerEntries("t1", "c1", 100, 0, "INV-1", "cust-1", "ar-1", "rev-1", "")
	if len(entries) != 2 || entries[0].Debit != 100 || entries[1].Credit != 100 {
		t.Fatalf("entries=%+v", entries)
	}
}

// BWC-511: auto-generated invoice journals must remain double-entry balanced.
func TestBuildSalesInvoiceLedgerEntries_BalancedDebitCredit_BWC511(t *testing.T) {
	entries := buildSalesInvoiceLedgerEntries("t1", "c1", 123.45, 0, "INV-9", "cust-1", "ar-1", "rev-1", "")
	var debit, credit float64
	for _, e := range entries {
		debit += e.Debit
		credit += e.Credit
	}
	if debit != credit || debit != 123.45 {
		t.Fatalf("unbalanced journal entries debit=%v credit=%v", debit, credit)
	}
}

func TestBuildPurchaseInvoiceLedgerEntries(t *testing.T) {
	entries := buildPurchaseInvoiceLedgerEntries("t1", "c1", 200, "PI-1", "sup-1", "ap-1", "exp-1", "expense")
	if len(entries) != 2 || entries[0].Debit != 200 {
		t.Fatalf("entries=%+v", entries)
	}
}
