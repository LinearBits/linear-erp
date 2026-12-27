package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	fundTransferEntity    = "FundTransfer"
	fundTransferReference = "fund_transfer"
)

// fundTransferInput is a validated transfer, before its accounts are resolved.
type fundTransferInput struct {
	kind                       string
	from, to, feeAccount       string
	amount, received, fee      float64
	currency, receivedCurrency string // empty: the company's base currency
	date                       time.Time
	reference, notes, key      string
}

func parseTransferRequest(req types.TransferFundsRequest) (fundTransferInput, error) {
	in := fundTransferInput{
		kind: types.FundTransferKindTransfer,
		from: strings.TrimSpace(req.FromAccountID), to: strings.TrimSpace(req.ToAccountID), feeAccount: strings.TrimSpace(req.FeeAccountID),
		amount: req.Amount, received: req.ReceivedAmount, fee: req.FeeAmount,
		currency: normalizeCurrencyCode(req.Currency), receivedCurrency: normalizeCurrencyCode(req.ReceivedCurrency),
		reference: strings.TrimSpace(req.Reference), notes: strings.TrimSpace(req.Notes), key: strings.TrimSpace(req.IdempotencyKey),
	}
	switch {
	case in.from == "":
		return in, apperr.Validation("Choose the account the money leaves.")
	case in.to == "":
		return in, apperr.Validation("Choose the account the money goes into.")
	case !(in.amount > 0) || math.IsInf(in.amount, 0):
		return in, apperr.Validation("amount must be positive")
	case in.received < 0 || math.IsNaN(in.received) || math.IsInf(in.received, 0):
		return in, apperr.Validation("received_amount must be positive")
	case in.fee < 0 || math.IsNaN(in.fee) || math.IsInf(in.fee, 0):
		return in, apperr.Validation("fee_amount cannot be negative")
	case in.key == "":
		return in, apperr.Validation("idempotency_key is required")
	}
	if raw := strings.TrimSpace(req.Date); raw != "" {
		d, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			return in, apperr.Validation("date must be a YYYY-MM-DD date")
		}
		in.date = d
	}
	return in, nil
}

// inBase fills the currencies and the received amount a request leaves out
// and checks that every amount is whole minor units of its currency.
func (in *fundTransferInput) inBase(base string) error {
	if in.currency == "" {
		in.currency = base
	}
	if in.receivedCurrency == "" {
		in.receivedCurrency = in.currency
	}
	if in.receivedCurrency == in.currency {
		if in.received != 0 && in.received != in.amount {
			return apperr.Validation("The amount that arrives is the amount sent when both are in the same currency. Enter what the bank kept as the fee.")
		}
		in.received = in.amount
	} else if in.received == 0 {
		return apperr.Validation(fmt.Sprintf("Enter the %s amount that arrived.", in.receivedCurrency))
	}
	for _, a := range []struct {
		name, currency string
		amount         *float64
	}{{"amount", in.currency, &in.amount}, {"fee_amount", in.currency, &in.fee}, {"received_amount", in.receivedCurrency, &in.received}} {
		decimals := money.Decimals(a.currency)
		if _, whole := ledgerMinor(*a.amount, decimals); !whole {
			return apperr.Validation(fmt.Sprintf("%s must be a whole number of %s minor units (%d decimals)", a.name, a.currency, decimals))
		}
		*a.amount = money.Round(*a.amount, decimals)
	}
	return nil
}

// sameAs compares what a request sent again says with the transfer its key
// recorded: the date and the reference only where it gives them.
func (in fundTransferInput) sameAs(t *types.FundTransfer) bool {
	minor := func(v float64, currency string) int64 { return money.ToMinor(v, money.Decimals(currency)) }
	return t.Kind == in.kind && sameTransferText(t, in.date, in.reference) && t.Currency == in.currency && t.ReceivedCurrency == in.receivedCurrency &&
		minor(t.Amount, t.Currency) == minor(in.amount, in.currency) &&
		minor(t.FeeAmount, t.Currency) == minor(in.fee, in.currency) &&
		minor(t.ReceivedAmount, t.ReceivedCurrency) == minor(in.received, in.receivedCurrency)
}

func sameTransferText(t *types.FundTransfer, date time.Time, reference string) bool {
	return (date.IsZero() || date.Format(time.DateOnly) == t.TransferDate.Format(time.DateOnly)) &&
		(reference == "" || reference == t.Reference)
}

// namesTransferAccounts reports whether each account a repeated request names,
// first of a pair, is the one the transfer was booked on.
func (s *DefaultService) namesTransferAccounts(ctx context.Context, pairs ...[2]string) (bool, error) {
	for _, pair := range pairs {
		if same, err := namesAccount(ctx, s.Repo(), pair[0], pair[1]); err != nil || !same {
			return false, err
		}
	}
	return true, nil
}

