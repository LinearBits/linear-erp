package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const bankSignOffEntity = "BankSignOff"

// maxOutstandingLines bounds the ledger lines a sign-off carries open.
const maxOutstandingLines = 5000

// signOffDraft is a sign-off being worked out: its preview and the rows a
// completed one keeps.
type signOffDraft struct {
	preview    types.BankSignOffPreview
	start, end time.Time
	earlierIDs []string
	decimals   int
}

// GetBankSignOff works out a statement against the books on its last day,
// without saving anything.
func (s *DefaultService) GetBankSignOff(ctx context.Context, req types.BankSignOffRequest) (*types.BankSignOffPreview, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	draft, err := s.draftSignOff(ctx, resolved, req)
	if err != nil {
		return nil, err
	}
	return &draft.preview, nil
}

// CompleteBankSignOff signs the statement off when every line of it is matched
// and its closing balance and the outstanding ledger lines make up the book
// balance. From then on the statement's lines cannot change until it is
// reopened. Signing the same statement off again answers with the first.
func (s *DefaultService) CompleteBankSignOff(ctx context.Context, req types.BankSignOffRequest) (*types.BankSignOff, error) {
	ctx = s.ContextWithOp(ctx, "CompleteBankSignOff")
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if req.ClosingBalance == nil {
		return nil, apperr.Validation("Enter the closing balance the statement shows.")
	}
	var out *types.BankSignOff
	// Serializable: a match, an import or a posting that lands while this is
	// worked out makes one of the two run again.
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if done, err := s.sameSignOff(txCtx, resolved, req); err != nil || done != nil {
			out = done
			return err
		}
		draft, err := s.draftSignOff(txCtx, resolved, req)
		if err != nil {
			return err
		}
		if err := draft.refusal(); err != nil {
			return err
		}
		p := draft.preview
		out = &types.BankSignOff{
			TenantID: resolved.TenantID, CompanyID: resolved.CompanyID, AccountID: p.AccountID,
			PeriodStart: draft.start, StatementDate: draft.end, OpeningBalance: p.OpeningBalance, ClosingBalance: *p.ClosingBalance,
			StatementTotal: p.StatementTotal, StatementLines: p.StatementLines, BookBalance: p.BookBalance,
			OutstandingTotal: p.OutstandingTotal, Outstanding: p.Outstanding, EarlierLedgerIDs: draft.earlierIDs,
			Notes: strings.TrimSpace(req.Notes), Status: types.BankSignOffCompleted, CompletedByID: resolved.UserID,
		}
		if err := s.financeRepo.InsertBankSignOff(txCtx, out); err != nil {
			if pgerr.IsUniqueViolationOf(err, "bank_sign_offs_completed_key") {
				return apperr.Conflict("Someone else has just signed this statement off. Reload to see it.")
			}
			return fmt.Errorf("record sign-off: %w", err)
		}
		signed, err := s.Repo().Get(txCtx, bankSignOffEntity, out.ID)
		if err != nil {
			return fmt.Errorf("read sign-off: %w", err)
		}
		if err := crud.PublishCreated(txCtx, bankSignOffEntity, out.ID, signed); err != nil {
			return err
		}
		return s.recordAudit(txCtx, resolved.TenantID, resolved.CompanyID, bankSignOffEntity, out.ID, "complete_bank_sign_off", map[string]any{
			"account_id": out.AccountID, "statement_date": p.StatementDate, "closing_balance": out.ClosingBalance, "book_balance": out.BookBalance,
		})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// sameSignOff is the account's last sign-off when req asks for it again.
func (s *DefaultService) sameSignOff(ctx context.Context, scope tenant.ResolvedScope, req types.BankSignOffRequest) (*types.BankSignOff, error) {
	_, last, err := s.financeRepo.CompletedBankSignOffs(ctx, scope.TenantID, scope.CompanyID, strings.TrimSpace(req.AccountID))
	if err != nil {
		return nil, fmt.Errorf("load sign-offs: %w", err)
	}
	if last == nil || last.StatementDate.Format(time.DateOnly) != strings.TrimSpace(req.StatementDate) {
		return nil, nil
	}
	decimals, err := s.ledgerDecimals(ctx, scope.TenantID, scope.CompanyID)
	if err != nil {
		return nil, err
	}
	if money.ToMinor(last.ClosingBalance, decimals) != money.ToMinor(*req.ClosingBalance, decimals) {
		return nil, apperr.Conflict("This statement is already signed off with another closing balance. Reopen it to change it.")
	}
	return last, nil
}

// draftSignOff reads the statement and the books of the period req asks for.
func (s *DefaultService) draftSignOff(ctx context.Context, scope tenant.ResolvedScope, req types.BankSignOffRequest) (*signOffDraft, error) {
	accountID := strings.TrimSpace(req.AccountID)
	if err := s.bankAccount(ctx, scope.CompanyID, accountID); err != nil {
		return nil, err
	}
	if err := s.baseCurrencyAccount(ctx, scope, accountID); err != nil {
		return nil, err
	}
	decimals, err := s.ledgerDecimals(ctx, scope.TenantID, scope.CompanyID)
	if err != nil {
		return nil, err
	}
	first, last, err := s.financeRepo.CompletedBankSignOffs(ctx, scope.TenantID, scope.CompanyID, accountID)
	if err != nil {
		return nil, fmt.Errorf("load sign-offs: %w", err)
	}
	d := &signOffDraft{decimals: decimals}
	d.preview.AccountID, d.preview.Previous = accountID, last
	if err := d.setPeriod(req, last, localAccountingDay(time.Now(), s.companyLocation(ctx, scope.CompanyID))); err != nil {
		return nil, err
	}
	base := types.OutstandingBankLinesQuery{AccountID: accountID, Start: d.start, To: d.end, Limit: maxOutstandingLines + 1}
	if first != nil {
		base.Start, base.EarlierLedgerIDs, base.PostedAfter = first.PeriodStart, first.EarlierLedgerIDs, &first.CompletedAt
	} else {
		if err := s.loadEarlierLines(ctx, scope, d, req.EarlierLedgerIDs); err != nil {
			return nil, err
		}
		base.EarlierLedgerIDs = d.earlierIDs
	}
	statement, err := s.financeRepo.BankStatementLines(ctx, scope.TenantID, scope.CompanyID, accountID, d.start, d.end)
	if err != nil {
		return nil, fmt.Errorf("list statement lines: %w", err)
	}
	outstanding, err := s.financeRepo.OutstandingBankLines(ctx, scope.TenantID, scope.CompanyID, base)
	if err != nil {
		return nil, fmt.Errorf("list outstanding ledger lines: %w", err)
	}
	if len(outstanding) > maxOutstandingLines {
		return nil, apperr.Validation(fmt.Sprintf("More than %d ledger lines are not on a statement yet. Match more of them first.", maxOutstandingLines))
	}
	book, err := s.financeRepo.ControlAccountBalanceAsOf(ctx, scope.TenantID, scope.CompanyID, accountID, d.end)
	if err != nil {
		return nil, fmt.Errorf("account balance: %w", err)
	}
	d.compute(statement, outstanding, book, req.ClosingBalance)
	return d, nil
}

// baseCurrencyAccount refuses an account kept in another currency: its ledger
// is in the company's currency and its statement is not.
func (s *DefaultService) baseCurrencyAccount(ctx context.Context, scope tenant.ResolvedScope, accountID string) error {
	account, err := s.activeChartAccount(ctx, scope.TenantID, scope.CompanyID, accountID, "account")
	if err != nil {
		return err
	}
	base, err := s.companyBaseCurrency(ctx, scope.TenantID, scope.CompanyID)
	if err != nil {
		return err
	}
	if code := strings.ToUpper(strings.TrimSpace(crud.Stringify(account["currency"]))); code != "" && code != strings.ToUpper(base) {
		return apperr.Validation(fmt.Sprintf("This account is kept in %s and the books in %s, so its statement cannot be signed off here.", code, base))
	}
	return nil
}

// setPeriod works out the days and the opening balance: the last sign-off's
// next day and closing balance, or what the request says for a first one.
func (d *signOffDraft) setPeriod(req types.BankSignOffRequest, last *types.BankSignOff, today time.Time) error {
	end, err := time.Parse(time.DateOnly, strings.TrimSpace(req.StatementDate))
	if err != nil {
		return apperr.Validation("Enter the statement's last day.")
	}
	if end.After(today) {
		return apperr.Validation("The statement ends in the future. Enter a day up to today.")
	}
	d.end = end
	if last != nil {
		if !end.After(last.StatementDate) {
			return apperr.Validation(fmt.Sprintf("This account is signed off up to %s. Choose a later statement.", last.StatementDate.Format(time.DateOnly)))
		}
		d.start, d.preview.OpeningBalance = last.StatementDate.AddDate(0, 0, 1), last.ClosingBalance
	} else {
		if d.start, err = time.Parse(time.DateOnly, strings.TrimSpace(req.PeriodStart)); err != nil || d.start.After(end) {
			return apperr.Validation("Enter the statement's first day, on or before its last.")
		}
		if req.OpeningBalance != nil {
			d.preview.OpeningBalance = money.Round(*req.OpeningBalance, d.decimals)
		}
	}
	d.preview.PeriodStart, d.preview.StatementDate = d.start.Format(time.DateOnly), end.Format(time.DateOnly)
	return nil
}

// loadEarlierLines lists the unmatched ledger lines dated before a first
// sign-off and checks the ones said to be not at the bank yet.
func (s *DefaultService) loadEarlierLines(ctx context.Context, scope tenant.ResolvedScope, d *signOffDraft, chosen []string) error {
	accountID := d.preview.AccountID
	earlier, err := s.financeRepo.UnmatchedBankLedgerLinesBefore(ctx, scope.TenantID, scope.CompanyID, accountID, d.start, maxEarlierLines)
	if err != nil {
		return fmt.Errorf("list earlier ledger lines: %w", err)
	}
	markOffsetLines(d.decimals, earlier)
	for _, l := range earlier {
		if !l.Offset {
			d.preview.Earlier = append(d.preview.Earlier, l)
		}
	}
	if d.earlierIDs = distinctIDs(chosen); len(d.earlierIDs) == 0 {
		return nil
	}
	if len(d.earlierIDs) > maxEarlierLines {
		return apperr.Validation(fmt.Sprintf("choose at most %d earlier lines", maxEarlierLines))
	}
	lines, err := s.financeRepo.BankLedgerLinesByID(ctx, scope.TenantID, scope.CompanyID, accountID, d.earlierIDs)
	if err != nil {
		return fmt.Errorf("load earlier ledger lines: %w", err)
	}
	valid := len(lines) == len(d.earlierIDs)
	for _, l := range lines {
		valid = valid && l.MatchedLineID == "" && l.Date.Before(d.start)
	}
	if !valid {
		return apperr.Validation("The earlier lines chosen must be unmatched ledger lines dated before the statement starts.")
	}
	return nil
}

func (d *signOffDraft) compute(statement []types.BankStatementLine, outstanding []types.BankLedgerLine, book float64, closing *float64) {
	p, amount := &d.preview, func(minor int64) float64 { return money.FromMinor(minor, d.decimals) }
	var total, open int64
	for _, l := range statement {
		total += money.ToMinor(l.Amount, d.decimals)
		if l.LedgerID == "" {
			p.UnmatchedLines++
		}
	}
	nextDay := d.end.AddDate(0, 0, 1)
	for i := range outstanding {
		if !outstanding[i].Date.Before(nextDay) {
			outstanding[i].Amount = -outstanding[i].Amount
		}
		// Each line here is open on the statement date, whatever matched it since.
		outstanding[i].MatchedLineID = ""
		open += money.ToMinor(outstanding[i].Amount, d.decimals)
	}
	markOffsetLines(d.decimals, outstanding)
	p.Outstanding = []types.OutstandingBankLine{}
	for _, l := range outstanding {
		if l.Offset {
			continue
		}
		p.Outstanding = append(p.Outstanding, types.OutstandingBankLine{
			LedgerID: l.LedgerID, JournalID: l.JournalID, JournalNumber: l.JournalNumber, Date: l.Date.Format(time.DateOnly),
			Description: l.Description, Reference: l.Reference, Amount: l.Amount, Later: !l.Date.Before(nextDay),
		})
	}
	if p.Earlier == nil {
		p.Earlier = []types.BankLedgerLine{}
	}
	expected := money.ToMinor(p.OpeningBalance, d.decimals) + total
	end := expected
	if closing != nil {
		end = money.ToMinor(*closing, d.decimals)
		rounded := amount(end)
		p.ClosingBalance = &rounded
	}
	difference := money.ToMinor(book, d.decimals) - open - end
	p.StatementLines, p.StatementTotal, p.ExpectedClosing = len(statement), amount(total), amount(expected)
	p.BookBalance, p.OutstandingTotal, p.Difference = money.Round(book, d.decimals), amount(open), amount(difference)
	p.Ready = closing != nil && p.UnmatchedLines == 0 && end == expected && difference == 0
}

// refusal says in plain words why the statement cannot be signed off yet.
func (d *signOffDraft) refusal() error {
	p := d.preview
	switch {
	case p.Ready:
		return nil
	case p.UnmatchedLines > 0:
		return apperr.Validation(fmt.Sprintf("%d statement lines up to %s are not matched yet. Match or post them first.", p.UnmatchedLines, p.StatementDate))
	case money.ToMinor(*p.ClosingBalance, d.decimals) != money.ToMinor(p.ExpectedClosing, d.decimals):
		return apperr.Validation(fmt.Sprintf("The opening balance and the statement lines come to %.*f, not %.*f. A line is missing, or was imported twice.",
			d.decimals, p.ExpectedClosing, d.decimals, *p.ClosingBalance))
	default:
		return apperr.Validation(fmt.Sprintf("The books and the statement still differ by %.*f. Find what explains it before signing off.", d.decimals, p.Difference))
	}
}

// ReopenBankSignOff takes back an account's last sign-off, so its statement
// lines can change again and it can be signed off anew.
func (s *DefaultService) ReopenBankSignOff(ctx context.Context, req types.ReopenBankSignOffRequest) (*types.BankSignOff, error) {
	ctx = s.ContextWithOp(ctx, "ReopenBankSignOff")
	id, reason := strings.TrimSpace(req.SignOffID), strings.TrimSpace(req.Reason)
	if id == "" {
		return nil, apperr.Validation("sign_off_id is required")
	}
	if reason == "" {
		return nil, apperr.Validation("Say why the statement is reopened.")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	var out *types.BankSignOff
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		b, err := s.financeRepo.LockBankSignOff(txCtx, resolved.TenantID, resolved.CompanyID, id)
		if err != nil {
			return fmt.Errorf("load sign-off: %w", err)
		}
		if b == nil {
			return apperr.NotFound(bankSignOffEntity, id)
		}
		out = b
		if b.Status == types.BankSignOffReopened {
			return nil
		}
		_, last, err := s.financeRepo.CompletedBankSignOffs(txCtx, resolved.TenantID, resolved.CompanyID, b.AccountID)
		if err != nil {
			return fmt.Errorf("load sign-offs: %w", err)
		}
		if last == nil || last.ID != b.ID {
			return apperr.Conflict("A later statement of this account is signed off. Reopen the latest one first.")
		}
		signed, err := s.Repo().Get(txCtx, bankSignOffEntity, b.ID)
		if err != nil {
			return fmt.Errorf("read sign-off: %w", err)
		}
		now := time.Now().UTC()
		b.Status, b.ReopenedAt, b.ReopenedByID, b.ReopenReason = types.BankSignOffReopened, &now, resolved.UserID, reason
		if err := s.financeRepo.MarkBankSignOffReopened(txCtx, b); err != nil {
			return err
		}
		reopened, err := s.Repo().Get(txCtx, bankSignOffEntity, b.ID)
		if err != nil {
			return fmt.Errorf("read sign-off: %w", err)
		}
		if err := crud.PublishStatusChange(txCtx, bankSignOffEntity, b.ID, signed, reopened); err != nil {
			return err
		}
		return s.recordAudit(txCtx, resolved.TenantID, resolved.CompanyID, bankSignOffEntity, b.ID, "reopen_bank_sign_off", map[string]any{
			"account_id": b.AccountID, "statement_date": b.StatementDate.Format(time.DateOnly), "reason": reason,
		})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
