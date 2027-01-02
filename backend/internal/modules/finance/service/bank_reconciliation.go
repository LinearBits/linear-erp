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
	booked := ledger
	if len(earlier) != 0 {
		booked = slices.Concat(earlier, ledger)
	}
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
		if len(rules) != 0 {
			open = slices.DeleteFunc(slices.Clone(statement), func(l types.BankStatementLine) bool {
				return !l.StatementDate.After(signedOff.StatementDate)
			})
		}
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

type bankMatchKey struct {
	amount, day int64
	reference   string
}

type bankMatchIndex struct {
	decimals  int
	amounts   map[float64]int64
	available map[int64]bool
	queues    map[bankMatchKey][]int
	taken     []bool
}

func bankMatchDay(date time.Time) int64 {
	return date.UTC().Truncate(24*time.Hour).Unix() / 86400
}

func (m *bankMatchIndex) minor(amount float64) (int64, bool) {
	if minor, ok := m.amounts[amount]; ok {
		return minor, true
	}
	return bankMatchAmount(amount, m.decimals)
}

func newBankMatchIndex(ledger []types.BankLedgerLine, decimals int) *bankMatchIndex {
	open := 0
	for i := range ledger {
		if ledger[i].MatchedLineID == "" && !ledger[i].Offset {
			open++
		}
	}
	m := &bankMatchIndex{
		decimals:  decimals,
		amounts:   make(map[float64]int64, open),
		available: make(map[int64]bool, open),
		queues:    make(map[bankMatchKey][]int, open),
		taken:     make([]bool, len(ledger)),
	}
	for j, line := range ledger {
		if line.MatchedLineID != "" || line.Offset {
			continue
		}
		amount, valid := m.minor(line.Amount)
		if !valid {
			continue
		}
		m.amounts[line.Amount] = amount
		m.available[amount] = true
		key := bankMatchKey{amount: amount, day: bankMatchDay(line.Date)}
		m.queues[key] = append(m.queues[key], j)
		if ref := strings.ToLower(strings.TrimSpace(line.Reference)); ref != "" {
			key.reference = ref
			m.queues[key] = append(m.queues[key], j)
		}
	}
	return m
}

// Each ledger line may appear in both a reference queue and a fallback queue.
// Discard claimed prefixes once, even when many lines share the same amount.
func (m *bankMatchIndex) first(key bankMatchKey) int {
	queue := m.queues[key]
	start := 0
	for start < len(queue) && m.taken[queue[start]] {
		start++
	}
	if start > 0 {
		m.queues[key] = queue[start:]
	}
	if start == len(queue) {
		return -1
	}
	return queue[start]
}

func (m *bankMatchIndex) take(key bankMatchKey, gap int64) int {
	key.day -= gap
	selected := m.first(key)
	// Reference ties favor the earlier day. Other ties follow ledger input order.
	if gap > 0 && (selected < 0 || key.reference == "") {
		key.day += 2 * gap
		if later := m.first(key); later >= 0 && (selected < 0 || later < selected) {
			selected = later
		}
	}
	if selected >= 0 {
		m.taken[selected] = true
	}
	return selected
}

func (m *bankMatchIndex) takeReference(key bankMatchKey) int {
	if key.reference != "" {
		for gap := int64(0); gap <= bankMatchDays; gap++ {
			if j := m.take(key, gap); j >= 0 {
				return j
			}
		}
	}
	return -1
}

// suggestBankMatches pairs unmatched lines of the same amount within
// bankMatchDays UTC calendar days: first a ledger line carrying the statement
// line's reference (a payment number on the bank line), then nearest dates and
// input order first.
func suggestBankMatches(statement []types.BankStatementLine, ledger []types.BankLedgerLine, decimals int) []types.BankMatchSuggestion {
	if len(statement) == 0 || len(ledger) == 0 {
		return []types.BankMatchSuggestion{}
	}
	m := newBankMatchIndex(ledger, decimals)
	if len(m.queues) == 0 {
		return []types.BankMatchSuggestion{}
	}
	type candidate struct {
		id          string
		amount, day int64
	}
	pending := make([]candidate, 0, len(statement))
	out := make([]types.BankMatchSuggestion, 0, min(len(statement), len(ledger)))
	for _, line := range statement {
		if line.LedgerID != "" {
			continue
		}
		amount, valid := m.minor(line.Amount)
		if !valid || !m.available[amount] {
			continue
		}
		key := bankMatchKey{
			amount: amount, day: bankMatchDay(line.StatementDate),
			reference: strings.ToLower(strings.TrimSpace(line.Reference)),
		}
		if j := m.takeReference(key); j >= 0 {
			out = append(out, types.BankMatchSuggestion{StatementLineID: line.ID, LedgerID: ledger[j].LedgerID})
			continue
		}
		pending = append(pending, candidate{line.ID, amount, key.day})
	}
	for gap := int64(0); gap <= bankMatchDays && len(pending) > 0; gap++ {
		unmatched := pending[:0]
		for _, line := range pending {
			j := m.take(bankMatchKey{amount: line.amount, day: line.day}, gap)
			if j < 0 {
				unmatched = append(unmatched, line)
				continue
			}
			out = append(out, types.BankMatchSuggestion{StatementLineID: line.id, LedgerID: ledger[j].LedgerID})
		}
		pending = unmatched
	}
	return out
}