// TransferFunds moves money between two of the company's own accounts: Dr the
// account it goes into and the fee, Cr the account it leaves. Amounts in a
// foreign currency are booked at the rate of the transfer's day; what the two
// sides differ by is an exchange gain or loss. A retry with the same
// idempotency key answers with the first transfer.
func (s *DefaultService) TransferFunds(ctx context.Context, req types.TransferFundsRequest) (*types.FundTransfer, error) {
	ctx = s.ContextWithOp(ctx, "TransferFunds")
	in, err := parseTransferRequest(req)
	if err != nil {
		return nil, err
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if resolved.CompanyID == "" {
		return nil, apperr.Validation("select a company to transfer money")
	}
	var out *types.FundTransfer
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		out, err = s.recordFundTransfer(txCtx, resolved.TenantID, resolved.CompanyID, in)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.afterFundTransfer(ctx, out, "transfer_funds")
	return out, nil
}

func (s *DefaultService) afterFundTransfer(ctx context.Context, t *types.FundTransfer, action string) {
	if t.AlreadyRecorded {
		return
	}
	s.InvalidateList(context.WithoutCancel(ctx), "JournalEntry")
	logging.LogAuditTrail(ctx, "finance.fund_transfer.recorded", fundTransferEntity, t.ID, action,
		slog.String("transfer_number", t.TransferNumber), slog.String("journal_id", t.JournalID))
}

// fundTransferID is the id of the transfer an idempotency key records.
func fundTransferID(tenantID, companyID, key string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(tenantID+"|"+companyID+"|fund-transfer|"+key)).String()
}

