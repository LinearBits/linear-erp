package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// maxStatementLines bounds one import.
const maxStatementLines = 5000

// bankMatchDays is the largest UTC calendar-date gap for a suggested match.
const bankMatchDays = 7

func bankMatchAmount(amount float64, decimals int) (int64, bool) {
	if math.IsNaN(amount) || math.IsInf(amount, 0) {
		return 0, false
	}
	minor := money.ToMinor(amount, decimals)
	return minor, minor != math.MinInt64 && minor != math.MaxInt64
}

// bankAccount loads a bank or cash account (an active asset account) of the
// caller's company.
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
	if !strings.EqualFold(crud.Stringify(acc["account_type"]), "asset") ||
		!expensePaymentAccountSubtypes[strings.ToLower(strings.TrimSpace(crud.Stringify(acc["account_subtype"])))] {
		return apperr.Validation("bank statements are reconciled against a bank or cash account")
	}
	if active, ok := acc["is_active"].(bool); ok && !active {
		return apperr.Validation("the account is inactive")
	}
	return nil
}

// ImportBankStatement adds a statement's lines to a bank or cash account. A
// line is identified by its date, amount, reference, description and its
// position among identical lines, so importing the same statement (or an
// overlapping one) again adds only the lines not seen before.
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
	var added int
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		added, err = s.financeRepo.InsertBankStatementLines(txCtx, resolved.TenantID, resolved.CompanyID, lines)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("import bank statement: %w", err)
	}
	return &types.ImportBankStatementResult{Imported: added, Skipped: len(lines) - added}, nil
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
	book, err := s.financeRepo.ControlAccountBalanceAsOf(ctx, resolved.TenantID, resolved.CompanyID, accountID, to.Add(24*time.Hour-time.Nanosecond))
	if err != nil {
		return nil, fmt.Errorf("account balance: %w", err)
	}
	decimals, err := s.ledgerDecimals(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	out := &types.BankReconciliation{
		AccountID: accountID, From: from.Format("2006-01-02"), To: to.Format("2006-01-02"),
		StatementLines: statement, LedgerLines: ledger, Suggestions: suggestBankMatches(statement, ledger, decimals),
		BookBalance: money.Round(book, decimals),
	}
	if out.StatementLines == nil {
		out.StatementLines = []types.BankStatementLine{}
	}
	if out.LedgerLines == nil {
		out.LedgerLines = []types.BankLedgerLine{}
	}
	for _, l := range statement {
		out.StatementTotal += l.Amount
		if l.LedgerID == "" {
			out.UnmatchedStatement += l.Amount
		}
	}
	for _, l := range ledger {
		if l.MatchedLineID == "" {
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
		if line.MatchedLineID != "" {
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

// MatchBankStatementLine reconciles a statement line with a posted ledger
// line on the same account for the same amount; each is matched once.
func (s *DefaultService) MatchBankStatementLine(ctx context.Context, req types.MatchBankStatementLineRequest) (*types.BankStatementLine, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	ledgerID := strings.TrimSpace(req.LedgerID)
	if strings.TrimSpace(req.StatementLineID) == "" || ledgerID == "" {
		return nil, apperr.Validation("statement_line_id and ledger_id are required")
	}
	var out *types.BankStatementLine
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		line, err := s.financeRepo.LockBankStatementLine(txCtx, resolved.TenantID, resolved.CompanyID, strings.TrimSpace(req.StatementLineID))
		if err != nil {
			return err
		}
		if line == nil {
			return apperr.NotFound("BankStatementLine", req.StatementLineID)
		}
		if line.LedgerID != "" {
			return apperr.Conflict("the statement line is already matched; unmatch it first")
		}
		entry, err := s.financeRepo.BankLedgerLine(txCtx, resolved.TenantID, resolved.CompanyID, line.AccountID, ledgerID)
		if err != nil {
			return err
		}
		if entry == nil {
			return apperr.Validation("the ledger line is not a posted line on the statement's account")
		}
		if entry.MatchedLineID != "" {
			return apperr.Conflict("the ledger line is already matched to another statement line")
		}
		decimals, err := s.ledgerDecimals(txCtx, resolved.TenantID, resolved.CompanyID)
		if err != nil {
			return err
		}
		statementAmount, statementValid := bankMatchAmount(line.Amount, decimals)
		ledgerAmount, ledgerValid := bankMatchAmount(entry.Amount, decimals)
		if !statementValid || !ledgerValid {
			return apperr.Validation("the statement or ledger amount is outside the supported range")
		}
		if ledgerAmount != statementAmount {
			return apperr.Validation(fmt.Sprintf("the amounts differ: the statement line is %.*f, the ledger line %.*f",
				decimals, line.Amount, decimals, entry.Amount))
		}
		if err := s.financeRepo.SetBankStatementMatch(txCtx, resolved.TenantID, resolved.CompanyID, line.ID, ledgerID, resolved.UserID); err != nil {
			// Another statement line took the ledger line since it was read.
			if pgerr.IsUniqueViolationOf(err, "uq_bank_statement_lines_ledger") {
				return apperr.Conflict("the ledger line is already matched to another statement line")
			}
			return err
		}
		now := time.Now().UTC()
		line.LedgerID, line.MatchedAt, line.MatchedBy = ledgerID, &now, resolved.UserID
		out = line
		// account.reconciled: a statement line of the bank account was
		// reconciled with its ledger line.
		return s.PublishEventTx(txCtx, events.AccountReconciled, resolved.TenantID, resolved.CompanyID, line.AccountID, map[string]any{
			"account_id":        line.AccountID,
			"statement_line_id": line.ID,
			"ledger_id":         ledgerID,
			"journal_id":        entry.JournalID,
			"amount":            line.Amount,
			"statement_date":    line.StatementDate.Format("2006-01-02"),
			"reference":         line.Reference,
		})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// UnmatchBankStatementLine clears a statement line's match.
func (s *DefaultService) UnmatchBankStatementLine(ctx context.Context, req types.UnmatchBankStatementLineRequest) (*types.BankStatementLine, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	var out *types.BankStatementLine
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		line, err := s.financeRepo.LockBankStatementLine(txCtx, resolved.TenantID, resolved.CompanyID, strings.TrimSpace(req.StatementLineID))
		if err != nil {
			return err
		}
		if line == nil {
			return apperr.NotFound("BankStatementLine", req.StatementLineID)
		}
		if line.LedgerID == "" {
			out = line
			return nil
		}
		if err := s.financeRepo.SetBankStatementMatch(txCtx, resolved.TenantID, resolved.CompanyID, line.ID, "", ""); err != nil {
			return err
		}
		line.LedgerID, line.MatchedAt, line.MatchedBy = "", nil, ""
		out = line
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
