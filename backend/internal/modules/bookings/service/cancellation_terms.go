package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// What the company's cancellation rule asks of a cancelled booking. Empty: it
// asks nothing, or the company has no rule of its own.
const (
	cancellationOpen    = "open"    // staff still decide
	cancellationSettled = "settled" // charged or given back, or nothing was left to do
	cancellationWaived  = "waived"  // let go of
)

// The document that settled it.
const (
	settledByFeeInvoice = "fee_invoice"
	settledByCreditNote = "credit_note"
	settledBySaleReturn = "sale_return"
)

type byStaffKey struct{}

// byStaff marks a cancellation the company makes, not the customer.
func byStaff(ctx context.Context) context.Context { return context.WithValue(ctx, byStaffKey{}, true) }

func cancelledByStaff(ctx context.Context) bool {
	set, _ := ctx.Value(byStaffKey{}).(bool)
	return set
}

func cancellationStatus(row map[string]any) string {
	return strings.ToLower(strings.TrimSpace(conv.AsString(row["cancellation_status"])))
}

// Where a booking's raw_payload keeps what the rule said when it was called
// off, and what it said about a customer's late move before that.
const (
	saidField     = "cancellation_policy"
	lateMoveField = "late_move"
)

// cancellationTerms is what giving up a booking's time costs the customer.
type cancellationTerms struct {
	// refund is the percent that goes back of what was billed.
	refund float64
	// fee is the fee the rule names.
	fee float64
	// owed is what a booking nobody billed owes: the fee, or without one the
	// part of the price that would not go back.
	owed   float64
	reason string
	// lateMove: an earlier move of the customer's asks this.
	lateMove bool
}

// termsOf reads what the rule asks of a booking, nil when it asks nothing.
func (s *Service) termsOf(ctx context.Context, data map[string]any, answer *cancellationAnswer) (*cancellationTerms, error) {
	fee, hasFee := logicinvoke.FloatOutput(answer.out, "cancellation_fee")
	refund, hasRefund := logicinvoke.FloatOutput(answer.out, "refund_percent")
	if !hasFee && !hasRefund {
		return nil, nil
	}
	if !hasRefund {
		refund = 100
	}
	currency, err := s.bookingCurrency(ctx, data)
	if err != nil {
		return nil, err
	}
	d := money.Decimals(currency)
	terms := &cancellationTerms{refund: math.Min(math.Max(refund, 0), 100), fee: money.Round(math.Max(fee, 0), d)}
	terms.owed = terms.fee
	if !hasFee {
		terms.owed = money.Round(answer.amount*(100-terms.refund)/100, d)
	}
	terms.reason, _ = logicinvoke.StringOutput(answer.out, "reason")
	return terms, nil
}

// lateMoveOf is what the customer's late move of the booking costs once it is
// called off, nil when there was none.
func lateMoveOf(appt map[string]any) *cancellationTerms {
	payload, _ := conv.JSONObject(appt["raw_payload"])
	kept, _ := payload[lateMoveField].(map[string]any)
	if kept == nil {
		return nil
	}
	return &cancellationTerms{
		refund: conv.ToFloat64(kept["refund_percent"]), fee: conv.ToFloat64(kept["cancellation_fee"]), owed: conv.ToFloat64(kept["owed"]),
		reason: conv.AsString(kept["reason"]), lateMove: true,
	}
}

func (t *cancellationTerms) costs() bool { return t != nil && (t.owed > 0 || t.refund < 100) }

// open reports whether staff would have a fee or a refund to decide.
func (t *cancellationTerms) open(appt map[string]any) bool {
	if t == nil {
		return false
	}
	if alreadyBilled(appt) != nil {
		return t.refund > 0
	}
	return t.owed > 0
}

// orStricter is t, with whatever other asks beyond it.
func (t *cancellationTerms) orStricter(other *cancellationTerms) *cancellationTerms {
	switch {
	case other == nil:
		return t
	case t == nil:
		return other
	}
	out := *t
	if other.refund < t.refund || other.owed > t.owed || other.fee > t.fee {
		out.reason, out.lateMove = other.reason, other.lateMove
	}
	out.refund, out.fee, out.owed = math.Min(t.refund, other.refund), math.Max(t.fee, other.fee), math.Max(t.owed, other.owed)
	return &out
}