// recordFundTransfer posts a transfer inside the caller's posting transaction.
func (s *DefaultService) recordFundTransfer(ctx context.Context, tenantID, companyID string, in fundTransferInput) (*types.FundTransfer, error) {
	base, err := s.companyBaseCurrency(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	if err := in.inBase(base); err != nil {
		return nil, err
	}
	id := fundTransferID(tenantID, companyID, in.key)
	existing, err := s.financeRepo.LockFundTransfer(ctx, tenantID, companyID, id)
	if err != nil {
		return nil, fmt.Errorf("load transfer: %w", err)
	}
	if existing != nil {
		accounts := [][2]string{{in.from, existing.FromAccountID}, {in.to, existing.ToAccountID}}
		if in.fee > 0 {
			accounts = append(accounts, [2]string{in.feeAccount, existing.FeeAccountID})
		}
		same, err := s.namesTransferAccounts(ctx, accounts...)
		if err != nil {
			return nil, err
		}
		if !same || !in.sameAs(existing) {
			return nil, apperr.Conflict("idempotency_key already belongs to a different transfer")
		}
		existing.AlreadyRecorded = true
		return existing, nil
	}
	from, err := s.transferAccount(ctx, tenantID, companyID, in.from)
	if err != nil {
		return nil, err
	}
	to, err := s.transferAccount(ctx, tenantID, companyID, in.to)
	if err != nil {
		return nil, err
	}
	t := &types.FundTransfer{
		ID: id, TenantID: tenantID, CompanyID: companyID, Kind: in.kind, Status: types.FundTransferPosted,
		FromAccountID: crud.Stringify(from["id"]), ToAccountID: crud.Stringify(to["id"]),
		Amount: in.amount, Currency: in.currency, ReceivedAmount: in.received, ReceivedCurrency: in.receivedCurrency,
		FeeAmount: in.fee, Reference: in.reference, Notes: in.notes, CreatedByID: tenant.FromContext(ctx).UserID,
	}
	if t.FromAccountID == t.ToAccountID {
		return nil, apperr.Validation("Choose two different accounts.")
	}
	if in.fee > 0 {
		if t.FeeAccountID, err = s.feeAccount(ctx, tenantID, companyID, in.feeAccount); err != nil {
			return nil, err
		}
	}
	today := localAccountingDay(time.Now(), s.companyLocation(ctx, companyID))
	if t.TransferDate = in.date; t.TransferDate.IsZero() {
		t.TransferDate = today
	}
	if t.TransferDate.After(today) {
		return nil, apperr.Validation("The transfer date is in the future. Use today or an earlier date.")
	}
	if t.TransferNumber, err = allocatePaymentNumber(ctx, s.deps.DB, tenantID, companyID, docnumber.FundTransferSeries, docnumber.FundTransferPrefix); err != nil {
		return nil, fmt.Errorf("transfer number: %w", err)
	}
	journal, err := s.postFundTransferJournal(ctx, t, from, to)
	if err != nil {
		return nil, err
	}
	t.JournalID = journal.ID
	if err := s.financeRepo.InsertFundTransfer(ctx, t); err != nil {
		return nil, fmt.Errorf("record transfer: %w", err)
	}
	stored, err := s.Repo().Get(ctx, fundTransferEntity, t.ID)
	if err != nil {
		return nil, fmt.Errorf("read transfer: %w", err)
	}
	if err := crud.PublishCreated(ctx, fundTransferEntity, t.ID, stored); err != nil {
		return nil, err
	}
	if err := s.recordAudit(ctx, tenantID, companyID, fundTransferEntity, t.ID, "transfer_funds", map[string]any{
		"transfer_number": t.TransferNumber, "kind": t.Kind, "journal_id": t.JournalID,
		"from_account_id": t.FromAccountID, "to_account_id": t.ToAccountID,
		"amount": t.Amount, "currency": t.Currency, "fee_amount": t.FeeAmount,
	}); err != nil {
		return nil, err
	}
	return t, nil
}

func (s *DefaultService) postFundTransferJournal(ctx context.Context, t *types.FundTransfer, from, to map[string]any) (*types.Journal, error) {
	label := "Transfer " + t.TransferNumber
	sent, err := s.documentFXFor(ctx, t.TenantID, t.CompanyID, t.Currency, t.TransferDate, label)
	if err != nil {
		return nil, err
	}
	received := sent
	if t.ReceivedCurrency != t.Currency {
		if received, err = s.documentFXFor(ctx, t.TenantID, t.CompanyID, t.ReceivedCurrency, t.TransferDate, label); err != nil {
			return nil, err
		}
	}
	fromName, toName := crud.Stringify(from["account_name"]), crud.Stringify(to["account_name"])
	note := func(text string) string {
		if t.Reference != "" {
			text += " (" + t.Reference + ")"
		}
		return text
	}
	sentBase, receivedBase, feeBase := sent.toBase(t.Amount), received.toBase(t.ReceivedAmount), sent.toBase(t.FeeAmount)
	if sentBase <= 0 || receivedBase <= 0 {
		return nil, apperr.Validation("The amount is too small to post in the company currency.")
	}
	// The amount and its fee are separate credits: a bank statement lists
	// them as one line or as two.
	lines := []types.TransactionLedger{
		{AccountID: t.ToAccountID, AccountType: accountSubtype(to), Debit: receivedBase, Notes: note("Transfer from " + fromName)},
		{AccountID: t.FromAccountID, AccountType: accountSubtype(from), Credit: sentBase, Notes: note("Transfer to " + toName)},
	}
	if feeBase > 0 {
		lines = append(lines,
			types.TransactionLedger{AccountID: t.FeeAccountID, Debit: feeBase, Notes: note("Fee on transfer to " + toName)},
			types.TransactionLedger{AccountID: t.FromAccountID, AccountType: accountSubtype(from), Credit: feeBase, Notes: note("Fee on transfer to " + toName)})
	}
	if diff := sent.roundBase(receivedBase - sentBase); diff != 0 {
		fxAccount, err := s.postingAccount(ctx, t.TenantID, t.CompanyID, "exchange_gain_loss")
		if err != nil {
			return nil, err
		}
		line := types.TransactionLedger{AccountID: fxAccount, AccountType: "exchange_gain_loss", Notes: "Exchange difference on " + label}
		if diff > 0 {
			line.Credit = diff
		} else {
			line.Debit = -diff
		}
		lines = append(lines, line)
	}
	var total float64
	for _, l := range lines {
		total += l.Debit
	}
	now := time.Now()
	journal := &types.Journal{
		BaseModel:       types.BaseModel{ID: uuid.NewString(), TenantID: t.TenantID, CompanyID: t.CompanyID, CreatedAt: now, UpdatedAt: now},
		JournalType:     fundTransferReference,
		Status:          "posted",
		ReferenceType:   fundTransferReference,
		ReferenceID:     t.ID,
		ReferenceNumber: t.TransferNumber,
		DedupeKey:       documentJournalKey(fundTransferReference, t.ID),
		TotalDebit:      sent.roundBase(total),
		TotalCredit:     sent.roundBase(total),
		IsAutoGenerated: true,
		Description:     label + ": " + fromName + " to " + toName,
		Notes:           strings.Join(nonEmpty(t.Notes, sent.note(), distinctNote(sent, received)), "\n"),
		PostedBy:        t.CreatedByID,
		JournalDate:     &t.TransferDate,
	}
	stampLedgerLines(lines, journal)
	if err := s.persistJournal(ctx, journal, lines); err != nil {
		return nil, err
	}
	return journal, nil
}

func distinctNote(sent, received documentFX) string {
	if sent.Currency == received.Currency {
		return ""
	}
	return received.note()
}

func nonEmpty(values ...string) []string {
	var out []string
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			out = append(out, v)
		}
	}
	return out
}

