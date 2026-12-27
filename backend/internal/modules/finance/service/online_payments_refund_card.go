package service

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A card refund moves money at the provider, outside any transaction, so it is
// kept in three steps: a pending payment that already took the customer's
// credit, the provider call, and the journal that completes the payment. A
// refund that stops after the first step is finished by asking again, or let
// go by cancelling its payment, which opens the credit again.
const (
	cardRefundSource = "online_refund"

	// The provider answers within 15 seconds per payment, and a refund spans
	// five at most.
	cardRefundSendTimeout   = 90 * time.Second
	cardRefundRecordTimeout = 30 * time.Second
	// cardRefundLease outlasts both, so whoever holds it is the only sender.
	cardRefundLease = 3 * time.Minute
)

// isCardRefund reports a refund payment made through the payment provider.
func isCardRefund(row map[string]any) bool {
	return crud.Stringify(decodeRefundRawPayload(row["raw_payload"])["source"]) == cardRefundSource
}

// refuseCardRefundInFlight refuses to touch a card refund somebody may still
// be sending.
func refuseCardRefundInFlight(row map[string]any) error {
	if lowerStatus(row["status"]) != "pending" || !isCardRefund(row) || !cardRefundBeingSent(row, time.Now()) {
		return nil
	}
	return apperr.Conflict("Refund " + crud.Stringify(row["payment_number"]) + " is being sent to the customer's card now. Try again in a few minutes.")
}

// stopCardRefund lets go of an unfinished card refund at the provider's end.
// It refuses one that may still be sent, or whose money is known to have gone
// back. Any other payment is left alone.
func (s *DefaultService) stopCardRefund(ctx context.Context, row map[string]any) error {
	if lowerStatus(row["status"]) != "pending" || !isCardRefund(row) {
		return nil
	}
	if conv.ToBool(decodeRefundRawPayload(row["raw_payload"])["money_sent"]) {
		return apperr.Conflict("The money of refund " + crud.Stringify(row["payment_number"]) + " already went back to the customer's card. Finish the refund on its invoice.")
	}
	if err := refuseCardRefundInFlight(row); err != nil {
		return err
	}
	return s.deps.OnlinePay.AbandonRefund(ctx, cardRefundKey(crud.Stringify(row["id"])))
}

// cardRefundKey names a card refund to the provider.
func cardRefundKey(paymentID string) string { return "invoice-refund:" + paymentID }

func cardRefundBeingSent(row map[string]any, now time.Time) bool {
	at, err := time.Parse(time.RFC3339Nano, crud.Stringify(decodeRefundRawPayload(row["raw_payload"])["sending_since"]))
	return err == nil && now.Sub(at) < cardRefundLease
}

// cardRefund is a card refund whose credit is taken.
type cardRefund struct {
	paymentID, number, currency, providerRefundID string
	amount                                        decimal.Decimal
	// completed: the books have it. sent: the money went back. resumed: an
	// earlier call may have asked the provider already.
	completed, sent, resumed bool
}

func (r *cardRefund) response() *refundInvoiceCardResponse {
	return &refundInvoiceCardResponse{
		PaymentID: r.paymentID, ProviderRefundID: r.providerRefundID, Amount: r.amount.InexactFloat64(), Currency: r.currency,
	}
}

