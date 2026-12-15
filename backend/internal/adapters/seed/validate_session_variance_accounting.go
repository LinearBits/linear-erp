package seed

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
)

func loadOptionalFinanceSeedRows(seedDataDir, profile, file string) ([]map[string]any, error) {
	data, err := readMergedFile(seedDataDir, profile, file)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: read: %w", file, err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("%s: invalid JSON: %w", file, err)
	}
	return rows, nil
}

func validateSessionVarianceAccounting(seedDataDir, profile string) error {
	sessions, err := loadOptionalFinanceSeedRows(seedDataDir, profile, "pos/cashier_sessions.json")
	if err != nil || len(sessions) == 0 {
		return err
	}
	movements, err := loadOptionalFinanceSeedRows(seedDataDir, profile, "pos/cash_movements.json")
	if err != nil {
		return err
	}
	journals, err := loadOptionalFinanceSeedRows(seedDataDir, profile, "finance/journals.json")
	if err != nil {
		return err
	}
	ledgers, err := loadOptionalFinanceSeedRows(seedDataDir, profile, "finance/transaction_ledgers.json")
	if err != nil {
		return err
	}
	posting, err := loadOptionalFinanceSeedRows(seedDataDir, profile, "finance/posting_accounts.json")
	if err != nil {
		return err
	}
	accountByScopeSymbol := map[string]string{}
	for _, row := range posting {
		key := strVal(row["tenant_id"]) + "|" + strVal(row["company_id"]) + "|" + strVal(row["symbol"])
		accountByScopeSymbol[key] = strVal(row["account_id"])
	}
	movementsBySession := map[string][]map[string]any{}
	for _, row := range movements {
		if strVal(row["reference_type"]) == "session_variance" && row["deleted_at"] == nil {
			movementsBySession[strVal(row["reference_id"])] = append(movementsBySession[strVal(row["reference_id"])], row)
		}
	}
	journalsBySession := map[string][]map[string]any{}
	ledgerByJournal := map[string][]map[string]any{}
	for _, row := range journals {
		if strVal(row["reference_type"]) == "pos_session_variance" && row["deleted_at"] == nil {
			journalsBySession[strVal(row["reference_id"])] = append(journalsBySession[strVal(row["reference_id"])], row)
		}
	}
	for _, row := range ledgers {
		ledgerByJournal[strVal(row["journal_id"])] = append(ledgerByJournal[strVal(row["journal_id"])], row)
	}
	seenSessions := map[string]bool{}
	for _, session := range sessions {
		id := strVal(session["id"])
		if session["variance"] == nil {
			continue
		}
		variance, ok := floatVal(session["variance"])
		if !ok || variance == 0 {
			continue
		}
		seenSessions[id] = true
		amount := math.Abs(variance)
		if len(movementsBySession[id]) != 1 || len(journalsBySession[id]) != 1 {
			return fmt.Errorf("cashier_sessions.json: id=%s: nonzero variance requires one cash movement and one journal", id)
		}
		journal := journalsBySession[id][0]
		journalID := strVal(journal["id"])
		debitTotal, debitOK := floatVal(journal["total_debit"])
		creditTotal, creditOK := floatVal(journal["total_credit"])
		if strVal(journal["status"]) != "posted" || journal["total_debit"] == nil || journal["total_credit"] == nil || !debitOK || !creditOK ||
			debitTotal != amount || creditTotal != amount ||
			strVal(journal["tenant_id"]) != strVal(session["tenant_id"]) ||
			strVal(journal["company_id"]) != strVal(session["company_id"]) {
			return fmt.Errorf("finance/journals.json: id=%s: session variance journal has wrong status, scope, or amount", journalID)
		}
		lines := ledgerByJournal[journalID]
		if len(lines) != 2 {
			return fmt.Errorf("finance/transaction_ledgers.json: journal_id=%s: variance journal requires two ledger lines", journalID)
		}
		prefix := strVal(session["tenant_id"]) + "|" + strVal(session["company_id"]) + "|"
		cashAccount := accountByScopeSymbol[prefix+"cash"]
		overShortAccount := accountByScopeSymbol[prefix+"cash_over_short"]
		if cashAccount == "" || overShortAccount == "" {
			return fmt.Errorf("finance/posting_accounts.json: session_id=%s: cash posting accounts are missing", id)
		}
		debitAccount, creditAccount := cashAccount, overShortAccount
		if variance < 0 {
			debitAccount, creditAccount = overShortAccount, cashAccount
		}
		debitFound, creditFound := false, false
		for _, line := range lines {
			debit, debitOK := floatVal(line["debit"])
			credit, creditOK := floatVal(line["credit"])
			if line["debit"] == nil || line["credit"] == nil || !debitOK || !creditOK || strVal(line["tenant_id"]) != strVal(session["tenant_id"]) ||
				strVal(line["company_id"]) != strVal(session["company_id"]) || strVal(line["status"]) != "posted" {
				return fmt.Errorf("finance/transaction_ledgers.json: journal_id=%s: invalid variance ledger scope or status", journalID)
			}
			if strVal(line["account_id"]) == debitAccount && debit == amount && credit == 0 {
				debitFound = true
			} else if strVal(line["account_id"]) == creditAccount && debit == 0 && credit == amount {
				creditFound = true
			} else {
				return fmt.Errorf("finance/transaction_ledgers.json: journal_id=%s: variance ledger amount or account is wrong", journalID)
			}
		}
		if !debitFound || !creditFound {
			return fmt.Errorf("finance/transaction_ledgers.json: journal_id=%s: variance ledger is incomplete", journalID)
		}
	}
	for sessionID := range journalsBySession {
		if !seenSessions[sessionID] {
			return fmt.Errorf("finance/journals.json: session_id=%s: variance journal has no nonzero counted session", sessionID)
		}
	}
	return nil
}
