package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// maxStatementLines bounds one import.
const maxStatementLines = 5000

// bankMatchDays is the largest UTC calendar-date gap for a suggested match.
const bankMatchDays = 7

// maxEarlierLines bounds the unmatched ledger lines carried into a period
// from the ones before it, newest kept.
const maxEarlierLines = 500

func bankMatchAmount(amount float64, decimals int) (int64, bool) {
	if math.IsNaN(amount) || math.IsInf(amount, 0) {
		return 0, false
	}
	minor := money.ToMinor(amount, decimals)
	return minor, minor != math.MinInt64 && minor != math.MaxInt64
}

// bankAccount checks that a statement can be reconciled against the account:
// an active bank, cash or company card account of the caller's company.
func (s *DefaultService) bankAccount(ctx context.Context, companyID, accountID string) error {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return apperr.Validation("account_id is required")
	}
	acc, err := s.Repo().Get(ctx, "Account", accountID)
	if err != nil && !apperr.IsNotFound(err) {
		return fmt.Errorf("load account: %w", err)
	}
	if acc == nil || crud.Stringify(acc["company_id"]) != companyID {
		return apperr.NotFound("Account", accountID)
	}
	if !reconciledAccounts.has(acc) {
		return apperr.Validation("bank statements are reconciled against a bank, cash or company credit card account")
	}
	if active, ok := acc["is_active"].(bool); ok && !active {
		return apperr.Validation("the account is inactive")
	}
	return nil
}

// ImportBankStatement adds a statement's lines to a bank or cash account. A
// line is identified by its date, amount, reference, description and its
// position among identical lines, so importing the same statement (or an
// overlapping one) again adds only the lines not seen before. Lines dated up
// to the account's last sign-off are left out.
func (s *DefaultService) ImportBankStatement(ctx context.Context, req types.ImportBankStatementRequest) (*types.ImportBankStatementResult, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if err := s.bankAccount(ctx, resolved.CompanyID, req.AccountID); err != nil {
		return nil, err
	}
	if len(req.Lines) == 0 {
		return nil, apperr.Validation("the statement has no lines")
	}
	if len(req.Lines) > maxStatementLines {
		return nil, apperr.Validation(fmt.Sprintf("a statement import takes at most %d lines", maxStatementLines))
	}
	decimals, err := s.ledgerDecimals(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	seen := map[string]int{}
	lines := make([]types.BankStatementLine, 0, len(req.Lines))
	for i, in := range req.Lines {
		date, err := time.Parse("2006-01-02", strings.TrimSpace(in.Date))
		if err != nil {
			return nil, apperr.Validation(fmt.Sprintf("line %d: date must be YYYY-MM-DD", i+1))
		}
		amount := money.Round(in.Amount, decimals)
		if amount == 0 || math.IsNaN(in.Amount) || math.IsInf(in.Amount, 0) {
			return nil, apperr.Validation(fmt.Sprintf("line %d: amount must be a non-zero number", i+1))
		}
		if _, valid := bankMatchAmount(amount, decimals); !valid {
			return nil, apperr.Validation(fmt.Sprintf("line %d: amount exceeds the supported range", i+1))
		}
		desc, ref := strings.TrimSpace(in.Description), strings.TrimSpace(in.Reference)
		key := strings.Join([]string{date.Format("2006-01-02"), fmt.Sprintf("%.*f", decimals, amount), ref, desc}, "\x1f")
		seen[key]++
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x1f%d", key, seen[key])))
		lines = append(lines, types.BankStatementLine{
			AccountID: strings.TrimSpace(req.AccountID), StatementDate: date, Description: desc, Reference: ref,
			Amount: amount, LineHash: hex.EncodeToString(sum[:]), CreatedBy: resolved.UserID,
		})
	}
	out := &types.ImportBankStatementResult{}
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		_, signedOff, err := s.financeRepo.CompletedBankSignOffs(txCtx, resolved.TenantID, resolved.CompanyID, strings.TrimSpace(req.AccountID))
		if err != nil {
			return err
		}
		open := lines
		if signedOff != nil {
			open = slices.DeleteFunc(slices.Clone(lines), func(l types.BankStatementLine) bool { return !l.StatementDate.After(signedOff.StatementDate) })
		}
		added, err := s.financeRepo.InsertBankStatementLines(txCtx, resolved.TenantID, resolved.CompanyID, open)
		*out = types.ImportBankStatementResult{Imported: added, Skipped: len(open) - added, SignedOff: len(lines) - len(open)}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("import bank statement: %w", err)
	}
	return out, nil
}

