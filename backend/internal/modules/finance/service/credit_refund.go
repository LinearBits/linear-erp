package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// GetRefundableCredit lists the credit a customer (side receivable) or a
// supplier (side payable) has open by currency: the credits a refund would
// pay back, oldest first.
func (s *DefaultService) GetRefundableCredit(ctx context.Context, req types.GetRefundableCreditRequest) (*types.RefundableCredit, error) {
	rs, err := refundSideOf(req.Side)
	if err != nil {
		return nil, err
	}
	partyID := strings.TrimSpace(req.PartyID)
	if partyID == "" {
		return nil, apperr.Validation("party_id is required: the customer or supplier whose credit is refunded")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	base, err := s.companyBaseCurrency(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	sources, err := s.refundSources(ctx, resolved.TenantID, resolved.CompanyID, rs, partyID, base, false)
	if err != nil {
		return nil, err
	}
	currencies := groupRefundSources(sources, base)
	waiting, err := s.refundsAwaitingApproval(ctx, resolved.TenantID, resolved.CompanyID, rs, partyID, base)
	if err != nil {
		return nil, err
	}
	for i := range currencies {
		currencies[i].AwaitingApproval = waiting[currencies[i].Currency]
	}
	return &types.RefundableCredit{
		Side: rs.side, PartyID: partyID, BaseCurrency: base, Currencies: currencies,
	}, nil
}

// refundsAwaitingApproval totals, by currency, the party's refunds held
// pending for their approval chain.
func (s *DefaultService) refundsAwaitingApproval(ctx context.Context, tenantID, companyID string, rs refundSide, partyID, base string) (map[string]float64, error) {
	minor := map[string]int64{}
	pageSize := int32(pagination.InternalScanBatch)
	for offset := int32(0); ; offset += pageSize {
		page, _, err := s.payments.Repo().List(ctx, "Payment", map[string]any{
			"tenant_id": tenantID, "company_id": companyID, rs.partyField: partyID,
			"payment_type": rs.paymentType, "status": "pending", "__skip_total": true,
		}, pageSize, offset)
		if err != nil {
			return nil, fmt.Errorf("list refunds awaiting approval: %w", err)
		}
		for _, row := range page {
			if conv.ToBool(row["voided"]) || row["voided_at"] != nil {
				continue
			}
			currency := documentCurrency(row, base)
			minor[currency] += money.ToMinor(conv.ToFloat64(row["amount"]), money.Decimals(currency))
		}
		if int32(len(page)) < pageSize {
			break
		}
	}
	out := make(map[string]float64, len(minor))
	for currency, m := range minor {
		out[currency] = money.FromMinor(m, money.Decimals(currency))
	}
	return out, nil
}

// refundInput is a validated RefundCreditRequest.
type refundInput struct {
	rs        refundSide
	partyID   string
	amount    float64
	currency  string
	account   string
	date      time.Time // zero: today
	reference string
	notes     string
	sourceIDs []string
	key       string
}

func parseRefundRequest(req types.RefundCreditRequest) (refundInput, error) {
	rs, err := refundSideOf(req.Side)
	if err != nil {
		return refundInput{}, err
	}
	in := refundInput{
		rs: rs, partyID: strings.TrimSpace(req.PartyID), amount: req.Amount,
		currency: normalizeCurrencyCode(req.Currency), account: strings.TrimSpace(req.PaymentAccountID),
		reference: strings.TrimSpace(req.Reference), notes: strings.TrimSpace(req.Notes),
		key: strings.TrimSpace(req.IdempotencyKey),
	}
	if in.partyID == "" {
		return in, apperr.Validation("party_id is required: the customer or supplier whose credit is refunded")
	}
	if !(in.amount > 0) || math.IsInf(in.amount, 0) {
		return in, apperr.Validation("amount must be positive")
	}
	if in.account == "" {
		if rs.side == types.SidePayable {
			return in, apperr.Validation("Choose the cash or bank account the supplier's refund is paid into.")
		}
		return in, apperr.Validation("Choose the cash or bank account the refund is paid from.")
	}
	if raw := strings.TrimSpace(req.Date); raw != "" {
		d, err := time.Parse("2006-01-02", raw)
		if err != nil {
			return in, apperr.Validation("date must be a YYYY-MM-DD date")
		}
		in.date = d
	}
	if in.key == "" {
		return in, apperr.Validation("idempotency_key is required")
	}
	for _, id := range req.SourceIDs {
		if id = strings.TrimSpace(id); id != "" && !slices.Contains(in.sourceIDs, id) {
			in.sourceIDs = append(in.sourceIDs, id)
		}
	}
	return in, nil
}

// RefundCredit pays a party's credit balance back. A customer is paid out of
// a cash or bank account (Dr accounts receivable / Cr cash); a supplier pays
// what it owes back into one (Dr cash / Cr accounts payable). The refund is a
// payment (customer_refund or supplier_refund) that consumes the party's open
// credits in its currency oldest first (or the ones named): an issued credit
// note's balance goes down, and so does a payment's unapplied part. When an
// active approval chain covers the refund's amount in the company's base
// currency (a customer_refund chain for a customer's refund, the
// supplier_payment chain for a supplier's), the payment is held pending and
// routed to that chain instead of posting at once; approving the request
// consumes the credits and posts the journal, rejecting it cancels the
// payment. A refund dated in a closed fiscal period is refused, chain or not.
// The party is locked so a concurrent refund or application cannot spend the
// same credit twice. A retry with the same idempotency key returns the first
// refund; voiding a completed refund payment restores the credit.
func (s *DefaultService) RefundCredit(ctx context.Context, req types.RefundCreditRequest) (*types.RefundCreditResponse, error) {
	ctx = s.ContextWithOp(ctx, "RefundCredit")
	in, err := parseRefundRequest(req)
	if err != nil {
		return nil, err
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	tenantID, companyID := resolved.TenantID, resolved.CompanyID
	if companyID == "" {
		return nil, apperr.Validation("select a company to refund a credit")
	}
	base, err := s.companyBaseCurrency(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	if in.currency == "" {
		in.currency = base
	}
	decimals := money.Decimals(in.currency)
	if _, whole := ledgerMinor(in.amount, decimals); !whole {
		return nil, apperr.Validation(fmt.Sprintf("amount must be a whole number of %s minor units (%d decimals)", in.currency, decimals))
	}
	in.amount = money.Round(in.amount, decimals)
	refundID := uuid.NewSHA1(uuid.NameSpaceOID, []byte(tenantID+"|"+companyID+"|credit-refund|"+in.key)).String()

	var out *types.RefundCreditResponse
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		existing, err := s.payments.Repo().Get(txCtx, "Payment", refundID)
		if err != nil && !apperr.IsNotFound(err) {
			return fmt.Errorf("load refund: %w", err)
		}
		if existing != nil {
			out, err = s.replayRefund(txCtx, tenantID, companyID, base, in, existing)
			return err
		}
		out, err = s.recordRefund(txCtx, tenantID, companyID, base, refundID, in)
		return err
	})
	if err != nil {
		return nil, err
	}
	if !out.AlreadyRecorded {
		if out.Status == "pending" {
			logging.LogAuditTrail(ctx, "finance.credit_refund.submitted", "Payment", out.PaymentID, "refund_credit",
				slog.String("side", in.rs.side), slog.String("party_id", in.partyID), slog.String("approval_id", out.ApprovalID))
		} else {
			logging.LogAuditTrail(ctx, "finance.credit_refund.recorded", "Payment", out.PaymentID, "refund_credit",
				slog.String("side", in.rs.side), slog.String("party_id", in.partyID), slog.String("journal_id", out.JournalID))
		}
	}
	return out, nil
}

// replayRefund answers a retry: the refund the key already made, when it is
// the same refund.
func (s *DefaultService) replayRefund(ctx context.Context, tenantID, companyID, base string, in refundInput, existing map[string]any) (*types.RefundCreditResponse, error) {
	decimals := money.Decimals(in.currency)
	if !rowInScope(existing, tenantID, companyID) || crud.Stringify(existing["payment_type"]) != in.rs.paymentType ||
		crud.Stringify(existing[in.rs.partyField]) != in.partyID || documentCurrency(existing, base) != in.currency ||
		money.ToMinor(conv.ToFloat64(existing["amount"]), decimals) != money.ToMinor(in.amount, decimals) {
		return nil, apperr.Conflict("idempotency_key already belongs to a different refund")
	}
	id := crud.Stringify(existing["id"])
	status := crud.Stringify(existing["status"])
	out := &types.RefundCreditResponse{
		PaymentID: id, PaymentNumber: crud.Stringify(existing["payment_number"]), Status: status,
		Amount: in.amount, Currency: in.currency, Credits: []types.RefundedCredit{}, AlreadyRecorded: true,
	}
	if lowerStatus(status) == "pending" {
		if pending, err := approvalchain.PendingRequest(ctx, s.Repo(), in.rs.approvalRecord, id); err != nil {
			return nil, err
		} else if pending != nil {
			out.ApprovalID = crud.Stringify(pending["id"])
		}
	}
	if journal, err := s.financeRepo.GetJournalByDedupeKey(ctx, tenantID, companyID, documentJournalKey("payment", id)); err != nil {
		return nil, fmt.Errorf("refund journal: %w", err)
	} else if journal != nil {
		out.JournalID = journal.ID
	}
	allocs, err := s.financeRepo.CreditRefundAllocationsOf(ctx, tenantID, companyID, id)
	if err != nil {
		return nil, fmt.Errorf("refund credits: %w", err)
	}
	for _, a := range allocs {
		out.Credits = append(out.Credits, types.RefundedCredit{Kind: a.SourceType, ID: a.SourceID, Number: s.creditNumber(ctx, a), Amount: a.Amount})
	}
	sources, err := s.refundSources(ctx, tenantID, companyID, in.rs, in.partyID, base, false)
	if err != nil {
		return nil, err
	}
	out.Remaining = availableIn(sources, in.currency)
	return out, nil
}

func (s *DefaultService) creditNumber(ctx context.Context, a types.CreditRefundAllocation) string {
	entity, field := "Payment", "payment_number"
	if a.SourceType == types.AllocationCreditNote {
		entity, field = "Invoice", "invoice_number"
	}
	if row, err := s.Repo().Get(ctx, entity, a.SourceID); err == nil && row != nil {
		return crud.Stringify(row[field])
	}
	return ""
}

func availableIn(sources []refundSource, currency string) float64 {
	var total float64
	for _, src := range sources {
		if src.currency == currency {
			total += src.open
		}
	}
	return money.Round(total, money.Decimals(currency))
}

// recordRefund makes the refund inside the posting transaction.
func (s *DefaultService) recordRefund(ctx context.Context, tenantID, companyID, base, refundID string, in refundInput) (*types.RefundCreditResponse, error) {
	rs := in.rs
	parties, _, err := s.Repo().ListForUpdate(ctx, rs.partyEntity, map[string]any{
		"id": in.partyID, "tenant_id": tenantID, "company_id": companyID, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return nil, fmt.Errorf("lock %s: %w", rs.noun, err)
	}
	if len(parties) == 0 {
		return nil, apperr.NotFound(strings.ToUpper(rs.noun[:1])+rs.noun[1:], in.partyID)
	}
	partyName := rs.partyName(parties[0])
	today := localAccountingDay(time.Now(), s.companyLocation(ctx, companyID))
	day := in.date
	if day.IsZero() {
		day = today
	}
	if day.After(today) {
		return nil, apperr.Validation("The refund date is in the future. Use today or an earlier date.")
	}
	account, err := s.cashOrBankAccount(ctx, tenantID, companyID, in.account, rs.accountKind())
	if err != nil {
		return nil, err
	}
	all, err := s.refundSources(ctx, tenantID, companyID, rs, in.partyID, base, true)
	if err != nil {
		return nil, err
	}
	sources, err := pickRefundSources(all, in, rs, day)
	if err != nil {
		return nil, err
	}
	available := availableIn(sources, in.currency)
	if available <= 0 {
		return nil, apperr.Validation(fmt.Sprintf("This %s has no %s credit to refund.", rs.noun, in.currency))
	}
	if exceedsAmount(in.amount, available, in.currency) {
		d := money.Decimals(in.currency)
		return nil, apperr.Validation(fmt.Sprintf("The refund of %s %.*f is more than the %s's %s %.*f credit. Refund %.*f or less.",
			in.currency, d, in.amount, rs.noun, in.currency, d, available, d, available))
	}
	number, err := allocatePaymentNumber(ctx, s.deps.DB, tenantID, companyID, docnumber.PaymentSeries, docnumber.PaymentPrefix)
	if err != nil {
		return nil, fmt.Errorf("payment number: %w", err)
	}
	fx, err := s.documentFXFor(ctx, tenantID, companyID, in.currency, day, "Refund "+number)
	if err != nil {
		return nil, err
	}
	accountID := crud.Stringify(account["id"])
	subtype := strings.ToLower(strings.TrimSpace(crud.Stringify(account["account_subtype"])))
	method, err := s.refundMethod(ctx, tenantID, companyID, account)
	if err != nil {
		return nil, err
	}
	// Chains are matched on the refund in the company's base currency, at the
	// refund day's rate.
	baseAmount := fx.toBase(in.amount)
	chain, err := approvalchain.Match(ctx, s.Repo(), rs.approvalRecord, baseAmount)
	if err != nil {
		return nil, err
	}
	status := "completed"
	if chain != nil {
		if err := s.refuseHoldInClosedPeriod(ctx, tenantID, companyID, day); err != nil {
			return nil, err
		}
		status = "pending"
	}
	caller := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	now := time.Now()
	row := map[string]any{
		"id": refundID, "tenant_id": tenantID, "company_id": companyID,
		"payment_type": rs.paymentType, "payment_number": number, "direction": rs.direction, "status": status,
		"amount": in.amount, "currency": in.currency, "exchange_rate": fx.Rate, "paid_at": day,
		"payment_method": method, "bank_account": accountID, "payment_account_id": accountID, "reference_number": in.reference,
		rs.partyField: in.partyID,
		"raw_payload": map[string]any{
			"source": "credit_refund", "side": rs.side, "payment_account_id": accountID,
			"payment_account_code": crud.Stringify(account["account_code"]), "notes": in.notes,
			"source_ids": in.sourceIDs, "idempotency_key": in.key, "refund_date": day.Format(time.DateOnly),
		},
		"created_at": now, "updated_at": now,
	}
	if partyName != "" {
		row[strings.TrimSuffix(rs.partyField, "_id")+"_name"] = partyName
	}
	if caller != "" {
		row["created_by"], row["created_by_id"] = caller, caller
	}
	if _, err := s.payments.Repo().Create(ctx, "Payment", row); err != nil {
		return nil, fmt.Errorf("record refund: %w", err)
	}
	if chain != nil {
		reference := strings.Join(strings.Fields(strings.Join([]string{number, partyName, in.reference}, " ")), " ")
		approval, err := approvalchain.Open(ctx, s.Repo(), *chain, rs.approvalRecord, refundID, reference,
			baseAmount, []string{caller}, now)
		if err != nil {
			return nil, err
		}
		return &types.RefundCreditResponse{
			PaymentID: refundID, PaymentNumber: number, Status: "pending", ApprovalID: crud.Stringify(approval["id"]),
			Amount: in.amount, Currency: in.currency, Credits: []types.RefundedCredit{}, Remaining: available,
		}, nil
	}
	return s.settleAndPostRefund(ctx, tenantID, companyID, base, refundID, number, partyName, in, fx, accountID, subtype, method, day, sources, available, caller)
}

// settleAndPostRefund consumes the chosen open credits, posts the refund
// journal, refreshes party balances and publishes the payment event.
func (s *DefaultService) settleAndPostRefund(
	ctx context.Context, tenantID, companyID, base, refundID, number, partyName string, in refundInput,
	fx documentFX, accountID, subtype, method string, day time.Time, sources []refundSource, available float64, actor string,
) (*types.RefundCreditResponse, error) {
	rs := in.rs
	out := &types.RefundCreditResponse{
		PaymentID: refundID, PaymentNumber: number, Status: "completed",
		Amount: in.amount, Currency: in.currency, Credits: []types.RefundedCredit{},
	}
	baseDecimals := money.Decimals(base)
	left := in.amount
	var relief float64
	for _, src := range sources {
		if left <= 0 {
			break
		}
		take := money.Round(math.Min(left, src.open), money.Decimals(in.currency))
		if take <= 0 {
			continue
		}
		if err := s.financeRepo.CreateCreditRefundAllocation(ctx, &types.CreditRefundAllocation{
			TenantID: tenantID, CompanyID: companyID, RefundID: refundID, SourceType: src.kind, SourceID: src.id,
			Amount: take, AllocatedOn: day, CreatedBy: actor,
		}); err != nil {
			return nil, fmt.Errorf("record refunded credit: %w", err)
		}
		if src.kind == types.AllocationCreditNote {
			if err := s.setInvoiceSettlement(ctx, src.row, src.used+take, src.open-take, day); err != nil {
				return nil, err
			}
		}
		relief = money.Round(relief+cumulativeBase(src.used, take, src.rate, baseDecimals), baseDecimals)
		left = money.Round(left-take, money.Decimals(in.currency))
		out.Credits = append(out.Credits, types.RefundedCredit{Kind: src.kind, ID: src.id, Number: src.number, Amount: take})
	}
	journalID, err := s.postRefundJournal(ctx, tenantID, companyID, refundID, number, partyName, in, fx, accountID, subtype, relief, day)
	if err != nil {
		return nil, err
	}
	out.JournalID = journalID
	out.Remaining = money.Round(available-in.amount, money.Decimals(in.currency))

	customerID, supplierID := in.partyID, ""
	event := events.PaymentSent
	if rs.side == types.SidePayable {
		customerID, supplierID, event = "", in.partyID, events.PaymentReceived
	}
	if err := s.refreshPartyBalances(ctx, tenantID, companyID, customerID, supplierID, false); err != nil {
		return nil, err
	}
	if err := s.payments.PublishEventTx(ctx, event, tenantID, companyID, refundID, map[string]any{
		"id": refundID, "payment_number": number, "payment_type": rs.paymentType, "direction": rs.direction,
		"amount": in.amount, "currency": in.currency, "payment_method": method,
		"customer_id": customerID, "supplier_id": supplierID, "reference_number": in.reference,
	}); err != nil {
		return nil, fmt.Errorf("publish refund event: %w", err)
	}
	return out, nil
}

// pickRefundSources keeps the credits in the refund's currency, narrowed to
// the ones it names (each must be open credit of the party in it).
//
// A refund pays back only credit that existed on its day: one dated before a
// credit note was issued or a receipt was paid would post before the credit
// it relieves, leaving the ledger and the open items as of that day apart.
// Picked oldest first, credits dated after the refund are left for a later
// one; a named credit dated after it is refused.
func pickRefundSources(all []refundSource, in refundInput, rs refundSide, day time.Time) ([]refundSource, error) {
	refundDay := day.Format(time.DateOnly)
	var sources []refundSource
	var later []refundSource
	for _, src := range all {
		if src.currency != in.currency || (len(in.sourceIDs) > 0 && !slices.Contains(in.sourceIDs, src.id)) {
			continue
		}
		if !src.date.IsZero() && src.date.Format(time.DateOnly) > refundDay {
			later = append(later, src)
			continue
		}
		sources = append(sources, src)
	}
	for _, id := range in.sourceIDs {
		if i := slices.IndexFunc(later, func(src refundSource) bool { return src.id == id }); i >= 0 {
			return nil, apperr.Validation(fmt.Sprintf("Credit %s dates from %s, after the refund date %s. Date the refund on or after %s.",
				refundCreditName(later[i]), later[i].date.Format(time.DateOnly), refundDay, later[i].date.Format(time.DateOnly)))
		}
		if !slices.ContainsFunc(sources, func(src refundSource) bool { return src.id == id }) {
			return nil, apperr.Validation(fmt.Sprintf("Credit %s is not open %s credit of this %s. Refresh the page and choose again.", id, in.currency, rs.noun))
		}
	}
	if len(sources) == 0 && len(later) > 0 {
		first := later[0].date
		for _, src := range later[1:] {
			if src.date.Before(first) {
				first = src.date
			}
		}
		return nil, apperr.Validation(fmt.Sprintf("This %s's %s credit dates from %s, after the refund date %s. Date the refund on or after %s.",
			rs.noun, in.currency, first.Format(time.DateOnly), refundDay, first.Format(time.DateOnly)))
	}
	return sources, nil
}

// refundCreditName is how a refund's messages name a credit: its number, else its id.
func refundCreditName(src refundSource) string {
	if strings.TrimSpace(src.number) != "" {
		return src.number
	}
	return src.id
}

// exceedsAmount reports amount over limit by at least one minor unit of the
// currency.
func exceedsAmount(amount, limit float64, currency string) bool {
	d := money.Decimals(currency)
	return money.ToMinor(amount, d) > money.ToMinor(limit, d)
}

// postRefundJournal posts the refund: the control account (tagged with the
// party) is relieved at the rates the credits were booked at, the cash or
// bank account moves at the refund day's rate, and any difference is a
// realized exchange gain or loss.
func (s *DefaultService) postRefundJournal(
	ctx context.Context, tenantID, companyID, refundID, number, partyName string, in refundInput,
	fx documentFX, accountID, subtype string, relief float64, day time.Time,
) (string, error) {
	rs := in.rs
	control, err := s.postingAccount(ctx, tenantID, companyID, rs.control)
	if err != nil {
		return "", err
	}
	cashAmount := fx.toBase(in.amount)
	cashLine := types.TransactionLedger{AccountID: accountID, AccountType: subtype, Status: "posted"}
	controlLine := types.TransactionLedger{AccountID: control, AccountType: rs.control, Status: "posted"}
	description := "Refund to customer"
	if rs.side == types.SidePayable {
		description = "Refund from supplier"
		cashLine.Debit, cashLine.Notes = cashAmount, "Cash/bank debit for refund "+number
		controlLine.Credit, controlLine.SupplierID, controlLine.Notes = relief, in.partyID, "AP credit for refund "+number
	} else {
		controlLine.Debit, controlLine.CustomerID, controlLine.Notes = relief, in.partyID, "AR debit for refund "+number
		cashLine.Credit, cashLine.Notes = cashAmount, "Cash/bank credit for refund "+number
	}
	if partyName != "" {
		description += " " + partyName
	}
	lines := []types.TransactionLedger{controlLine, cashLine}
	if diff := fx.roundBase((cashLine.Debit + controlLine.Debit) - (cashLine.Credit + controlLine.Credit)); diff != 0 {
		fxAccount, err := s.postingAccount(ctx, tenantID, companyID, "exchange_gain_loss")
		if err != nil {
			return "", err
		}
		fxLine := types.TransactionLedger{AccountID: fxAccount, AccountType: "exchange_gain_loss", Status: "posted",
			Notes: "Realized exchange difference for refund " + number}
		if diff > 0 {
			fxLine.Credit = diff
		} else {
			fxLine.Debit = -diff
		}
		lines = append(lines, fxLine)
	}
	var total float64
	for _, l := range lines {
		total += l.Debit
	}
	now := time.Now()
	notes := fx.note()
	if in.notes != "" {
		notes = strings.TrimSpace(in.notes + "\n" + notes)
	}
	journal := &types.Journal{
		BaseModel:       types.BaseModel{ID: uuid.New().String(), TenantID: tenantID, CompanyID: companyID, CreatedAt: now, UpdatedAt: now},
		JournalType:     "payment",
		Status:          "posted",
		ReferenceType:   "payment",
		ReferenceID:     refundID,
		DedupeKey:       documentJournalKey("payment", refundID),
		ReferenceNumber: number,
		TotalDebit:      fx.roundBase(total),
		TotalCredit:     fx.roundBase(total),
		IsAutoGenerated: true,
		Description:     description + " (" + number + ")",
		Notes:           notes,
		JournalDate:     &day,
	}
	stampLedgerLines(lines, journal)
	if err := s.persistJournal(ctx, journal, lines); err != nil {
		return "", fmt.Errorf("post refund journal: %w", err)
	}
	return journal.ID, nil
}
