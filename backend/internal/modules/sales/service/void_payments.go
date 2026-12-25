package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/sales/service/sale"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/paymentflow"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// voidTender is one tender a void gives back.
type voidTender struct {
	Method string
	Amount float64
}

// extractPaymentDetails returns the sale's payment_details object, stored in
// its raw_payload.
func extractPaymentDetails(existing map[string]any) map[string]any {
	return asObject(asObject(existing["raw_payload"])["payment_details"])
}

func asObject(v any) map[string]any {
	m, _ := conv.JSONObject(v)
	return m
}

// loadSalePaymentTenders returns the sale's checkout Payment rows (one per
// tender, net of change, including gift-card and loyalty tenders).
func loadSalePaymentTenders(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID, saleID string,
) ([]voidTender, error) {
	filters := map[string]any{
		"tenant_id":      tenantID,
		"company_id":     companyID,
		"reference_type": "sale",
		"reference_id":   saleID,
		"payment_type":   "sale_payment",
		"__fields":       []string{"status", "amount", "payment_method"},
		"__skip_total":   true,
	}
	const batch = int32(200)
	var out []voidTender
	for offset := int32(0); ; offset += batch {
		rows, _, err := repo.List(ctx, "Payment", filters, batch, offset)
		if err != nil {
			return nil, logging.LogInfraErrorAndReturn(ctx, "sales.void.payments_list_failed", "sales.service", "void_payments", err)
		}
		for _, row := range rows {
			status := strings.ToLower(strings.TrimSpace(crud.Stringify(row["status"])))
			if status != "completed" {
				continue
			}
			amount, valid := conv.AsFloat64(row["amount"])
			if !valid || amount <= 0 {
				return nil, apperr.Validation("a completed sale payment has an invalid amount")
			}
			if _, ok := money.ToMinorChecked(amount, money.MaxDecimals); !ok {
				return nil, apperr.Validation("a completed sale payment exceeds the supported range")
			}
			method := strings.TrimSpace(strings.ToLower(crud.Stringify(row["payment_method"])))
			if method == "" {
				return nil, apperr.Validation("a completed sale payment has no payment method")
			}
			out = append(out, voidTender{
				Method: method,
				Amount: amount,
			})
		}
		if int32(len(rows)) < batch {
			return out, nil
		}
	}
}

// voidTenderGivenBack reports whether a void gives the tender back in its own
// transaction: cash from the drawer, store credit, the account, gift cards,
// loyalty points, exchange credit and what a guest paid on the ordering page,
// which is held for the order again. Card, online and bank tenders are
// refunded outside the ERP.
func voidTenderGivenBack(method string) bool {
	if method == exchangeCreditTender || method == prepaidOrderTender {
		return true
	}
	switch tender.Classify(method) {
	case tender.Cash, tender.StoreCredit, tender.Account, tender.GiftCard, tender.Loyalty:
		return true
	}
	return false
}

// createVoidReversalPayments records one outgoing reversal Payment per
// reversed tender. A tender the void gives back itself (voidTenderGivenBack)
// is completed. A card, online or bank reversal stays pending (refund_status
// pending) until someone refunds it on the terminal, gateway or bank and
// marks it refunded.
func (s *DefaultService) createVoidReversalPayments(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID, saleID, customerID string,
	existing map[string]any,
	tenders []voidTender,
	reason string,
	now time.Time,
) error {
	currency := saleCurrency(existing)
	saleNumber := crud.Stringify(existing["invoice_number"])
	for _, t := range tenders {
		if t.Amount <= 0 {
			continue
		}
		id := uuid.New().String()
		status := "completed"
		notes := "Sale voided"
		owed := !voidTenderGivenBack(t.Method)
		if owed {
			status = "pending"
			notes = "Sale voided: refund this amount on the card terminal, payment gateway or bank"
		}
		if reason != "" {
			notes += " (" + reason + ")"
		}
		reversalPaymentData := map[string]any{
			"id":             id,
			"tenant_id":      tenantID,
			"company_id":     companyID,
			"payment_type":   paymentTypeVoidReversal,
			"reference_type": "sale",
			"reference_id":   saleID,
			"payment_method": t.Method,
			"direction":      paymentflow.Out,
			"status":         status,
			"amount":         t.Amount,
			"void_reason":    notes, // payments has no notes column
			"created_at":     now,
			"updated_at":     now,
		}
		if customerID != "" {
			reversalPaymentData["customer_id"] = customerID
		}
		if currency != "" {
			reversalPaymentData["currency"] = currency
		}
		if saleNumber != "" {
			reversalPaymentData["reference_number"] = saleNumber
		}
		if owed {
			reversalPaymentData["refund_status"] = refundStatusPending
		}
		if err := s.createPaymentRow(ctx, repo, reversalPaymentData); err != nil {
			return logging.LogInfraErrorAndReturn(
				ctx,
				"sales.op.failed",
				"sales.service",
				"op",
				fmt.Errorf("create reversal payment: %w", err),
			)
		}
	}
	return nil
}

// voidSessionDeltas mirrors what checkout added to the session: cash and card
// portions of the reversed tenders.
func voidSessionDeltas(tenders []voidTender) (cashDelta, cardDelta, mobileDelta float64) {
	for _, t := range tenders {
		if sale.IsCashMethod(t.Method) {
			cashDelta -= t.Amount
		}
		switch {
		case tender.IsMobile(t.Method):
			mobileDelta -= t.Amount
		case sale.IsCardMethod(t.Method):
			cardDelta -= t.Amount
		}
	}
	return cashDelta, cardDelta, mobileDelta
}

func (s *DefaultService) reverseSessionTotals(
	ctx context.Context,
	tenantID, companyID, sessionID string,
	saleTotal float64,
	tenders []voidTender,
) error {
	if sessionID == "" {
		return nil
	}
	cashDelta, cardDelta, mobileDelta := voidSessionDeltas(tenders)
	if err := s.posLookup.AdjustSessionTotalsForVoid(ctx, tenantID, companyID, sessionID, saleTotal, cashDelta, cardDelta, mobileDelta); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.void.session_totals_failed", "sales.service", "void_session_totals", err)
	}
	return nil
}
