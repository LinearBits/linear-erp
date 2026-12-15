package service

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/paymentflow"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// returnPayout is the context the refund is paid in.
type returnPayout struct {
	tenantID, companyID    string
	returnID, returnNumber string
	sale                   map[string]any
	registerID, sessionID  string
	now                    time.Time
	// cardRefunded: the cashier already refunded the card/online tenders on
	// the terminal, so they are recorded as refunded (cardRefundRef is the
	// optional terminal receipt or gateway refund id).
	cardRefunded  bool
	cardRefundRef string
	// payoutKey sets apart a payout that is not the return's own refund (its
	// unspent exchange credit refunded later): the drawer movement and the
	// store credit are recorded once per key, and the return's own refund
	// already used the key of the return itself. Empty is the return's own.
	payoutKey string
	// lateQueuedAt is a late return's queued time: its cash refund is taken
	// on the force-closed session it was rung on.
	lateQueuedAt *time.Time
}

// payReturnRefund gives the money back, one refund Payment per tender:
// cash from the paying session's drawer, store credit to the customer, an
// on-account sale back to the receivable, and card/online refunds pending
// until a person refunds them on the terminal or gateway and marks them
// refunded (or recorded refunded at once when the cashier confirms it on the
// return).
func (s *DefaultService) payReturnRefund(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	p returnPayout,
	tenders []returnRefundTender,
) ([]ProcessReturnRefund, error) {
	saleID := crud.Stringify(p.sale["id"])
	customerID := strings.TrimSpace(crud.Stringify(p.sale["customer_id"]))
	currency := saleCurrency(p.sale)
	var refunds []ProcessReturnRefund
	for _, t := range tenders {
		if t.Amount <= 0 {
			continue
		}
		paymentID := uuid.New().String()
		status := "completed"
		refund := ProcessReturnRefund{Method: t.Method, Amount: t.Amount, PaymentID: paymentID}
		note := "Return " + p.returnNumber
		row := map[string]any{
			"id":               paymentID,
			"tenant_id":        p.tenantID,
			"company_id":       p.companyID,
			"payment_type":     paymentTypeReturnRefund,
			"reference_type":   "sale",
			"reference_id":     saleID,
			"reference_number": nilIfEmpty(crud.Stringify(p.sale["invoice_number"])),
			"payment_method":   t.Method,
			"direction":        paymentflow.Out,
			"amount":           t.Amount,
			"raw_payload":      map[string]any{"return_id": p.returnID, "return_number": p.returnNumber},
			"created_at":       p.now,
			"updated_at":       p.now,
		}
		if customerID != "" {
			row["customer_id"] = customerID
		}
		if currency != "" {
			row["currency"] = currency
		}
		raw := row["raw_payload"].(map[string]any)
		switch {
		case t.Method == exchangeCreditTender:
			note += ": credit applied to the exchange sale"
		case tender.Classify(t.Method) == tender.GiftCard:
			cards, err := s.reloadReturnGiftCards(ctx, repo, p, t.Amount)
			if err != nil {
				return nil, err
			}
			raw["gift_cards"] = cards
			note += ": loaded back onto the gift card"
		case tender.Classify(t.Method) == tender.Loyalty:
			points, err := s.restoreReturnLoyaltyPoints(ctx, repo, p, customerID, t.Amount)
			if err != nil {
				return nil, err
			}
			raw["points_restored"] = points
			note += ": " + strconv.FormatFloat(points, 'f', -1, 64) + " loyalty points given back"
		case tender.Classify(t.Method) == tender.Cash:
			if err := s.payReturnCash(ctx, p, t.Amount); err != nil {
				return nil, err
			}
			note += ": cash refunded from the drawer"
		case tender.Classify(t.Method) == tender.StoreCredit:
			if err := s.issueReturnStoreCredit(ctx, p, customerID, t.Amount); err != nil {
				return nil, err
			}
			note += ": issued as store credit"
		case tender.Classify(t.Method) == tender.Account:
			if err := s.creditReturnToAccount(ctx, repo, p, customerID, t.Amount); err != nil {
				return nil, err
			}
			note += ": credited to the customer's account"
		case p.cardRefunded:
			// Card/online/bank refunded on the terminal by the cashier: the
			// same record MarkPendingRefundManual leaves.
			row["refund_status"] = refundStatusManual
			refund.RefundStatus = refundStatusManual
			note += ": refunded on the card terminal, payment gateway or bank"
			if p.cardRefundRef != "" {
				note += " (" + p.cardRefundRef + ")"
			}
			if who := tenant.FromContext(ctx).UserID; who != "" {
				note += " by " + who
			}
		default:
			// Card/online/bank: the money goes back outside this transaction.
			status = "pending"
			row["refund_status"] = refundStatusPending
			refund.RefundStatus = refundStatusPending
			note += ": refund this amount on the card terminal, payment gateway or bank"
		}
		row["status"] = status
		row["void_reason"] = note // payments has no notes column
		if status == "completed" {
			row["paid_at"] = p.now
		}
		if err := s.createPaymentRow(ctx, repo, row); err != nil {
			return nil, logging.LogInfraErrorAndReturn(ctx, "sales.return.refund_payment_failed", "sales.service", "return_refund", err)
		}
		refund.Status = status
		refunds = append(refunds, refund)
	}
	return refunds, nil
}

