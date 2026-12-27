package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"maps"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/pkg/paymentflow"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Chart symbols finance resolves (and provisions from its template).
const (
	acctGiftCardLiability = "gift_card_liability"
	acctGoodwillExpense   = "customer_goodwill_expense"
	acctCash              = "cash"
	acctCardClearing      = "card_clearing"
	acctBank              = "bank"
)

const fundingRequiredMessage = "choose how this gift card value is funded: a payment (cash, card or bank) or a manager goodwill reason"

// fundingPlan is a validated Funding: where the debit side of the journal goes.
type fundingPlan struct {
	mode         string
	method       string
	reference    string
	reason       string
	sessionID    string
	debitAccount string
}

func (p fundingPlan) ledgerNote(action string) string {
	if p.mode == types.FundingGoodwill {
		return action + " (goodwill): " + p.reason
	}
	return action + " (paid " + p.method + ")"
}

func (p fundingPlan) requestHash(customerID string) string {
	fields := []string{p.mode, p.method, p.reference, p.reason, p.sessionID, customerID}
	sum := sha256.Sum256([]byte(strings.Join(fields, "\x00")))
	return hex.EncodeToString(sum[:])
}

func (p fundingPlan) matchesLedger(entry types.GiftCardLedger, action, customerID string) bool {
	if entry.FundingRequestHash != "" {
		return entry.FundingRequestHash == p.requestHash(customerID)
	}
	// Older entries recorded the funding source only in the ledger note.
	return entry.Notes == p.ledgerNote(action)
}

// resolveFunding validates how value added outside a sale is funded. A paid
// top-up needs a cash, card or bank method, and cash needs the open POS
// session whose drawer takes it; a goodwill one needs a reason and a caller
// who is a manager (CanApproveOrders on giftcard edit).
func (s *DefaultService) resolveFunding(ctx context.Context, f types.Funding) (fundingPlan, error) {
	mode := strings.ToLower(strings.TrimSpace(f.Mode))
	method := tender.Normalize(f.PaymentMethod)
	reason := strings.TrimSpace(f.Reason)
	sessionID := strings.TrimSpace(f.SessionID)
	if mode == "" {
		switch {
		case method != "":
			mode = types.FundingPayment
		case reason != "":
			mode = types.FundingGoodwill
		}
	}
	switch mode {
	case types.FundingPayment:
		plan := fundingPlan{mode: mode, method: method, reference: strings.TrimSpace(f.PaymentReference)}
		switch tender.Classify(method) {
		case tender.Cash:
			plan.debitAccount = acctCash
		case tender.Card:
			plan.debitAccount = acctCardClearing
		case tender.Bank:
			plan.debitAccount = acctBank
		default:
			return fundingPlan{}, apperr.Validation("a paid gift card top-up needs payment_method cash, card or bank")
		}
		switch {
		case plan.debitAccount == acctCash && sessionID == "":
			return fundingPlan{}, apperr.Validation("cash for a gift card must go into an open POS drawer: choose the session (session_id) that takes it")
		case plan.debitAccount != acctCash && sessionID != "":
			return fundingPlan{}, apperr.Validation("session_id is only for cash taken into a POS drawer")
		}
		plan.sessionID = sessionID
		return plan, nil
	case types.FundingGoodwill:
		if reason == "" {
			return fundingPlan{}, apperr.Validation("a goodwill gift card top-up needs a reason")
		}
		if sessionID != "" {
			return fundingPlan{}, apperr.Validation("session_id is only for cash taken into a POS drawer")
		}
		if err := s.requireManager(ctx, "adding gift card value without a payment (goodwill) requires a manager"); err != nil {
			return fundingPlan{}, err
		}
		return fundingPlan{mode: mode, reason: reason, debitAccount: acctGoodwillExpense}, nil
	}
	return fundingPlan{}, apperr.Validation(fundingRequiredMessage).WithDetails(map[string]any{
		"reason": "gift_card_funding_required",
	})
}

// isManager reports whether the caller may approve on gift cards.
func (s *DefaultService) isManager(ctx context.Context) bool {
	limits, err := s.authz.CheckPermissionWithLimits(ctx, "giftcard", plugincaps.ActionEdit)
	return err == nil && limits.CanApproveOrders
}

func (s *DefaultService) requireManager(ctx context.Context, msg string) error {
	if !s.isManager(ctx) {
		return apperr.Forbidden(msg)
	}
	return nil
}

// nextPaymentNumber numbers a top-up from the company's payment series in the
// caller's transaction (a variable so unit tests without a database can stub it).
var nextPaymentNumber = docnumber.NextFormatted