func (t *cancellationTerms) said() map[string]any {
	out := map[string]any{"refund_percent": t.refund, "cancellation_fee": t.fee, "owed": t.owed}
	if t.reason != "" {
		out["reason"] = t.reason
	}
	if t.lateMove {
		out["moved_late"] = true
	}
	return out
}

// record puts on the booking what is asked of it: the fee, for one nobody
// billed yet, and the part that goes back of one that was. Both stay on it, as
// an invoice can still be voided before staff settle it.
func (t *cancellationTerms) record(data map[string]any) {
	billed, fee := alreadyBilled(data) != nil, t.owed
	if billed {
		fee = t.fee
	}
	if !billed && fee <= 0 {
		return
	}
	data["cancellation_fee"], data["cancellation_refund_percent"] = fee, t.refund
	data["cancellation_status"] = cancellationOpen
	if billed && t.refund <= 0 {
		data["cancellation_status"] = cancellationSettled
	}
}

// saidOf is what the rule said when the booking was called off.
func saidOf(appt map[string]any) map[string]any {
	payload, _ := conv.JSONObject(appt["raw_payload"])
	said, _ := payload[saidField].(map[string]any)
	return said
}

// bookingCurrency is the currency the booking's invoice is raised in.
func (s *Service) bookingCurrency(ctx context.Context, appt map[string]any) (string, error) {
	if s.deps.CRUD == nil {
		return "", nil
	}
	_, currency, _, _, err := s.bookingPrice(ctx, appt)
	if err != nil || currency != "" {
		return currency, err
	}
	return plugincaps.CompanyCurrency(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
}

// feeIsOpen reports whether an invoice may bill the booking's cancellation fee.
func feeIsOpen(appt map[string]any) bool {
	return cancellationStatus(appt) == cancellationOpen && conv.ToFloat64(appt["cancellation_fee"]) > 0
}

func settledBy(kind, documentID string) map[string]any {
	return map[string]any{
		"cancellation_status": cancellationSettled, "cancellation_settled_by": kind, "cancellation_document_id": documentID,
	}
}

// afterCancellation is what becomes of a cancelled booking when the document
// that billed it (src) is credited, returned or voided, or a credit note on it
// is voided (claim). Whoever does it, the booking knows it was settled. nil:
// nothing changes.
func afterCancellation(appt map[string]any, field string, src plugincaps.BillingSource, rev plugincaps.BillingReversal, claim bool) map[string]any {
	kind := conv.AsString(appt["cancellation_settled_by"])
	fee := conv.ToFloat64(appt["cancellation_fee"])
	switch {
	case claim && kind == settledByFeeInvoice && cancellationStatus(appt) == cancellationWaived:
		return map[string]any{"cancellation_status": cancellationSettled}
	case claim && kind != settledByFeeInvoice && cancellationStatus(appt) == cancellationSettled:
		// More of the document stands again than was decided, whichever of its
		// credit notes went.
		return map[string]any{"cancellation_status": cancellationOpen, "cancellation_settled_by": nil, "cancellation_document_id": nil, "cancellation_note": nil}
	case claim:
		return nil
	case rev.AppointmentID == "":
		// The whole document is gone: the booking is not billed any more, and
		// the fee can be charged on an invoice.
		patch := map[string]any{
			field: nil, "billed_at": nil, "cancellation_settled_by": nil, "cancellation_document_id": nil,
			"cancellation_status": cancellationOpen,
		}
		switch {
		case kind == "" && cancellationStatus(appt) == cancellationWaived:
			delete(patch, "cancellation_status")
		case fee > 0:
		case conv.ToFloat64(saidOf(appt)["owed"]) > 0:
			// The rule names no fee: what it would not have given back is owed.
			patch["cancellation_fee"] = conv.ToFloat64(saidOf(appt)["owed"])
		default:
			patch["cancellation_status"] = nil
		}
		return patch
	case kind == settledByFeeInvoice:
		if rev.Net+0.00005 < fee {
			return nil
		}
		return map[string]any{"cancellation_status": cancellationWaived}
	case src.Type == plugincaps.BillingSourceSale:
		return settledBy(settledBySaleReturn, rev.Ref)
	default:
		return settledBy(settledByCreditNote, rev.Ref)
	}
}

// CancellationRequest names a booking.
type CancellationRequest struct {
	ID string `json:"id"`
}

// SettleCancellationRequest is what staff decide about a cancelled booking.
type SettleCancellationRequest struct {
	ID string `json:"id"`
	// Outcome is "apply" (what the rule says), "forgive" (the customer pays
	// nothing), "close" (nothing more is booked) or "reopen" (a closed one is
	// decided again), each also written as in settleOutcomes.
	Outcome string `json:"outcome"`
	Reason  string `json:"reason"`
	// RegisterID and SessionID are the open till a cash refund comes out of.
	RegisterID string `json:"register_id"`
	SessionID  string `json:"session_id"`
}

// Cancellation is what a cancelled or missed booking still owes or gets back.
type Cancellation struct {
	Status string `json:"status,omitempty"`
	// NoShow tells a missed booking's fee from a cancelled one's.
	NoShow bool `json:"no_show,omitempty"`
	// Way is how it is settled: "fee_invoice" for a booking nobody billed,
	// "credit_note" for one on an invoice, "sale_return" for one paid at the
	// till, or empty when nothing is left to do.
	Way string `json:"way,omitempty"`
	// Billed is what the booking was billed; Keep and GiveBack divide what is
	// left of it. For a booking nobody billed, Keep is the fee. The amounts are
	// written as the document's prices are, before any tax added on top.
	Billed   float64 `json:"billed"`
	Keep     float64 `json:"keep"`
	GiveBack float64 `json:"give_back"`
	Currency string  `json:"currency"`
	// Document is what billed the booking.
	DocumentNumber string `json:"document_number,omitempty"`
	InvoiceID      string `json:"invoice_id,omitempty"`
	SaleID         string `json:"sale_id,omitempty"`
	// SettledBy and SettledNumber name what settled it.
	SettledBy     string `json:"settled_by,omitempty"`
	SettledID     string `json:"settled_id,omitempty"`
	SettledNumber string `json:"settled_number,omitempty"`
	CustomerID    string `json:"customer_id,omitempty"`
	Note          string `json:"note,omitempty"`
	// ByRule: the company's cancellation rule asks it, not its no-show fee.
	// Reason is the reason that rule gives, and LateMove says that the customer
	// moved the booking late before they called it off, so the terms of that
	// move count.
	ByRule   bool   `json:"by_rule,omitempty"`
	Reason   string `json:"reason,omitempty"`
	LateMove bool   `json:"late_move,omitempty"`
}

// GetCancellation reports what a cancelled booking owes without changing it.
func (s *Service) GetCancellation(ctx context.Context, req CancellationRequest) (*Cancellation, error) {
	id := strings.TrimSpace(req.ID)
	appt, err := s.deps.CRUD.Get(ctx, entityAppointment, id)
	if err != nil {
		return nil, err
	}
	if appt == nil {
		return nil, apperr.NotFound(entityAppointment, id)
	}
	return s.cancellation(ctx, appt, false)
}

func (s *Service) cancellation(ctx context.Context, appt map[string]any, lock bool) (*Cancellation, error) {
	out := &Cancellation{
		Status: cancellationStatus(appt), NoShow: missed(appt), CustomerID: conv.AsString(appt["customer_id"]), Note: conv.AsString(appt["cancellation_note"]),
		InvoiceID: conv.AsString(appt["invoice_id"]), SaleID: conv.AsString(appt["sale_id"]),
		SettledBy: conv.AsString(appt["cancellation_settled_by"]), SettledID: conv.AsString(appt["cancellation_document_id"]),
	}
	if out.Status == "" {
		return out, nil
	}
	if said := saidOf(appt); said != nil {
		out.ByRule, out.LateMove = true, conv.ToBool(said["moved_late"])
		out.Reason = strings.ReplaceAll(conv.AsString(said["reason"]), "_", " ")
	}
	var err error
	if out.Currency, err = s.bookingCurrency(ctx, appt); err != nil {
		return nil, err
	}
	if out.SettledNumber, err = s.documentNumber(ctx, out.SettledBy, out.SettledID); err != nil {
		return nil, err
	}
	fee := conv.ToFloat64(appt["cancellation_fee"])
	src, billed := billingSourceOf(appt)
	if !billed || out.SettledBy == settledByFeeInvoice {
		out.Keep, out.DocumentNumber = fee, out.SettledNumber
		if out.Status == cancellationOpen {
			out.Way = settledByFeeInvoice
		}
		return out, nil
	}
	port, err := s.refunds(ctx)
	if err != nil {
		if out.Status != cancellationOpen {
			return out, nil
		}
		return nil, err
	}
	doc, err := port.BilledBooking(ctx, src, conv.AsString(appt["id"]), lock)
	if err != nil || doc == nil {
		return out, err
	}
	d := money.Decimals(doc.Currency)
	keep := math.Min(doc.Net, math.Max(fee, doc.Net*(100-conv.ToFloat64(appt["cancellation_refund_percent"]))/100))
	out.Currency, out.DocumentNumber, out.Billed = doc.Currency, doc.Number, doc.Net
	out.GiveBack = money.Round(math.Max(0, doc.Left-keep), d)
	out.Keep = money.Round(doc.Left-out.GiveBack, d)
	if out.Status != cancellationOpen {
		out.GiveBack, out.Keep = doc.Given, money.Round(doc.Net-doc.Given, d)
		return out, nil
	}
	out.Way = settledByCreditNote
	if src.Type == plugincaps.BillingSourceSale {
		out.Way = settledBySaleReturn
	}
	return out, nil
}

func billingSourceOf(appt map[string]any) (plugincaps.BillingSource, bool) {
	if id := strings.TrimSpace(conv.AsString(appt["sale_id"])); id != "" {
		return plugincaps.BillingSource{Type: plugincaps.BillingSourceSale, ID: id}, true
	}
	id := strings.TrimSpace(conv.AsString(appt["invoice_id"]))
	return plugincaps.BillingSource{Type: plugincaps.BillingSourceInvoice, ID: id}, id != ""
}

func (s *Service) documentNumber(ctx context.Context, kind, id string) (string, error) {
	if id == "" {
		return "", nil
	}
	entity, field := "Invoice", "invoice_number"
	if kind == settledBySaleReturn {
		entity, field = "Return", "return_number"
	}
	row, err := s.deps.CRUD.Get(ctx, entity, id)
	if apperr.IsNotFound(err) {
		return "", nil
	}
	return conv.AsString(row[field]), err
}

func (s *Service) refunds(ctx context.Context) (plugincaps.BookingRefundsPort, error) {
	port, err := pluginkit.ResolveCapability(ctx, s.deps.Registry, pluginkit.BookingRefundsCapability)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil, apperr.ServiceUnavailable("Turn the Sales app on to give back what a booking was billed.")
	}
	return port, err
}