// payReturnCash takes the cash refund out of the paying register session's
// drawer (a refund cash movement, counted in that session's expected cash).
func (s *DefaultService) payReturnCash(ctx context.Context, p returnPayout, amount float64) error {
	if p.registerID == "" || p.sessionID == "" {
		return apperr.Validation("a cash refund needs the open register session paying it out (register_id and session_id)")
	}
	_, err := s.posOps.AdjustRegisterCash(ctx, plugincaps.AdjustRegisterCashOpsRequest{
		RegisterID:      p.registerID,
		SessionID:       p.sessionID,
		Type:            "refund",
		Amount:          amount,
		Reason:          "refund",
		TenantID:        p.tenantID,
		CompanyID:       p.companyID,
		ReferenceType:   "return",
		ReferenceID:     p.returnID,
		ReferenceNumber: p.returnNumber,
		Notes:           fmt.Sprintf("Cash refund for return %s (sale %s)", p.returnNumber, crud.Stringify(p.sale["invoice_number"])),
		IdempotencyKey:  "return-cash:" + cmp.Or(p.payoutKey, p.returnID),
		QueuedAt:        p.lateQueuedAt,
	})
	return err
}

// issueReturnStoreCredit is the return's store credit, through the customers
// module's single store-credit entry point.
func (s *DefaultService) issueReturnStoreCredit(ctx context.Context, p returnPayout, customerID string, amount float64) error {
	if customerID == "" {
		return apperr.Validation("store credit needs a customer on the sale")
	}
	_, err := s.customerCredit.IssueStoreCredit(ctx, plugincaps.StoreCreditRequest{
		TenantID:        p.tenantID,
		CompanyID:       p.companyID,
		CustomerID:      customerID,
		Amount:          amount,
		ReferenceType:   "return",
		ReferenceID:     cmp.Or(p.payoutKey, p.returnID),
		ReferenceNumber: p.returnNumber,
		TransactionType: "return",
		PaymentMethod:   tender.KeyStoreCredit,
		Notes:           "Store credit from return " + p.returnNumber,
	})
	if err != nil {
		return apperr.Wrap("issue store credit", err)
	}
	return nil
}

// creditReturnToAccount takes a return of an on-account sale off the
// customer's receivable: finance settles the sale's invoice with the return
// (then the customer's other open invoices), never more than is owed.
func (s *DefaultService) creditReturnToAccount(ctx context.Context, repo plugincaps.CRUDPort, p returnPayout, customerID string, amount float64) error {
	if customerID == "" {
		return apperr.Validation("the sale has no customer account to credit; choose another refund method")
	}
	invoices, _, err := repo.List(ctx, "Invoice", map[string]any{
		"tenant_id": p.tenantID, "company_id": p.companyID, "sale_id": crud.Stringify(p.sale["id"]),
		"invoice_type": "sales", "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.return.invoice_lookup_failed", "sales.service", "return_refund", err)
	}
	saleInvoiceID := ""
	if len(invoices) > 0 {
		saleInvoiceID = crud.Stringify(invoices[0]["id"])
	}
	balance, err := s.receivables.CreditReturnToAccount(ctx, customerID, saleInvoiceID, p.returnID, saleCurrency(p.sale), amount)
	if err != nil {
		return apperr.Wrap("credit customer account", err)
	}
	if _, err := repo.Create(ctx, "CustomerTransaction", map[string]any{
		"id":               uuid.New().String(),
		"tenant_id":        p.tenantID,
		"company_id":       p.companyID,
		"customer_id":      customerID,
		"transaction_type": "return_credit",
		"reference_type":   "account_return",
		"reference_id":     p.returnID,
		"payment_method":   tender.KeyAccountCredit,
		"amount":           -amount,
		"balance_after":    balance,
		"notes":            "Return " + p.returnNumber + " credited to account",
		"created_at":       p.now,
		"updated_at":       p.now,
	}); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.return.account_credit_failed", "sales.service", "return_refund", err)
	}
	return nil
}