// GetBankReconciliation lists an account's statement and posted ledger lines
// over a period, with one-to-one suggestions by amount and UTC calendar date.
func (s *DefaultService) GetBankReconciliation(ctx context.Context, req types.BankReconciliationRequest) (*types.BankReconciliation, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if err := s.bankAccount(ctx, resolved.CompanyID, req.AccountID); err != nil {
		return nil, err
	}
	from, err := time.Parse("2006-01-02", strings.TrimSpace(req.From))
	if err != nil {
		return nil, apperr.Validation("from must be a YYYY-MM-DD date")
	}
	to, err := time.Parse("2006-01-02", strings.TrimSpace(req.To))
	if err != nil || to.Before(from) {
		return nil, apperr.Validation("to must be a YYYY-MM-DD date on or after from")
	}
	accountID := strings.TrimSpace(req.AccountID)
	statement, err := s.financeRepo.BankStatementLines(ctx, resolved.TenantID, resolved.CompanyID, accountID, from, to)
	if err != nil {
		return nil, fmt.Errorf("list statement lines: %w", err)
	}
	ledger, err := s.financeRepo.BankLedgerLines(ctx, resolved.TenantID, resolved.CompanyID, accountID, from, to)
	if err != nil {
		return nil, fmt.Errorf("list ledger lines: %w", err)
	}
	earlier, err := s.financeRepo.UnmatchedBankLedgerLinesBefore(ctx, resolved.TenantID, resolved.CompanyID, accountID, from, maxEarlierLines)
	if err != nil {
		return nil, fmt.Errorf("list earlier ledger lines: %w", err)
	}
	if err := s.loadStatementMatches(ctx, resolved.TenantID, resolved.CompanyID, statement); err != nil {
		return nil, err
	}
	book, err := s.financeRepo.ControlAccountBalanceAsOf(ctx, resolved.TenantID, resolved.CompanyID, accountID, to.Add(24*time.Hour-time.Nanosecond))
	if err != nil {
		return nil, fmt.Errorf("account balance: %w", err)
	}
	decimals, err := s.ledgerDecimals(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	_, signedOff, err := s.financeRepo.CompletedBankSignOffs(ctx, resolved.TenantID, resolved.CompanyID, accountID)
	if err != nil {
		return nil, fmt.Errorf("load sign-offs: %w", err)
	}
	markOffsetLines(decimals, earlier, ledger)
	booked := append(slices.Clone(earlier), ledger...)
	out := &types.BankReconciliation{
		AccountID: accountID, From: from.Format("2006-01-02"), To: to.Format("2006-01-02"),
		StatementLines: statement, LedgerLines: ledger, EarlierLines: earlier,
		Suggestions: suggestBankMatches(statement, booked, decimals),
		BookBalance: money.Round(book, decimals),
	}
	rules, err := s.financeRepo.ActiveBankRules(ctx, resolved.TenantID, resolved.CompanyID, accountID)
	if err != nil {
		return nil, fmt.Errorf("list bank rules: %w", err)
	}
	open := statement
	if signedOff != nil {
		out.SignedOffTo = signedOff.StatementDate.Format(time.DateOnly)
		open = slices.DeleteFunc(slices.Clone(statement), func(l types.BankStatementLine) bool {
			return !l.StatementDate.After(signedOff.StatementDate)
		})
	}
	out.RuleMatches = matchBankRules(open, booked, rules, decimals)
	if out.StatementLines == nil {
		out.StatementLines = []types.BankStatementLine{}
	}
	if out.LedgerLines == nil {
		out.LedgerLines = []types.BankLedgerLine{}
	}
	if out.EarlierLines == nil {
		out.EarlierLines = []types.BankLedgerLine{}
	}
	for _, l := range statement {
		out.StatementTotal += l.Amount
		if l.LedgerID == "" {
			out.UnmatchedStatement += l.Amount
		}
	}
	for _, l := range ledger {
		if l.MatchedLineID == "" && !l.Offset {
			out.UnmatchedLedger += l.Amount
		}
	}
	out.StatementTotal = money.Round(out.StatementTotal, decimals)
	out.UnmatchedStatement = money.Round(out.UnmatchedStatement, decimals)
	out.UnmatchedLedger = money.Round(out.UnmatchedLedger, decimals)
	return out, nil
}

// suggestBankMatches pairs unmatched lines of the same amount within
// bankMatchDays UTC calendar days: first a ledger line carrying the statement
// line's reference (a payment number on the bank line), then nearest dates and
// input order first.
func suggestBankMatches(statement []types.BankStatementLine, ledger []types.BankLedgerLine, decimals int) []types.BankMatchSuggestion {
	type candidate struct {
		index  int
		amount int64
		day    int64
	}
	type queue struct {
		indices []int
		next    int
	}
	type referenceKey struct {
		amount, day int64
		reference   string
	}
	dayOf := func(date time.Time) int64 {
		year, month, day := date.UTC().Date()
		return time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Unix() / 86400
	}
	queues := make(map[int64]map[int64]*queue)
	references := make(map[referenceKey][]int)
	for j, line := range ledger {
		if line.MatchedLineID != "" || line.Offset {
			continue
		}
		amount, valid := bankMatchAmount(line.Amount, decimals)
		if !valid {
			continue
		}
		if queues[amount] == nil {
			queues[amount] = make(map[int64]*queue)
		}
		day := dayOf(line.Date)
		if queues[amount][day] == nil {
			queues[amount][day] = &queue{}
		}
		queues[amount][day].indices = append(queues[amount][day].indices, j)
		if ref := strings.ToLower(strings.TrimSpace(line.Reference)); ref != "" {
			key := referenceKey{amount, day, ref}
			references[key] = append(references[key], j)
		}
	}
	candidates := make([]candidate, 0, len(statement))
	for i, st := range statement {
		if st.LedgerID == "" {
			if amount, valid := bankMatchAmount(st.Amount, decimals); valid {
				candidates = append(candidates, candidate{i, amount, dayOf(st.StatementDate)})
			}
		}
	}
	ledgerTaken := make([]bool, len(ledger))
	first := func(q *queue) int {
		if q == nil {
			return -1
		}
		for q.next < len(q.indices) && ledgerTaken[q.indices[q.next]] {
			q.next++
		}
		if q.next == len(q.indices) {
			return -1
		}
		return q.indices[q.next]
	}
	used := make([]bool, len(statement))
	out := []types.BankMatchSuggestion{}
	for _, st := range candidates {
		ref := strings.ToLower(strings.TrimSpace(statement[st.index].Reference))
		if ref == "" {
			continue
		}
		for gap := int64(0); gap <= bankMatchDays && !used[st.index]; gap++ {
			for _, day := range []int64{st.day - gap, st.day + gap} {
				key := referenceKey{st.amount, day, ref}
				indices := references[key]
				if len(indices) == 0 {
					continue
				}
				j := indices[0]
				references[key] = indices[1:]
				ledgerTaken[j], used[st.index] = true, true
				out = append(out, types.BankMatchSuggestion{StatementLineID: statement[st.index].ID, LedgerID: ledger[j].LedgerID})
				break
			}
		}
	}
	for gap := int64(0); gap <= bankMatchDays; gap++ {
		for _, st := range candidates {
			if used[st.index] {
				continue
			}
			byDay := queues[st.amount]
			selected := byDay[st.day-gap]
			ledgerIndex := first(selected)
			if other := byDay[st.day+gap]; gap > 0 {
				if index := first(other); index >= 0 && (ledgerIndex < 0 || index < ledgerIndex) {
					selected, ledgerIndex = other, index
				}
			}
			if ledgerIndex < 0 {
				continue
			}
			selected.next++
			ledgerTaken[ledgerIndex] = true
			used[st.index] = true
			out = append(out, types.BankMatchSuggestion{StatementLineID: statement[st.index].ID, LedgerID: ledger[ledgerIndex].LedgerID})
		}
	}
	return out
}
