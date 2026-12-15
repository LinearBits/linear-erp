package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

func TestAccountAndTaxResponseHelpers(t *testing.T) {
	if got := autoJournalDescription("invoice", "INV-1"); got != "Auto-generated journal for invoice INV-1" {
		t.Fatalf("autoJournalDescription = %q", got)
	}
	debit := types.TransactionLedger{Debit: 5}
	applyLedgerEntrySide(&debit)
	if debit.TransactionType != "debit" || debit.Amount != 5 {
		t.Fatalf("applyLedgerEntrySide debit = %#v", debit)
	}
	credit := types.TransactionLedger{Credit: 3}
	applyLedgerEntrySide(&credit)
	if credit.TransactionType != "credit" || credit.Amount != 3 {
		t.Fatalf("applyLedgerEntrySide credit = %#v", credit)
	}
	payload := autoJournalEventPayload("invoice", "j1", "Invoice", "INV-1")
	if payload["journal_id"] != "j1" || payload["ref_num"] != "INV-1" {
		t.Fatalf("autoJournalEventPayload = %#v", payload)
	}
}
