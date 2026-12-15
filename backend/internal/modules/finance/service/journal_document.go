package service

import (
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

func autoJournalDescription(journalType, refNum string) string {
	return "Auto-generated journal for " + journalType + " " + refNum
}

func applyLedgerEntrySide(entry *types.TransactionLedger) {
	if entry.Debit > 0 {
		entry.TransactionType = "debit"
		entry.Amount = entry.Debit
		return
	}
	if entry.Credit > 0 {
		entry.TransactionType = "credit"
		entry.Amount = entry.Credit
	}
}

func autoJournalEventPayload(journalType, journalID, entityName, refNum string) map[string]any {
	return map[string]any{
		"journal_type": journalType,
		"journal_id":   journalID,
		"entity_name":  entityName,
		"ref_num":      refNum,
	}
}