func (s *DefaultService) refundOnlineInvoiceCard(ctx context.Context, pay *onlinepay.Service, req refundInvoiceCardRequest) (*refundInvoiceCardResponse, error) {
	req.InvoiceID, req.Reason = strings.TrimSpace(req.InvoiceID), strings.TrimSpace(req.Reason)
	req.IdempotencyKey = strings.TrimSpace(req.IdempotencyKey)
	switch {
	case req.InvoiceID == "":
		return nil, apperr.Validation("invoice_id is required")
	case !(req.Amount > 0):
		return nil, apperr.Validation("amount must be more than zero")
	case req.Reason == "":
		return nil, apperr.Validation("reason is required")
	case len([]rune(req.Reason)) > 200:
		return nil, apperr.Validation("reason must be 200 characters or fewer")
	case req.IdempotencyKey == "":
		return nil, apperr.Validation("idempotency_key is required")
	case db.TxFromContext(ctx) != nil:
		return nil, apperr.Internal("card refunds cannot run inside a database transaction", nil)
	}
	invoice, err := s.Repo().Get(ctx, "Invoice", req.InvoiceID)
	if err != nil {
		return nil, err
	}
	if invoice == nil || !s.authz.PassesDataScope(ctx, "Invoice", invoice) {
		return nil, apperr.NotFound("Invoice", req.InvoiceID)
	}
	refund, err := s.reserveCardRefund(ctx, pay, invoice, req)
	if err != nil {
		return nil, err
	}
	if refund.completed {
		return refund.response(), nil
	}

	// From here the money may move: the caller hanging up must not stop it half way.
	ctx = context.WithoutCancel(ctx)
	if !refund.sent {
		sendCtx, cancelSend := context.WithTimeout(ctx, cardRefundSendTimeout)
		defer cancelSend()
		back, err := pay.Refund(sendCtx, onlinepay.RefundOrder{
			Purpose: onlinepay.PurposeInvoice, ReferenceID: req.InvoiceID, Key: cardRefundKey(refund.paymentID), Amount: refund.amount,
		})
		if err != nil {
			return nil, s.cardRefundNotSent(ctx, refund, err)
		}
		refund.sent, refund.providerRefundID = true, back.ProviderRefundID
	}
	recordCtx, cancelRecord := context.WithTimeout(ctx, cardRefundRecordTimeout)
	defer cancelRecord()
	if err := s.completeCardRefund(recordCtx, refund); err != nil {
		s.endCardRefundSend(ctx, refund)
		return nil, apperr.Conflict("The money went back to the customer's card, but refund " + refund.number +
			" is not in your books yet. Send the same refund again to finish it: the customer is not paid twice. " + apperr.ClientMessage(err))
	}
	logging.LogAuditTrail(ctx, "finance.card_refund.recorded", "Payment", refund.paymentID, "refund_online_invoice",
		slog.String("invoice_id", req.InvoiceID), slog.String("provider_refund_id", refund.providerRefundID))
	return refund.response(), nil
}