// SettleCancellation charges a cancelled or missed booking's fee or gives back
// what it was billed beyond it, once. Doing it again after it was settled changes
// nothing.
func (s *Service) SettleCancellation(ctx context.Context, req SettleCancellationRequest) (*Cancellation, error) {
	id, reason := strings.TrimSpace(req.ID), strings.TrimSpace(req.Reason)
	outcome := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(req.Outcome)), settleSuffix)
	switch outcome {
	case "apply":
	case "forgive", "close", "reopen":
		if reason == "" {
			return nil, apperr.Validation("say why").WithDetails(map[string]any{"field": "reason", "reason": "required"})
		}
	default:
		return nil, apperr.Validation("choose what happens to this booking's fee")
	}
	var out *Cancellation
	err := s.deps.TxMgr.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		// The document first, then the booking: voiding it takes them in that
		// order.
		before, err := s.deps.CRUD.Get(ctx, entityAppointment, id)
		if err != nil {
			return err
		}
		if src, billed := billingSourceOf(before); billed {
			port, ok, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.BookingRefundsCapability)
			if err != nil {
				return err
			}
			if ok {
				if _, err := port.BilledBooking(ctx, src, id, true); err != nil {
					return err
				}
			}
		}
		row, err := persistAppointmentAction(ctx, s.deps, settleAction, id, func(ctx context.Context, data map[string]any) error {
			return s.settle(ctx, data, outcome, reason, req)
		})
		if err != nil {
			return err
		}
		out, err = s.cancellation(ctx, row, false)
		return err
	})
	return out, err
}