// saleGiftCardRedemption is one gift card the sale charged.
type saleGiftCardRedemption struct {
	CardID string
	Amount float64
}

func (r saleGiftCardRedemption) key() string {
	return r.CardID
}

// saleGiftCardRedemptions groups the sale's charges by card for return reloads.
func saleGiftCardRedemptions(saleRow map[string]any) []saleGiftCardRedemption {
	details := extractPaymentDetails(saleRow)
	if details == nil {
		return nil
	}
	d := saleRowDecimals(saleRow)
	var out []saleGiftCardRedemption
	index := map[string]int{}
	for _, raw := range conv.ExtractItems(details["gift_card_redemptions"]) {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		r := saleGiftCardRedemption{
			CardID: strings.TrimSpace(crud.Stringify(m["card_id"])),
			Amount: money.Round(conv.ToFloat64(m["amount"]), d),
		}
		if r.Amount > 0 && r.key() != "" {
			if i, found := index[r.key()]; found {
				out[i].Amount = money.Round(out[i].Amount+r.Amount, d)
				continue
			}
			index[r.key()] = len(out)
			out = append(out, r)
		}
	}
	return out
}

// saleLoyaltyPointsRedeemed is how many points the sale's payment redeemed.
func saleLoyaltyPointsRedeemed(saleRow map[string]any) float64 {
	details := extractPaymentDetails(saleRow)
	if details == nil {
		return 0
	}
	return conv.ToFloat64(asObject(details["loyalty"])["points_redeemed"])
}

// priorReturnRefundPayloads is the raw_payload of every earlier live return
// refund of the sale.
func priorReturnRefundPayloads(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID, saleID string) ([]map[string]any, error) {
	filters := map[string]any{
		"tenant_id": tenantID, "company_id": companyID, "reference_type": "sale", "reference_id": saleID,
		"payment_type": paymentTypeReturnRefund, "__skip_total": true,
		"__fields": []string{"status", "raw_payload"},
	}
	var out []map[string]any
	for offset := int32(0); ; offset += refundPage {
		rows, _, err := repo.List(ctx, "Payment", filters, refundPage, offset)
		if err != nil {
			return nil, logging.LogInfraErrorAndReturn(ctx, "sales.return.refunds_list_failed", "sales.service", "return_refunds", err)
		}
		for _, row := range rows {
			switch strings.ToLower(strings.TrimSpace(crud.Stringify(row["status"]))) {
			case "cancelled", "failed":
				continue
			}
			out = append(out, asObject(row["raw_payload"]))
		}
		if int32(len(rows)) < refundPage {
			return out, nil
		}
	}
}