// reserveCardRefund finds the refund the key names, or checks everything the
// books need and starts it: a pending payment that takes the customer's
// credit, so no other refund can spend it while the provider is asked.
func (s *DefaultService) reserveCardRefund(ctx context.Context, pay *onlinepay.Service, invoice map[string]any, req refundInvoiceCardRequest) (*cardRefund, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	tenantID, companyID := resolved.TenantID, resolved.CompanyID
	customerID := strings.TrimSpace(crud.Stringify(invoice["customer_id"]))
	if customerID == "" {
		return nil, apperr.Validation("This invoice has no customer to refund.")
	}
	attempts, err := pay.Attempts(ctx, onlinepay.AttemptFilter{Purpose: onlinepay.PurposeInvoice, ReferenceID: req.InvoiceID})
	if err != nil {
		return nil, err
	}
	base, err := s.companyBaseCurrency(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	paymentID := uuid.NewSHA1(uuid.NameSpaceOID, []byte(tenantID+"|"+companyID+"|online-refund|"+req.IdempotencyKey)).String()
	var out *cardRefund
	err = s.withJournalPostingTx(ctx, func(ctx context.Context, _ db.Tx) error {
		out = nil
		parties, _, err := s.Repo().ListForUpdate(ctx, customerRefundSide.partyEntity, map[string]any{
			"id": customerID, "tenant_id": tenantID, "company_id": companyID, "__skip_total": true,
		}, 1, 0)
		if err != nil {
			return fmt.Errorf("lock customer: %w", err)
		}
		if len(parties) == 0 {
			return apperr.NotFound("Customer", customerID)
		}
		existing, err := s.findCardRefund(ctx, tenantID, companyID, paymentID, base, req)
		if err != nil {
			return err
		}
		if existing != nil {
			out, err = s.resumeCardRefund(ctx, existing, base, req)
			return err
		}
		out, err = s.startCardRefund(ctx, startCardRefundInput{
			tenantID: tenantID, companyID: companyID, base: base, paymentID: paymentID, customerID: customerID,
			customerName: customerRefundSide.partyName(parties[0]), invoice: invoice, attempts: attempts, req: req,
		})
		return err
	})
	return out, err
}

// findCardRefund is the refund the request asks for again: the one its key
// made or finished, else one of this invoice that was not finished (a page
// opened again has lost the key).
func (s *DefaultService) findCardRefund(ctx context.Context, tenantID, companyID, paymentID, base string, req refundInvoiceCardRequest) (map[string]any, error) {
	existing, err := s.lockPaymentRow(ctx, tenantID, companyID, paymentID)
	if err != nil || existing != nil {
		return existing, err
	}
	rows, _, err := s.payments.Repo().ListForUpdate(ctx, "Payment", invoiceRefundFilter(tenantID, companyID, req.InvoiceID), maxInvoiceCardRefunds, 0)
	if err != nil {
		return nil, fmt.Errorf("list card refunds: %w", err)
	}
	for _, row := range rows {
		if isCardRefund(row) && slices.Contains(refundSourceIDs(decodeRefundRawPayload(row["raw_payload"])["other_keys"]), req.IdempotencyKey) {
			return row, nil
		}
	}
	for _, row := range rows {
		if !unfinishedCardRefundRow(row) {
			continue
		}
		if !sameCardRefund(row, base, req) {
			currency := documentCurrency(row, base)
			amount := fmt.Sprintf("%s %.*f", currency, money.Decimals(currency), conv.ToFloat64(row["amount"]))
			number := crud.Stringify(row["payment_number"])
			return nil, apperr.Conflict(fmt.Sprintf("Card refund %s of %s for this invoice is not finished. Send %s again to finish it, or cancel %s in Payments.",
				number, amount, amount, number))
		}
		return row, nil
	}
	return nil, nil
}

// maxInvoiceCardRefunds bounds the refunds looked at of one invoice.
const maxInvoiceCardRefunds = 200

func invoiceRefundFilter(tenantID, companyID, invoiceID string) map[string]any {
	return map[string]any{
		"tenant_id": tenantID, "company_id": companyID, "payment_type": types.PaymentTypeCustomerRefund,
		"reference_type": "invoice", "reference_id": invoiceID, "__skip_total": true,
	}
}

func unfinishedCardRefundRow(row map[string]any) bool {
	return isCardRefund(row) && lowerStatus(row["status"]) == "pending" && !conv.ToBool(row["voided"]) && row["voided_at"] == nil
}

// unfinishedCardRefund is a card refund that waits for somebody to send it again.
type unfinishedCardRefund struct {
	PaymentID     string  `json:"payment_id"`
	PaymentNumber string  `json:"payment_number"`
	Amount        float64 `json:"amount"`
	Currency      string  `json:"currency"`
}

func (s *DefaultService) unfinishedCardRefund(ctx context.Context, invoiceID string) (*unfinishedCardRefund, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	filter := invoiceRefundFilter(resolved.TenantID, resolved.CompanyID, invoiceID)
	filter["status"], filter["__full_row"] = "pending", true
	rows, _, err := s.payments.Repo().List(ctx, "Payment", filter, maxInvoiceCardRefunds, 0)
	if err != nil {
		return nil, fmt.Errorf("list card refunds: %w", err)
	}
	for _, row := range rows {
		if unfinishedCardRefundRow(row) {
			return &unfinishedCardRefund{
				PaymentID: crud.Stringify(row["id"]), PaymentNumber: crud.Stringify(row["payment_number"]),
				Amount: conv.ToFloat64(row["amount"]), Currency: crud.Stringify(row["currency"]),
			}, nil
		}
	}
	return nil, nil
}

func sameCardRefund(row map[string]any, base string, req refundInvoiceCardRequest) bool {
	decimals := money.Decimals(documentCurrency(row, base))
	return isCardRefund(row) && crud.Stringify(row["reference_id"]) == req.InvoiceID &&
		money.ToMinor(conv.ToFloat64(row["amount"]), decimals) == money.ToMinor(money.Round(req.Amount, decimals), decimals)
}

// resumeCardRefund answers for a refund that was started before.
func (s *DefaultService) resumeCardRefund(ctx context.Context, row map[string]any, base string, req refundInvoiceCardRequest) (*cardRefund, error) {
	if !sameCardRefund(row, base, req) {
		return nil, apperr.Conflict("idempotency_key already belongs to a different refund")
	}
	currency := documentCurrency(row, base)
	out := &cardRefund{
		paymentID: crud.Stringify(row["id"]), number: crud.Stringify(row["payment_number"]), currency: currency, resumed: true,
		amount:           decimal.NewFromFloat(conv.ToFloat64(row["amount"])).Round(int32(money.Decimals(currency))),
		providerRefundID: crud.Stringify(row["reference_number"]),
	}
	switch status := lowerStatus(row["status"]); {
	case status == "completed" && !conv.ToBool(row["voided"]) && row["voided_at"] == nil:
		out.completed = true
		return out, nil
	case status != "pending" || conv.ToBool(row["voided"]) || row["voided_at"] != nil:
		return nil, apperr.Validation("Card refund " + out.number + " was not made, or was cancelled or voided. Send the refund again to start a new one.")
	}
	if err := refuseCardRefundInFlight(row); err != nil {
		return nil, err
	}
	raw := decodeRefundRawPayload(row["raw_payload"])
	if conv.ToBool(raw["money_sent"]) {
		out.sent, out.providerRefundID = true, crud.Stringify(raw["provider_refund_id"])
	}
	if keys := refundSourceIDs(raw["other_keys"]); crud.Stringify(raw["idempotency_key"]) != req.IdempotencyKey && !slices.Contains(keys, req.IdempotencyKey) {
		raw["other_keys"] = append(keys, req.IdempotencyKey)
	}
	raw["sending_since"] = time.Now().Format(time.RFC3339Nano)
	return out, s.patchCardRefund(ctx, out.paymentID, map[string]any{"raw_payload": raw})
}

type startCardRefundInput struct {
	tenantID, companyID, base, paymentID, customerID, customerName string
	invoice                                                        map[string]any
	attempts                                                       []onlinepay.Attempt
	req                                                            refundInvoiceCardRequest
}

func (s *DefaultService) startCardRefund(ctx context.Context, in startCardRefundInput) (*cardRefund, error) {
	currency, refundable, receipts := cardRefundable(in.attempts, documentCurrency(in.invoice, in.base))
	if !refundable.IsPositive() {
		return nil, apperr.Conflict("No refundable online payment was found on this invoice.")
	}
	decimals := money.Decimals(currency)
	want := decimal.NewFromFloat(in.req.Amount).Round(int32(decimals))
	if !want.IsPositive() {
		return nil, apperr.Validation("amount must be more than zero")
	}
	if want.GreaterThan(refundable) {
		return nil, apperr.Validation(fmt.Sprintf("Only %s %s is left to refund on this invoice's online payments.", currency, refundable.StringFixed(int32(decimals))))
	}
	refund := refundInput{rs: customerRefundSide, partyID: in.customerID, amount: want.InexactFloat64(), currency: currency}
	day := localAccountingDay(time.Now(), s.companyLocation(ctx, in.companyID))
	if _, err := s.checkPostingPeriod(ctx, in.tenantID, in.companyID, day); err != nil {
		return nil, err
	}
	account, err := s.postingAccount(ctx, in.tenantID, in.companyID, "card_clearing")
	if err != nil {
		return nil, err
	}
	if _, err := s.postingAccount(ctx, in.tenantID, in.companyID, customerRefundSide.control); err != nil {
		return nil, err
	}
	number, err := allocatePaymentNumber(ctx, s.deps.DB, in.tenantID, in.companyID, docnumber.PaymentSeries, docnumber.PaymentPrefix)
	if err != nil {
		return nil, fmt.Errorf("payment number: %w", err)
	}
	fx, err := s.documentFXFor(ctx, in.tenantID, in.companyID, currency, day, "Refund "+number)
	if err != nil {
		return nil, err
	}
	if fx.Foreign {
		if _, err := s.postingAccount(ctx, in.tenantID, in.companyID, "exchange_gain_loss"); err != nil {
			return nil, err
		}
	}
	chain, err := approvalchain.Match(ctx, s.Repo(), approvalchain.RecordCustomerRefund, fx.toBase(refund.amount))
	if err != nil {
		return nil, err
	}
	if chain != nil {
		return nil, apperr.Validation(`A refund of this amount needs approval, so it cannot go straight to the card. ` +
			`Issue a credit note, then use "Refund credit" on the customer's page to send it for approval.`)
	}

	all, err := s.refundSources(ctx, in.tenantID, in.companyID, customerRefundSide, in.customerID, in.base, true)
	if err != nil {
		return nil, err
	}
	sources, err := pickRefundSources(all, refund, customerRefundSide, day)
	if err != nil {
		return nil, err
	}
	if available := availableIn(sources, currency); exceedsAmount(refund.amount, available, currency) {
		return nil, apperr.Validation(fmt.Sprintf("The customer has %s %.*f of open credit, less than this refund. Issue a credit note first, then refund the card.",
			currency, decimals, available))
	}
	invoiceID, invoiceNumber := in.req.InvoiceID, strings.TrimSpace(crud.Stringify(in.invoice["invoice_number"]))
	slices.SortStableFunc(sources, func(a, b refundSource) int {
		return creditRank(a, invoiceID, invoiceNumber, receipts) - creditRank(b, invoiceID, invoiceNumber, receipts)
	})

	caller := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	now := time.Now()
	raw := map[string]any{
		"source": cardRefundSource, "invoice_id": invoiceID, "reason": in.req.Reason, "idempotency_key": in.req.IdempotencyKey,
		"refund_date": day.Format(time.DateOnly), "sending_since": now.Format(time.RFC3339Nano),
	}
	row := map[string]any{
		"id": in.paymentID, "tenant_id": in.tenantID, "company_id": in.companyID,
		"payment_type": types.PaymentTypeCustomerRefund, "payment_number": number, "direction": customerRefundSide.direction, "status": "pending",
		"customer_id": in.customerID, "amount": refund.amount, "currency": currency, "exchange_rate": fx.Rate, "paid_at": day,
		"payment_method": "card", "bank_account": account, "payment_account_id": account,
		"reference_type": "invoice", "reference_id": invoiceID, "void_reason": in.req.Reason, "raw_payload": raw, "created_at": now, "updated_at": now,
	}
	if in.customerName != "" {
		row["customer_name"] = in.customerName
	}
	if caller != "" {
		row["created_by"], row["created_by_id"] = caller, caller
	}
	// The payment repository, as in recordRefund: checkGenericPayment refuses
	// module-owned customer_refund rows.
	if _, err := s.payments.Repo().Create(ctx, "Payment", row); err != nil {
		return nil, fmt.Errorf("record refund: %w", err)
	}
	_, relief, err := s.consumeRefundSources(ctx, in.tenantID, in.companyID, in.base, in.paymentID, refund, day, sources, caller)
	if err != nil {
		return nil, err
	}
	raw["credit_base_amount"] = relief
	if err := s.patchCardRefund(ctx, in.paymentID, map[string]any{"raw_payload": raw}); err != nil {
		return nil, err
	}
	if err := s.refreshPartyBalances(ctx, in.tenantID, in.companyID, in.customerID, "", false); err != nil {
		return nil, err
	}
	// The company's rules may refuse the refund here, before the provider is
	// asked. What the provider then did is a fact.
	if err := s.announce(ctx, "Payment", in.paymentID, "", nil, nil); err != nil {
		return nil, err
	}
	return &cardRefund{paymentID: in.paymentID, number: number, currency: currency, amount: want}, nil
}

// cardRefundable is what is left to give back of an invoice's online payments,
// the currency they were taken in, and their receipts.
func cardRefundable(attempts []onlinepay.Attempt, currency string) (string, decimal.Decimal, []string) {
	var left decimal.Decimal
	var receipts []string
	for _, a := range attempts {
		if a.Status != onlinepay.StatusPaid && a.Status != onlinepay.StatusNeedsReview && a.Status != onlinepay.StatusRefunded {
			continue
		}
		if !strings.EqualFold(a.Currency, currency) {
			continue
		}
		if a.PaymentID != "" {
			receipts = append(receipts, a.PaymentID)
		}
		if rem := a.Amount.Sub(a.Refunded); rem.IsPositive() {
			left = left.Add(rem)
		}
	}
	return currency, left, receipts
}

// creditRank puts the credit that belongs to the refunded invoice before the
// customer's other credit: its credit notes, then what its online payments
// left over.
func creditRank(src refundSource, invoiceID, invoiceNumber string, receipts []string) int {
	switch {
	case src.kind == types.AllocationCreditNote && (crud.Stringify(src.row["credited_invoice_id"]) == invoiceID ||
		(invoiceNumber != "" && crud.Stringify(src.row["reference_number"]) == invoiceNumber)):
		return 0
	case src.kind == types.AllocationPayment && slices.Contains(receipts, src.id):
		return 1
	}
	return 2
}