func (s *Service) settle(ctx context.Context, data map[string]any, outcome, reason string, req SettleCancellationRequest) error {
	status := cancellationStatus(data)
	st := entityplugin.StatusOf(data)
	cancelled := st == "cancelled" || st == "canceled"
	switch {
	case missed(data) && status == "":
		return apperr.Validation("Nothing is charged for this missed booking.")
	case (!cancelled && !missed(data)) || status == "":
		return apperr.Validation("Your cancellation rule asks nothing for this booking.")
	}
	note := reason
	if note == "" {
		note = strings.TrimSpace(conv.AsString(data["cancellation_note"]))
	}
	switch outcome {
	case "reopen":
		if status != cancellationWaived || conv.AsString(data["cancellation_settled_by"]) != "" {
			return apperr.Conflict("Only a cancellation somebody closed by hand can be opened again. Void its document instead.")
		}
		data["cancellation_status"], data["cancellation_note"] = cancellationOpen, note
		return nil
	case "apply":
		if status == cancellationSettled {
			return nil
		}
	}
	if status != cancellationOpen {
		what := "This cancellation"
		if missed(data) {
			what = "This no-show"
		}
		return apperr.Conflict(what + " was already settled.").WithDetails(map[string]any{"reason": "already_settled"})
	}
	if note != "" {
		data["cancellation_note"] = note
	}
	if outcome == "close" {
		data["cancellation_status"] = cancellationWaived
		return nil
	}
	terms, err := s.cancellation(ctx, data, true)
	if err != nil {
		return err
	}
	if terms.Way == settledByFeeInvoice && outcome == "forgive" {
		data["cancellation_status"] = cancellationWaived
		return nil
	}
	// A return at the till checks who may refund itself.
	if terms.Way != settledBySaleReturn {
		if err := pluginkit.AuthorizationFromRegistry(s.deps.Registry).CheckPermission(ctx, "invoice", plugincaps.ActionCreate); err != nil {
			return err
		}
	}
	if terms.Way == settledByFeeInvoice {
		return s.chargeFee(ctx, data, terms)
	}
	give := terms.GiveBack
	if outcome == "forgive" {
		give += terms.Keep
	}
	if give <= 0 {
		data["cancellation_status"] = cancellationSettled
		return nil
	}
	return s.giveBack(ctx, data, terms, give, reason, req)
}