// reloadReturnGiftCards loads a gift-card refund back onto the cards the sale
// charged, each at most what it paid less what earlier returns loaded back,
// idempotent per (return, card). A card that can no longer take value
// (expired, cancelled, gone) refuses the return: the cashier picks store
// credit or cash instead.
func (s *DefaultService) reloadReturnGiftCards(ctx context.Context, repo plugincaps.CRUDPort, p returnPayout, amount float64) ([]map[string]any, error) {
	prior, err := priorReturnRefundPayloads(ctx, repo, p.tenantID, p.companyID, crud.Stringify(p.sale["id"]))
	if err != nil {
		return nil, err
	}
	reloaded := map[string]float64{}
	for _, raw := range prior {
		for _, c := range conv.ExtractItems(raw["gift_cards"]) {
			if m, ok := c.(map[string]any); ok {
				reloaded[crud.Stringify(m["key"])] += conv.ToFloat64(m["amount"])
			}
		}
	}
	type share struct {
		card   saleGiftCardRedemption
		amount float64
	}
	var shares []share
	d := saleRowDecimals(p.sale)
	left := money.Round(amount, d)
	for _, r := range saleGiftCardRedemptions(p.sale) {
		if left <= 0 {
			break
		}
		room := money.Round(r.Amount-reloaded[r.key()], d)
		if room <= 0 {
			continue
		}
		take := math.Min(left, room)
		shares = append(shares, share{card: r, amount: money.Round(take, d)})
		left = money.Round(left-take, d)
	}
	if left > 0 {
		return nil, apperr.Validation(fmt.Sprintf("the sale's gift cards cannot take back %.*f more; choose store credit or cash", d, left))
	}
	out := make([]map[string]any, 0, len(shares))
	for _, sh := range shares {
		card, err := repo.Get(ctx, "GiftCard", sh.card.CardID)
		if err != nil || card == nil || crud.Stringify(card["company_id"]) != p.companyID {
			return nil, apperr.Validation("a gift card this sale was paid with no longer exists; choose store credit or cash")
		}
		number := strings.TrimSpace(crud.Stringify(card["card_number"]))
		res, err := s.giftCards.IssueCard(ctx, plugincaps.GiftCardIssueRequest{
			TenantID:      p.tenantID,
			CompanyID:     p.companyID,
			Amount:        sh.amount,
			Currency:      saleCurrency(p.sale),
			CardNumber:    number,
			ReferenceType: "return",
			ReferenceID:   p.returnID + ":" + sh.card.key(),
			IssuedBy:      tenant.FromContext(ctx).UserID,
		})
		if err != nil {
			if apperr.IsClientStatus(err) {
				return nil, apperr.Validation("the gift card cannot take the refund back (" + err.Error() + "); choose store credit or cash")
			}
			return nil, apperr.Wrap("reload gift card", err)
		}
		entry := map[string]any{"key": sh.card.key(), "amount": sh.amount}
		if res != nil {
			entry["card_id"] = res.CardID
			entry["balance"] = res.Balance
		}
		out = append(out, entry)
	}
	return out, nil
}

// restoreReturnLoyaltyPoints gives back the points that paid for the refunded
// share of the sale's loyalty tender (points redeemed × refunded / tendered),
// idempotent per return.
func (s *DefaultService) restoreReturnLoyaltyPoints(ctx context.Context, repo plugincaps.CRUDPort, p returnPayout, customerID string, amount float64) (float64, error) {
	if customerID == "" {
		return 0, apperr.Validation("loyalty points need a customer on the sale; choose another refund method")
	}
	payments, err := loadSalePaymentTenders(ctx, repo, p.tenantID, p.companyID, crud.Stringify(p.sale["id"]))
	if err != nil {
		return 0, err
	}
	var tendered float64
	for _, t := range payments {
		if tender.Classify(t.Method) == tender.Loyalty {
			tendered += t.Amount
		}
	}
	redeemed := saleLoyaltyPointsRedeemed(p.sale)
	if redeemed <= 0 || tendered <= 0 {
		return 0, apperr.Validation("the points this sale redeemed are unknown; choose store credit or cash")
	}
	points := math.Min(redeemed, math.Round(redeemed*amount/tendered*1e4)/1e4)
	if points <= 0 {
		return 0, nil
	}
	given, err := s.loyaltyPoints.RestoreReturnPoints(ctx, p.tenantID, p.companyID, customerID, crud.Stringify(p.sale["id"]), p.returnID, points)
	if appIsOff(err) {
		// The points share goes back only as points, whatever the refund method.
		return 0, apperr.Conflict("This sale was paid partly with loyalty points. Turn the Loyalty app back on to take its goods back.").
			WithDetails(map[string]any{"reason": "app_off", "app": "Loyalty"})
	}
	if err != nil {
		return 0, apperr.Wrap("give loyalty points back", err)
	}
	// The refund row records the full loyalty amount, so every point behind
	// it must actually go back (a rounding hair aside).
	if points-given > 0.01 {
		return 0, apperr.Conflict(fmt.Sprintf("only %s of the %s points this refund needs can be given back (the sale's redeemed points were already restored); choose store credit or cash",
			strconv.FormatFloat(given, 'f', -1, 64), strconv.FormatFloat(points, 'f', -1, 64)))
	}
	return given, nil
}
