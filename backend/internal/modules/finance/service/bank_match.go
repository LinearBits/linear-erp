package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// bankLineReference is the reference type of the journals a statement line
// posts: the fee or interest that explains it.
const bankLineReference = "bank_statement_line"

// maxMatchLines bounds the ledger lines of one match or one card payout.
const maxMatchLines = 1000

// markOffsetLines marks the unmatched lines of documents whose unmatched lines
// add up to nothing: a payment and its void, a journal and its reversal.
func markOffsetLines(decimals int, lists ...[]types.BankLedgerLine) {
	type total struct {
		minor int64
		lines int
	}
	totals := map[string]total{}
	each := func(fn func(*types.BankLedgerLine)) {
		for _, lines := range lists {
			for i := range lines {
				if lines[i].MatchedLineID == "" && lines[i].DocumentID != "" {
					fn(&lines[i])
				}
			}
		}
	}
	each(func(l *types.BankLedgerLine) {
		t := totals[l.DocumentID]
		totals[l.DocumentID] = total{t.minor + money.ToMinor(l.Amount, decimals), t.lines + 1}
	})
	each(func(l *types.BankLedgerLine) {
		t := totals[l.DocumentID]
		l.Offset = t.lines > 1 && t.minor == 0
	})
}

// loadStatementMatches fills the ledger lines each matched line is matched to.
func (s *DefaultService) loadStatementMatches(ctx context.Context, tenantID, companyID string, lines []types.BankStatementLine) error {
	var ids []string
	for _, l := range lines {
		if l.LedgerID != "" {
			ids = append(ids, l.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	matches, err := s.financeRepo.BankStatementMatches(ctx, tenantID, companyID, ids)
	if err != nil {
		return fmt.Errorf("list statement matches: %w", err)
	}
	for i := range lines {
		lines[i].Matches = matches[lines[i].ID]
	}
	return nil
}

// distinctIDs trims ids and drops the blank and repeated ones.
func distinctIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// MatchBankStatementLine reconciles a statement line with a posted ledger
// line on the same account for the same amount; each is matched once.
func (s *DefaultService) MatchBankStatementLine(ctx context.Context, req types.MatchBankStatementLineRequest) (*types.BankStatementLine, error) {
	if strings.TrimSpace(req.StatementLineID) == "" || strings.TrimSpace(req.LedgerID) == "" {
		return nil, apperr.Validation("statement_line_id and ledger_id are required")
	}
	return s.MatchBankStatementLines(ctx, types.MatchBankStatementLinesRequest{StatementLineID: req.StatementLineID, LedgerIDs: []string{req.LedgerID}})
}

// MatchBankStatementLines reconciles a statement line with the posted ledger
// lines on its account that make it up. What they differ from it by is posted
// to the account named for it, dated the statement line's day, and matched
// too, so the ledger lines of a match always add up to the statement line.
// The same match sent again answers with the first one.
func (s *DefaultService) MatchBankStatementLines(ctx context.Context, req types.MatchBankStatementLinesRequest) (*types.BankStatementLine, error) {
	ctx = s.ContextWithOp(ctx, "MatchBankStatementLines")
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	lineID, ledgerIDs := strings.TrimSpace(req.StatementLineID), distinctIDs(req.LedgerIDs)
	differenceAccount := strings.TrimSpace(req.DifferenceAccountID)
	switch {
	case lineID == "":
		return nil, apperr.Validation("statement_line_id is required")
	case len(ledgerIDs) == 0 && differenceAccount == "":
		return nil, apperr.Validation("Choose the ledger lines this statement line is, or the account to post it to.")
	case len(ledgerIDs) > maxMatchLines:
		return nil, apperr.Validation(fmt.Sprintf("one statement line is matched to at most %d ledger lines", maxMatchLines))
	}
	var out *types.BankStatementLine
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		line, err := s.lockStatementLine(txCtx, resolved, lineID)
		if err != nil {
			return err
		}
		if line.LedgerID != "" {
			out, err = s.repeatedMatch(txCtx, resolved, line, ledgerIDs, differenceAccount != "")
			return err
		}
		if err := s.statementLineOpen(txCtx, resolved, line); err != nil {
			return err
		}
		difference, decimals, err := s.matchDifference(txCtx, resolved, line, ledgerIDs)
		if err != nil {
			return err
		}
		differenceLedgerID := ""
		if difference != 0 {
			amount := money.FromMinor(difference, decimals)
			if differenceAccount == "" {
				return apperr.Validation(fmt.Sprintf("The amounts differ by %.*f: the statement line is %.*f, the ledger lines add up to %.*f. Choose an account for the difference.",
					decimals, amount, decimals, line.Amount, decimals, money.Round(line.Amount-amount, decimals)))
			}
			if differenceLedgerID, err = s.postStatementDifference(txCtx, resolved, line, differenceAccount, amount, strings.TrimSpace(req.DifferenceNote)); err != nil {
				return err
			}
			ledgerIDs = append(ledgerIDs, differenceLedgerID)
		}
		out, err = s.setStatementMatch(txCtx, resolved, line, ledgerIDs, differenceLedgerID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *DefaultService) lockStatementLine(ctx context.Context, scope tenant.ResolvedScope, id string) (*types.BankStatementLine, error) {
	line, err := s.financeRepo.LockBankStatementLine(ctx, scope.TenantID, scope.CompanyID, id)
	if err != nil {
		return nil, err
	}
	if line == nil {
		return nil, apperr.NotFound("BankStatementLine", id)
	}
	return line, nil
}

// repeatedMatch answers a match that is already made, when it asks for what
// is there: the same ledger lines, with or without a posted difference.
func (s *DefaultService) repeatedMatch(ctx context.Context, scope tenant.ResolvedScope, line *types.BankStatementLine, ledgerIDs []string, difference bool) (*types.BankStatementLine, error) {
	lines := []types.BankStatementLine{*line}
	if err := s.loadStatementMatches(ctx, scope.TenantID, scope.CompanyID, lines); err != nil {
		return nil, err
	}
	var selected []string
	posted := false
	for _, m := range lines[0].Matches {
		if m.Difference {
			posted = true
		} else {
			selected = append(selected, m.LedgerID)
		}
	}
	asked := slices.Sorted(slices.Values(ledgerIDs))
	slices.Sort(selected)
	if len(lines[0].Matches) == 0 || !slices.Equal(selected, asked) || posted && !difference {
		return nil, apperr.Conflict("the statement line is already matched; unmatch it first")
	}
	return &lines[0], nil
}

// matchDifference is the statement line less the ledger lines chosen for it,
// in minor units, once each of them is an unmatched posted line of its account.
func (s *DefaultService) matchDifference(ctx context.Context, scope tenant.ResolvedScope, line *types.BankStatementLine, ledgerIDs []string) (int64, int, error) {
	decimals, err := s.ledgerDecimals(ctx, scope.TenantID, scope.CompanyID)
	if err != nil {
		return 0, 0, err
	}
	difference, valid := bankMatchAmount(line.Amount, decimals)
	if !valid {
		return 0, 0, apperr.Validation("the statement amount is outside the supported range")
	}
	if len(ledgerIDs) == 0 {
		return difference, decimals, nil
	}
	entries, err := s.financeRepo.BankLedgerLinesByID(ctx, scope.TenantID, scope.CompanyID, line.AccountID, ledgerIDs)
	if err != nil {
		return 0, 0, err
	}
	if len(entries) != len(ledgerIDs) {
		return 0, 0, apperr.Validation("the ledger line is not a posted line on the statement's account")
	}
	for _, entry := range entries {
		if entry.MatchedLineID != "" {
			return 0, 0, errLedgerLineMatched()
		}
		amount, valid := bankMatchAmount(entry.Amount, decimals)
		if !valid {
			return 0, 0, apperr.Validation("the ledger amount is outside the supported range")
		}
		difference -= amount
	}
	return difference, decimals, nil
}

func errLedgerLineMatched() error {
	return apperr.Conflict("the ledger line is already matched to another statement line")
}

// setStatementMatch writes the match and publishes account.reconciled: a
// statement line of the bank account was reconciled with the ledger.
func (s *DefaultService) setStatementMatch(ctx context.Context, scope tenant.ResolvedScope, line *types.BankStatementLine, ledgerIDs []string, differenceLedgerID string) (*types.BankStatementLine, error) {
	if err := s.financeRepo.SetBankStatementMatch(ctx, scope.TenantID, scope.CompanyID, line.ID, ledgerIDs, differenceLedgerID, scope.UserID); err != nil {
		// Another statement line took a ledger line since it was read.
		if pgerr.IsUniqueViolationOf(err, "uq_bank_statement_lines_ledger") || pgerr.IsUniqueViolationOf(err, "bank_statement_matches_ledger_key") {
			return nil, errLedgerLineMatched()
		}
		return nil, err
	}
	now := time.Now().UTC()
	line.LedgerID, line.MatchedAt, line.MatchedBy = ledgerIDs[0], &now, scope.UserID
	lines := []types.BankStatementLine{*line}
	if err := s.loadStatementMatches(ctx, scope.TenantID, scope.CompanyID, lines); err != nil {
		return nil, err
	}
	journalID := ""
	for _, m := range lines[0].Matches {
		if m.LedgerID == line.LedgerID {
			journalID = m.JournalID
		}
	}
	return &lines[0], events.PublishDomainEvent(ctx, s.deps.EventBus, s.deps.Outbox, events.AccountReconciled, scope.TenantID, scope.CompanyID, line.AccountID, "Account", map[string]any{
		"account_id":        line.AccountID,
		"statement_line_id": line.ID,
		"ledger_id":         line.LedgerID,
		"ledger_ids":        ledgerIDs,
		"journal_id":        journalID,
		"amount":            line.Amount,
		"statement_date":    line.StatementDate.Format(time.DateOnly),
		"reference":         line.Reference,
	})
}

// postStatementDifference posts what the bank took or gave that the books did
// not have (amount, money in positive) and returns its line on the bank
// account.
func (s *DefaultService) postStatementDifference(ctx context.Context, scope tenant.ResolvedScope, line *types.BankStatementLine, accountRef string, amount float64, note string) (string, error) {
	bank, err := s.activeChartAccount(ctx, scope.TenantID, scope.CompanyID, line.AccountID, "account")
	if err != nil {
		return "", err
	}
	account, err := s.differenceAccount(ctx, scope.TenantID, scope.CompanyID, accountRef)
	if err != nil {
		return "", err
	}
	if note == "" {
		note = line.Description
	}
	bankLine := types.TransactionLedger{AccountID: line.AccountID, AccountType: accountSubtype(bank), Notes: note}
	otherLine := types.TransactionLedger{AccountID: crud.Stringify(account["id"]), AccountType: accountSubtype(account), Notes: note}
	if amount > 0 {
		bankLine.Debit, otherLine.Credit = amount, amount
	} else {
		bankLine.Credit, otherLine.Debit = -amount, -amount
	}
	now := time.Now()
	journal := &types.Journal{
		BaseModel:       types.BaseModel{ID: uuid.NewString(), TenantID: scope.TenantID, CompanyID: scope.CompanyID, CreatedAt: now, UpdatedAt: now},
		JournalType:     "bank_adjustment",
		Status:          "posted",
		ReferenceType:   bankLineReference,
		ReferenceID:     line.ID,
		ReferenceNumber: line.Reference,
		TotalDebit:      bankLine.Debit + otherLine.Debit,
		TotalCredit:     bankLine.Debit + otherLine.Debit,
		IsAutoGenerated: true,
		Description:     strings.TrimSpace("Bank statement " + line.StatementDate.Format(time.DateOnly) + ": " + note),
		PostedBy:        scope.UserID,
		JournalDate:     &line.StatementDate,
	}
	// The statement line's lock keeps it to one match at a time; a later match
	// after an unmatch posts again, so the key is this posting's own.
	journal.DedupeKey = documentJournalKey(bankLineReference, journal.ID)
	lines := []types.TransactionLedger{bankLine, otherLine}
	stampLedgerLines(lines, journal)
	if err := s.persistJournal(ctx, journal, lines); err != nil {
		return "", err
	}
	return lines[0].ID, s.recordAudit(ctx, scope.TenantID, scope.CompanyID, "BankStatementLine", line.ID, "post_statement_difference", map[string]any{
		"journal_id": journal.ID, "account_id": line.AccountID, "difference_account_id": otherLine.AccountID, "amount": amount,
	})
}

// differenceAccount resolves the account a fee, interest or other difference
// is posted to. Money of the company's own, and what customers and suppliers
// owe, have their own documents.
func (s *DefaultService) differenceAccount(ctx context.Context, tenantID, companyID, ref string) (map[string]any, error) {
	account, err := s.activeChartAccount(ctx, tenantID, companyID, ref, "account")
	if err != nil {
		return nil, err
	}
	name := crud.Stringify(account["account_name"])
	switch {
	case transferAccounts.has(account):
		return nil, apperr.Validation(name + " is one of your own money accounts. Record a transfer, then match it.")
	case accountSubtype(account) == "accounts_receivable", accountSubtype(account) == "accounts_payable":
		return nil, apperr.Validation(name + " follows invoices and bills. Record a payment, then match it.")
	}
	return account, nil
}

// UnmatchBankStatementLine clears a statement line's match and reverses the
// fee or interest the match posted.
func (s *DefaultService) UnmatchBankStatementLine(ctx context.Context, req types.UnmatchBankStatementLineRequest) (*types.BankStatementLine, error) {
	ctx = s.ContextWithOp(ctx, "UnmatchBankStatementLine")
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	var out *types.BankStatementLine
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		line, err := s.lockStatementLine(txCtx, resolved, strings.TrimSpace(req.StatementLineID))
		if err != nil {
			return err
		}
		if line.LedgerID == "" {
			out = line
			return nil
		}
		if err := s.unmatchLine(txCtx, resolved, line); err != nil {
			return err
		}
		out = line
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// statementLineOpen refuses a change to a statement line dated up to its
// account's last sign-off.
func (s *DefaultService) statementLineOpen(ctx context.Context, scope tenant.ResolvedScope, line *types.BankStatementLine) error {
	_, last, err := s.financeRepo.CompletedBankSignOffs(ctx, scope.TenantID, scope.CompanyID, line.AccountID)
	if err != nil {
		return fmt.Errorf("load sign-offs: %w", err)
	}
	if last != nil && !line.StatementDate.After(last.StatementDate) {
		return apperr.Conflict(fmt.Sprintf("The statement line of %s is signed off (up to %s). Reopen that sign-off to change it.",
			line.StatementDate.Format(time.DateOnly), last.StatementDate.Format(time.DateOnly)))
	}
	return nil
}

// unmatchLine frees a locked, matched statement line.
func (s *DefaultService) unmatchLine(ctx context.Context, scope tenant.ResolvedScope, line *types.BankStatementLine) error {
	if err := s.statementLineOpen(ctx, scope, line); err != nil {
		return err
	}
	lines := []types.BankStatementLine{*line}
	if err := s.loadStatementMatches(ctx, scope.TenantID, scope.CompanyID, lines); err != nil {
		return err
	}
	for _, m := range lines[0].Matches {
		if m.Difference {
			if err := s.reverseStatementDifference(ctx, scope, line, m); err != nil {
				return err
			}
		}
	}
	if err := s.financeRepo.ClearBankStatementMatch(ctx, scope.TenantID, scope.CompanyID, line.ID); err != nil {
		return err
	}
	line.LedgerID, line.MatchedAt, line.MatchedBy = "", nil, ""
	return nil
}

// unmatchLinesOfJournal frees the statement lines matched to a journal that no
// longer counts: what is left of such a match does not add up to its line.
func (s *DefaultService) unmatchLinesOfJournal(ctx context.Context, scope tenant.ResolvedScope, journalID string) error {
	lines, err := s.financeRepo.LockBankStatementLinesOfJournal(ctx, scope.TenantID, scope.CompanyID, journalID)
	if err != nil {
		return fmt.Errorf("list matched statement lines: %w", err)
	}
	for i := range lines {
		if err := s.unmatchLine(ctx, scope, &lines[i]); err != nil {
			return err
		}
	}
	return nil
}

func (s *DefaultService) reverseStatementDifference(ctx context.Context, scope tenant.ResolvedScope, line *types.BankStatementLine, m types.BankStatementMatch) error {
	lines, err := s.reversalLinesForJournal(ctx, scope.TenantID, scope.CompanyID, m.JournalID)
	if err != nil {
		return err
	}
	date, err := s.reversalPostingDate(ctx, scope.TenantID, scope.CompanyID, line.StatementDate)
	if err != nil {
		return err
	}
	reversal, err := s.postReversal(ctx, scope.TenantID, scope.CompanyID, lines, reversalPosting{
		created: time.Now(), date: date, referenceType: bankLineReference, referenceID: line.ID, number: line.Reference,
		key:         documentJournalKey("bank_statement_line_unmatch", m.JournalID),
		description: "Reversal of " + m.JournalNumber, reason: "The statement line was unmatched",
	})
	if err != nil {
		return err
	}
	return s.recordAudit(ctx, scope.TenantID, scope.CompanyID, "BankStatementLine", line.ID, "reverse_statement_difference", map[string]any{
		"journal_id": m.JournalID, "reversal_journal_id": reversal.ID, "amount": m.Amount,
	})
}

// RemoveBankStatementLines takes back statement lines imported by mistake: the
// wrong account's file, or a file read with the wrong columns.
func (s *DefaultService) RemoveBankStatementLines(ctx context.Context, req types.RemoveBankStatementLinesRequest) (*types.RemoveBankStatementLinesResult, error) {
	ctx = s.ContextWithOp(ctx, "RemoveBankStatementLines")
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	ids := distinctIDs(req.StatementLineIDs)
	if len(ids) == 0 {
		return nil, apperr.Validation("Choose the statement lines to remove.")
	}
	if len(ids) > maxStatementLines {
		return nil, apperr.Validation(fmt.Sprintf("remove at most %d statement lines at a time", maxStatementLines))
	}
	out := &types.RemoveBankStatementLinesResult{}
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if out.Removed, err = s.financeRepo.DeleteUnmatchedBankStatementLines(txCtx, resolved.TenantID, resolved.CompanyID, ids); err != nil {
			return err
		}
		if out.Removed != len(ids) {
			return apperr.Conflict("Some of these statement lines are matched, signed off or already gone. Reload, unmatch them, and try again.")
		}
		return s.recordAudit(txCtx, resolved.TenantID, resolved.CompanyID, "BankStatementLine", ids[0], "remove_statement_lines", map[string]any{
			"statement_line_ids": ids,
		})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