// recordFunding books value added to a card, inside the caller's transaction:
// a Payment row for a paid top-up (plus a drawer pay-in when cash went into a
// POS session's drawer), then the journal Dr cash/card/bank (or goodwill
// expense) / Cr gift card liability. Any refusal fails the whole operation.
func (s *DefaultService) recordFunding(
	ctx context.Context,
	tenantID, companyID string,
	card *types.GiftCard,
	amount float64,
	plan fundingPlan,
	kind, dedupeKey string,
) (paymentID, journalID string, err error) {
	now := s.now().UTC()
	userID := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	description := "Gift card " + kind + " " + maskCode(card.Code)
	if plan.mode == types.FundingPayment {
		paymentID = uuid.New().String()
		number, numErr := nextPaymentNumber(ctx, nil, tenantID, companyID, docnumber.PaymentSeries, docnumber.PaymentPrefix)
		if numErr != nil {
			return "", "", numErr
		}
		row := map[string]any{
			"id":             paymentID,
			"tenant_id":      tenantID,
			"company_id":     companyID,
			"payment_type":   "gift_card_load",
			"payment_number": number,
			"reference_type": "gift_card",
			"reference_id":   card.ID,
			"payment_method": plan.method,
			"currency":       card.Currency,
			"direction":      paymentflow.In,
			"status":         "completed",
			"amount":         amount,
			"paid_at":        now,
		}
		if plan.reference != "" {
			row["reference_number"] = plan.reference
		}
		if card.CustomerID != "" {
			row["customer_id"] = card.CustomerID
		}
		if userID != "" {
			row["created_by_id"] = userID
		}
		stored, err := s.Repo().Create(ctx, "Payment", row)
		if err != nil {
			return "", "", err
		}
		payload := maps.Clone(row)
		maps.Copy(payload, stored)
		if err := events.PublishDomainEvent(ctx, nil, s.outbox, events.PaymentReceived, tenantID, companyID, paymentID, "Payment",
			events.MarkRecordChange(payload, events.RecordCreated, "", "completed")); err != nil {
			return "", "", err
		}
		if plan.sessionID != "" {
			if err := s.recordDrawerPayIn(ctx, tenantID, companyID, card, amount, plan.sessionID, paymentID); err != nil {
				return "", "", err
			}
		}
		description += " paid by " + plan.method
	} else {
		description += " goodwill: " + plan.reason
	}
	res, err := s.finance.PostJournalEntry(ctx, plugincaps.JournalEntryRequest{
		CompanyID:   companyID,
		Date:        now,
		Description: description,
		Lines: []plugincaps.JournalLine{
			{AccountID: plan.debitAccount, Debit: amount, Description: description},
			{AccountID: acctGiftCardLiability, Credit: amount, Description: "Gift card value owed to the holder"},
		},
		ReferenceType:   "gift_card",
		ReferenceID:     card.ID,
		ReferenceNumber: maskCode(card.Code),
		JournalType:     "gift_card_" + kind,
		DedupeKey:       dedupeKey,
	})
	if err != nil {
		return "", "", err
	}
	if !res.Posted {
		msg := "gift card value cannot be added: the journal entry was refused"
		if len(res.ValidationErrors) > 0 {
			msg += " (" + strings.Join(res.ValidationErrors, "; ") + ")"
		}
		return "", "", apperr.Validation(msg)
	}
	return paymentID, res.EntryID, nil
}

// recordDrawerPayIn records cash taken for a card as a pay-in on the open POS
// session's register, like a store credit deposit taken at the till, so the
// session's expected cash includes it. POS checks the session is open, bound to
// the register and (for a non-manager) the caller's own.
func (s *DefaultService) recordDrawerPayIn(
	ctx context.Context,
	tenantID, companyID string,
	card *types.GiftCard,
	amount float64,
	sessionID, paymentID string,
) error {
	sess, err := s.Repo().Get(ctx, "CashierSession", sessionID)
	if err != nil && !apperr.IsNotFound(err) {
		return err
	}
	if sess == nil || crud.Stringify(sess["company_id"]) != companyID {
		return apperr.NotFound("CashierSession", sessionID)
	}
	registerID := strings.TrimSpace(crud.Stringify(sess["register_id"]))
	if registerID == "" {
		return apperr.Validation("the POS session has no register to take the cash")
	}
	_, err = s.posOps.AdjustRegisterCash(ctx, plugincaps.AdjustRegisterCashOpsRequest{
		RegisterID:     registerID,
		SessionID:      sessionID,
		Type:           "pay_in",
		Amount:         amount,
		Reason:         "gift_card_sale",
		TenantID:       tenantID,
		CompanyID:      companyID,
		ReferenceType:  "gift_card",
		ReferenceID:    card.ID,
		Notes:          "Gift card top-up " + maskCode(card.Code),
		IdempotencyKey: "giftcard-cash:" + paymentID,
	})
	return err
}

// auditFunding logs who added value to a card and how it was funded.
func (s *DefaultService) auditFunding(ctx context.Context, kind string, card *types.GiftCard, amount float64, plan fundingPlan, paymentID string) {
	userID := tenant.FromContext(ctx).UserID
	logging.DomainEvent(ctx, "giftcards.value_added",
		slog.String("kind", kind),
		slog.String("gift_card_id", card.ID),
		slog.Float64("amount", amount),
		slog.String("funding", plan.mode),
		slog.String("payment_method", plan.method),
		slog.String("payment_id", paymentID),
		slog.String("reason", plan.reason),
		slog.String("session_id", plan.sessionID),
		slog.String("user_id", userID),
	)
	s.WriteAudit(ctx, "gift_card_"+kind, card.ID, map[string]any{
		"amount":         amount,
		"funding":        plan.mode,
		"payment_method": plan.method,
		"payment_id":     paymentID,
		"reason":         plan.reason,
		"session_id":     plan.sessionID,
		"user_id":        userID,
	})
}
