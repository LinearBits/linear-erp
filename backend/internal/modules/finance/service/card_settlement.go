package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// maxUnsettledLines bounds the card clearing lines listed at a time.
const maxUnsettledLines = 2000

// GetUnsettledCardSales lists the card sales and refunds on the company's card
// clearing accounts that no payout has settled.
func (s *DefaultService) GetUnsettledCardSales(ctx context.Context, req types.UnsettledCardSalesRequest) (*types.UnsettledCardSales, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	from, err := time.Parse(time.DateOnly, strings.TrimSpace(req.From))
	if err != nil {
		return nil, apperr.Validation("from must be a YYYY-MM-DD date")
	}
	to, err := time.Parse(time.DateOnly, strings.TrimSpace(req.To))
	if err != nil || to.Before(from) {
		return nil, apperr.Validation("to must be a YYYY-MM-DD date on or after from")
	}
	lines, err := s.financeRepo.UnsettledCardLines(ctx, resolved.TenantID, resolved.CompanyID, from, to, maxUnsettledLines+1)
	if err != nil {
		return nil, fmt.Errorf("list card clearing lines: %w", err)
	}
	decimals, err := s.ledgerDecimals(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	out := &types.UnsettledCardSales{Lines: []types.BankLedgerLine{}, Truncated: len(lines) > maxUnsettledLines}
	if out.Truncated {
		lines = lines[:maxUnsettledLines]
	}
	markOffsetLines(decimals, lines)
	for _, l := range lines {
		if l.Offset {
			continue
		}
		out.Lines = append(out.Lines, l)
		out.Total += l.Amount
	}
	out.Total = money.Round(out.Total, decimals)
	return out, nil
}

// SettleCardClearing records a card processor's payout as a transfer from card
// clearing to the bank: Dr the bank what arrived and Dr fees what the
// processor kept, Cr card clearing the sales and refunds the payout covers.
// Those lines are settled once. For a statement line, the line is matched to
// the payout in the same transaction.
func (s *DefaultService) SettleCardClearing(ctx context.Context, req types.SettleCardClearingRequest) (*types.FundTransfer, error) {
	ctx = s.ContextWithOp(ctx, "SettleCardClearing")
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if resolved.CompanyID == "" {
		return nil, apperr.Validation("select a company to settle card sales")
	}
	ledgerIDs := distinctIDs(req.LedgerIDs)
	switch {
	case len(ledgerIDs) == 0:
		return nil, apperr.Validation("Choose the card sales this payout covers.")
	case len(ledgerIDs) > maxMatchLines:
		return nil, apperr.Validation(fmt.Sprintf("one payout settles at most %d card sales", maxMatchLines))
	}
	var out *types.FundTransfer
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		out, err = s.settleCardLines(txCtx, resolved, req, ledgerIDs)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.afterFundTransfer(ctx, out, "settle_card_clearing")
	return out, nil
}

func (s *DefaultService) settleCardLines(ctx context.Context, scope tenant.ResolvedScope, req types.SettleCardClearingRequest, ledgerIDs []string) (*types.FundTransfer, error) {
	payout := types.TransferFundsRequest{
		ToAccountID: strings.TrimSpace(req.BankAccountID), Amount: req.ReceivedAmount, FeeAccountID: req.FeeAccountID,
		Date: strings.TrimSpace(req.Date), Reference: strings.TrimSpace(req.Reference), Notes: req.Notes, IdempotencyKey: req.IdempotencyKey,
	}
	var line *types.BankStatementLine
	if id := strings.TrimSpace(req.StatementLineID); id != "" {
		var err error
		if line, err = s.lockStatementLine(ctx, scope, id); err != nil {
			return nil, err
		}
		if line.Amount <= 0 {
			return nil, apperr.Validation("A card payout is money in. This statement line is money out.")
		}
		payout.ToAccountID, payout.Amount, payout.Date = line.AccountID, line.Amount, line.StatementDate.Format(time.DateOnly)
		if payout.Reference == "" {
			payout.Reference = line.Reference
		}
	}
	existing, err := s.financeRepo.LockFundTransfer(ctx, scope.TenantID, scope.CompanyID, fundTransferID(scope.TenantID, scope.CompanyID, strings.TrimSpace(req.IdempotencyKey)))
	if err != nil {
		return nil, fmt.Errorf("load transfer: %w", err)
	}
	if existing != nil {
		return s.repeatedSettlement(ctx, scope, existing, payout, ledgerIDs)
	}
	if line != nil {
		if line.LedgerID != "" {
			return nil, apperr.Conflict("the statement line is already matched; unmatch it first")
		}
		if err := s.statementLineOpen(ctx, scope, line); err != nil {
			return nil, err
		}
	}
	clearingID, gross, decimals, err := s.unsettledTotal(ctx, scope, ledgerIDs)
	if err != nil {
		return nil, err
	}
	payout.FromAccountID = clearingID
	fee := gross - money.ToMinor(payout.Amount, decimals)
	if payout.Amount > 0 && fee < 0 {
		return nil, apperr.Validation(fmt.Sprintf("The payout is %.*f more than the card sales chosen (%.*f). Add the sales that are missing.",
			decimals, money.FromMinor(-fee, decimals), decimals, money.FromMinor(gross, decimals)))
	}
	payout.FeeAmount = money.FromMinor(fee, decimals)
	in, err := parseTransferRequest(payout)
	if err != nil {
		return nil, err
	}
	in.kind = types.FundTransferKindCardSettlement
	t, err := s.recordFundTransfer(ctx, scope.TenantID, scope.CompanyID, in)
	if err != nil {
		return nil, err
	}
	if err := s.financeRepo.InsertCardSettlementLines(ctx, scope.TenantID, scope.CompanyID, t.ID, ledgerIDs); err != nil {
		if pgerr.IsUniqueViolationOf(err, "card_settlement_lines_ledger_key") {
			return nil, errCardLineSettled()
		}
		return nil, fmt.Errorf("record settled card sales: %w", err)
	}
	if err := s.recordAudit(ctx, scope.TenantID, scope.CompanyID, "FundTransfer", t.ID, "settle_card_sales", map[string]any{
		"transfer_number": t.TransferNumber, "ledger_ids": ledgerIDs, "statement_line_id": req.StatementLineID,
	}); err != nil {
		return nil, err
	}
	if line == nil {
		return t, nil
	}
	received, err := s.financeRepo.BankLedgerLinesOfJournal(ctx, scope.TenantID, scope.CompanyID, t.ToAccountID, t.JournalID)
	if err != nil {
		return nil, err
	}
	if len(received) != 1 {
		return nil, fmt.Errorf("transfer %s posted %d lines on the bank account", t.TransferNumber, len(received))
	}
	_, err = s.setStatementMatch(ctx, scope, line, []string{received[0].LedgerID}, "")
	return t, err
}

func errCardLineSettled() error {
	return apperr.Conflict("Some of these card sales are already in another payout. Reload and choose again.")
}

// repeatedSettlement answers a payout sent again under its idempotency key.
func (s *DefaultService) repeatedSettlement(ctx context.Context, scope tenant.ResolvedScope, existing *types.FundTransfer, payout types.TransferFundsRequest, ledgerIDs []string) (*types.FundTransfer, error) {
	different := apperr.Conflict("idempotency_key already belongs to a different transfer")
	decimals, err := s.ledgerDecimals(ctx, scope.TenantID, scope.CompanyID)
	if err != nil {
		return nil, err
	}
	accounts := [][2]string{{payout.ToAccountID, existing.ToAccountID}}
	if existing.FeeAmount > 0 {
		accounts = append(accounts, [2]string{payout.FeeAccountID, existing.FeeAccountID})
	}
	same, err := s.namesTransferAccounts(ctx, accounts...)
	if err != nil {
		return nil, err
	}
	var date time.Time
	if payout.Date != "" {
		if date, err = time.Parse(time.DateOnly, payout.Date); err != nil {
			return nil, apperr.Validation("date must be a YYYY-MM-DD date")
		}
	}
	if !same || existing.Kind != types.FundTransferKindCardSettlement || !sameTransferText(existing, date, payout.Reference) ||
		money.ToMinor(existing.Amount, decimals) != money.ToMinor(payout.Amount, decimals) {
		return nil, different
	}
	// Voiding a payout frees its card sales, so only a standing one names them.
	if existing.Status == types.FundTransferPosted {
		settled, err := s.financeRepo.CardSettlementLines(ctx, scope.TenantID, scope.CompanyID, existing.ID)
		if err != nil {
			return nil, fmt.Errorf("load settled card sales: %w", err)
		}
		if !sameIDs(settled, ledgerIDs) {
			return nil, different
		}
	}
	existing.AlreadyRecorded = true
	return existing, nil
}

func sameIDs(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

// unsettledTotal is the card clearing account the lines are on and what they
// add up to in minor units, once each is posted, unsettled and on one account.
func (s *DefaultService) unsettledTotal(ctx context.Context, scope tenant.ResolvedScope, ledgerIDs []string) (accountID string, total int64, decimals int, err error) {
	if decimals, err = s.ledgerDecimals(ctx, scope.TenantID, scope.CompanyID); err != nil {
		return "", 0, 0, err
	}
	lines, err := s.financeRepo.UnsettledCardLinesByID(ctx, scope.TenantID, scope.CompanyID, ledgerIDs)
	if err != nil {
		return "", 0, 0, fmt.Errorf("load card clearing lines: %w", err)
	}
	if len(lines) != len(ledgerIDs) {
		return "", 0, 0, errCardLineSettled()
	}
	for _, l := range lines {
		if accountID != "" && accountID != l.AccountID {
			return "", 0, 0, apperr.Validation("One payout settles the sales of one card clearing account.")
		}
		accountID = l.AccountID
		amount, valid := bankMatchAmount(l.Amount, decimals)
		if !valid {
			return "", 0, 0, apperr.Validation("a card sale is outside the supported range")
		}
		total += amount
	}
	if total <= 0 {
		return "", 0, 0, apperr.Validation("The card sales chosen add up to nothing. Choose sales worth more than their refunds.")
	}
	return accountID, total, decimals, nil
}