func (s *Service) chargeFee(ctx context.Context, data map[string]any, terms *Cancellation) error {
	_, currency, productID, name, err := s.bookingPrice(ctx, data)
	if err != nil {
		return err
	}
	if terms.Keep <= 0 {
		return apperr.Validation("the " + strings.ToLower(feeName(data)) + " is nothing; let it go instead")
	}
	invoice, err := s.raiseInvoice(ctx, data, bookingLine{
		label: feeName(data) + ": " + name, price: terms.Keep, currency: currency, productID: productID, fee: true,
	})
	if err != nil {
		return err
	}
	id := conv.AsString(invoice["id"])
	data["invoice_id"], data["billed_at"] = id, s.deps.Now(ctx).UTC()
	for field, value := range settledBy(settledByFeeInvoice, id) {
		data[field] = value
	}
	return nil
}

func (s *Service) giveBack(ctx context.Context, data map[string]any, terms *Cancellation, give float64, reason string, req SettleCancellationRequest) error {
	port, err := s.refunds(ctx)
	if err != nil {
		return err
	}
	src, _ := billingSourceOf(data)
	if reason == "" {
		reason = fmt.Sprintf("Booking cancelled; %.*f kept under the cancellation terms", money.Decimals(terms.Currency), terms.Keep)
		if missed(data) {
			reason = fmt.Sprintf("The customer did not come; %.*f kept as the no-show fee", money.Decimals(terms.Currency), terms.Keep)
		}
	}
	refunded, err := port.RefundBooking(savedByAction(ctx, data), plugincaps.BookingRefund{
		Source: src, AppointmentID: conv.AsString(data["id"]), GiveBack: give, Reason: reason,
		RegisterID: strings.TrimSpace(req.RegisterID), SessionID: strings.TrimSpace(req.SessionID),
	})
	if err != nil {
		return err
	}
	for field, value := range settledBy(terms.Way, refunded.ID) {
		data[field] = value
	}
	return nil
}