func (s *DefaultService) transferAccount(ctx context.Context, tenantID, companyID, ref string) (map[string]any, error) {
	account, err := s.activeChartAccount(ctx, tenantID, companyID, ref, "account")
	if err != nil {
		return nil, err
	}
	if !transferAccounts.has(account) {
		return nil, apperr.Validation(fmt.Sprintf("Money is transferred between cash, bank, safe, card clearing and credit card accounts. %s is not one of them.", crud.Stringify(account["account_name"])))
	}
	return account, nil
}

// feeAccount is the expense account a bank or card fee posts to: the one
// named, otherwise the company's bank_charges posting account.
func (s *DefaultService) feeAccount(ctx context.Context, tenantID, companyID, ref string) (string, error) {
	if ref == "" {
		return s.postingAccount(ctx, tenantID, companyID, "bank_charges")
	}
	account, err := s.activeChartAccount(ctx, tenantID, companyID, ref, "fee account")
	if err != nil {
		return "", err
	}
	if !strings.EqualFold(crud.Stringify(account["account_type"]), "expense") {
		return "", apperr.Validation("A fee is posted to an expense account.")
	}
	return crud.Stringify(account["id"]), nil
}

// VoidFundTransfer takes a transfer back: its journal is reversed (dated the
// transfer's day while that period is open, otherwise today) and the transfer
// is marked voided. The card sales a payout settled, and the statement line
// matched to it, are free again. Voiding it again answers with the voided
// transfer.
func (s *DefaultService) VoidFundTransfer(ctx context.Context, req types.VoidFundTransferRequest) (*types.FundTransfer, error) {
	ctx = s.ContextWithOp(ctx, "VoidFundTransfer")
	id, reason := strings.TrimSpace(req.TransferID), strings.TrimSpace(req.Reason)
	if id == "" {
		return nil, apperr.Validation("transfer_id is required")
	}
	if reason == "" {
		return nil, apperr.Validation("Say why the transfer is voided.")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	tenantID, companyID := resolved.TenantID, resolved.CompanyID
	var out *types.FundTransfer
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		t, err := s.financeRepo.LockFundTransfer(txCtx, tenantID, companyID, id)
		if err != nil {
			return fmt.Errorf("load transfer: %w", err)
		}
		if t == nil {
			return apperr.NotFound(fundTransferEntity, id)
		}
		out = t
		if t.Status == types.FundTransferVoided {
			t.AlreadyRecorded = true
			return nil
		}
		posted, err := s.Repo().Get(txCtx, fundTransferEntity, t.ID)
		if err != nil {
			return fmt.Errorf("read transfer: %w", err)
		}
		lines, err := s.reversalLinesForJournal(txCtx, tenantID, companyID, t.JournalID)
		if err != nil {
			return err
		}
		date, err := s.reversalPostingDate(txCtx, tenantID, companyID, t.TransferDate)
		if err != nil {
			return err
		}
		now := time.Now()
		reversal, err := s.postReversal(txCtx, tenantID, companyID, lines, reversalPosting{
			created: now, date: date, referenceType: fundTransferReference, referenceID: t.ID, number: t.TransferNumber,
			key: documentJournalKey("fund_transfer_void", t.ID), description: "Void of transfer " + t.TransferNumber, reason: reason,
		})
		if err != nil {
			return err
		}
		t.Status, t.VoidJournalID, t.VoidReason, t.VoidedAt = types.FundTransferVoided, reversal.ID, reason, &now
		t.VoidedByID = tenant.FromContext(txCtx).UserID
		if err := s.financeRepo.MarkFundTransferVoided(txCtx, t); err != nil {
			return err
		}
		voided, err := s.Repo().Get(txCtx, fundTransferEntity, t.ID)
		if err != nil {
			return fmt.Errorf("read transfer: %w", err)
		}
		if err := crud.PublishStatusChange(txCtx, fundTransferEntity, t.ID, posted, voided); err != nil {
			return err
		}
		if t.Kind == types.FundTransferKindCardSettlement {
			if err := s.financeRepo.DeleteCardSettlementLines(txCtx, tenantID, companyID, t.ID); err != nil {
				return fmt.Errorf("free settled card sales: %w", err)
			}
		}
		// The statement line it was matched to is some other movement.
		if err := s.unmatchLinesOfJournal(txCtx, resolved, t.JournalID); err != nil {
			return err
		}
		return s.recordAudit(txCtx, tenantID, companyID, fundTransferEntity, t.ID, "void_fund_transfer", map[string]any{
			"transfer_number": t.TransferNumber, "void_journal_id": t.VoidJournalID, "reason": reason,
		})
	})
	if err != nil {
		return nil, err
	}
	s.afterFundTransfer(ctx, out, "void_fund_transfer")
	return out, nil
}
