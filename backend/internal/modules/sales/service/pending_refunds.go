package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A card/online void reversal or return refund is money the ERP cannot give
// back itself: it stays a pending Payment (refund_status pending) until a
// person refunds it on the card terminal, gateway dashboard or bank and marks
// it refunded (refund_status manual). Only then does it count as refunded.
const (
	refundStatusPending = "pending"
	refundStatusManual  = "manual"

	paymentTypeVoidReversal = "void_reversal"
	// paymentTypeReturnRefund is a return's refund payment. Card/online ones
	// stay pending exactly like a void reversal.
	paymentTypeReturnRefund = "return_refund"

	refundPage = int32(100)
)

// refundPaymentTypes are the payment types that can owe a customer money.
func refundPaymentTypes() map[string]any {
	return map[string]any{"$in": []string{paymentTypeVoidReversal, paymentTypeReturnRefund}}
}

func saleCurrency(existing map[string]any) string {
	if c := strings.TrimSpace(crud.Stringify(existing["currency"])); c != "" {
		return c
	}
	if raw := asObject(existing["raw_payload"]); raw != nil {
		return strings.TrimSpace(crud.Stringify(raw["currency"]))
	}
	return ""
}

// PendingRefund is an open card/online refund of a void or a return.
type PendingRefund struct {
	// Source is "void" or "return"; returns also carry their id and number.
	Source        string     `json:"source"`
	ReturnID      string     `json:"return_id,omitempty"`
	ReturnNumber  string     `json:"return_number,omitempty"`
	PaymentID     string     `json:"payment_id"`
	SaleID        string     `json:"sale_id"`
	SaleNumber    string     `json:"sale_number"`
	Amount        float64    `json:"amount"`
	Currency      string     `json:"currency"`
	PaymentMethod string     `json:"payment_method"`
	RefundStatus  string     `json:"refund_status"`
	CreatedAt     *time.Time `json:"created_at,omitempty"`
	// CardRefund is where the refund stands that is sent to the card by itself:
	// sending, sent, unsure or refused, and CardProblem what went wrong. Only a
	// refused one, or a refund without one, can be marked given back by hand.
	CardRefund  string `json:"card_refund,omitempty"`
	CardProblem string `json:"card_problem,omitempty"`
}

// ListPendingRefundsRequest pages the open refunds of the current company.
type ListPendingRefundsRequest struct {
	Page int `json:"page"`
	Size int `json:"size"`
}

// ListPendingRefundsResponse is one page of open refunds.
type ListPendingRefundsResponse struct {
	Items []PendingRefund `json:"items"`
	Total int64           `json:"total"`
	Page  int             `json:"page"`
	Size  int             `json:"size"`
}

// ListPendingRefunds lists card/online void reversals and return refunds
// whose money has not been given back yet.
func (s *DefaultService) ListPendingRefunds(ctx context.Context, req ListPendingRefundsRequest) (*ListPendingRefundsResponse, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	res := pagination.ResolveWithMax(req.Page, req.Size, 100)
	repo := s.Repo()
	rows, total, err := repo.List(ctx, "Payment", map[string]any{
		"tenant_id":    resolved.TenantID,
		"company_id":   resolved.CompanyID,
		"payment_type": refundPaymentTypes(),
		"status":       "pending",
		// The panel shows how many refunds are owed; a list counts on request.
		"include_total": true,
		"__fields": []string{
			"id", "reference_id", "reference_number", "payment_type", "status",
			"raw_payload", "amount", "currency", "payment_method", "created_at",
		},
	}, res.Size, res.Offset)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "sales.refund.list_failed", "sales.service", "list_pending_refunds", err)
	}
	saleNumbers := map[string]string{}
	missing := make([]any, 0)
	for _, row := range rows {
		saleID := crud.Stringify(row["reference_id"])
		number := crud.Stringify(row["reference_number"])
		if number == "" && saleID != "" {
			missing = append(missing, saleID)
		}
	}
	if len(missing) > 0 {
		sales, _, err := repo.List(ctx, "Sale", map[string]any{
			"id": map[string]any{"$in": missing}, "__skip_total": true,
		}, int32(len(missing)), 0)
		if err != nil {
			return nil, logging.LogInfraErrorAndReturn(ctx, "sales.refund.list_sales_failed", "sales.service", "list_pending_refunds", err)
		}
		for _, saleRow := range sales {
			saleNumbers[crud.Stringify(saleRow["id"])] = crud.Stringify(saleRow["invoice_number"])
		}
	}
	prepaid := make([]string, 0)
	for _, row := range rows {
		if returnID := cardRefundReturn(row); returnID != "" {
			prepaid = append(prepaid, returnID)
		}
	}
	var card map[string]onlinepay.CardRefund
	if len(prepaid) > 0 {
		if card, err = onlinepay.CardRefunds(ctx, db.Querier(ctx, s.deps.DB), prepaid); err != nil {
			return nil, logging.LogInfraErrorAndReturn(ctx, "sales.refund.list_card_refunds_failed", "sales.service", "list_pending_refunds", err)
		}
	}
	out := &ListPendingRefundsResponse{Items: make([]PendingRefund, 0, len(rows)), Total: total, Page: int(res.Page), Size: int(res.Size)}
	for _, row := range rows {
		saleID := crud.Stringify(row["reference_id"])
		number := crud.Stringify(row["reference_number"])
		if number == "" {
			number = saleNumbers[saleID]
		}
		source := "void"
		var returnID, returnNumber string
		if crud.Stringify(row["payment_type"]) == paymentTypeReturnRefund {
			source = "return"
			raw := asObject(row["raw_payload"])
			returnID = crud.Stringify(raw["return_id"])
			returnNumber = crud.Stringify(raw["return_number"])
		}
		item := PendingRefund{
			Source:        source,
			ReturnID:      returnID,
			ReturnNumber:  returnNumber,
			PaymentID:     crud.Stringify(row["id"]),
			SaleID:        saleID,
			SaleNumber:    number,
			Amount:        conv.ToFloat64(row["amount"]),
			Currency:      crud.Stringify(row["currency"]),
			PaymentMethod: crud.Stringify(row["payment_method"]),
			RefundStatus:  refundStatusPending,
			CardRefund:    card[returnID].Standing,
			CardProblem:   card[returnID].Problem,
		}
		if t := conv.ToTime(row["created_at"]); !t.IsZero() {
			item.CreatedAt = &t
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// PendingRefundActionRequest names one open refund and how it was given back.
type PendingRefundActionRequest struct {
	PaymentID string `json:"payment_id"`
	// Reference identifies the refund outside the ERP (terminal receipt,
	// gateway refund id, bank transfer); it is required.
	Reference string `json:"reference"`
	Note      string `json:"note"`
}

// cardRefundReturn is the return whose refund is sent back to the card it was
// paid with online, "" for every other refund.
func cardRefundReturn(row map[string]any) string {
	if crud.Stringify(row["payment_method"]) != plugincaps.PrepaidOrderTender {
		return ""
	}
	return strings.TrimSpace(crud.Stringify(asObject(row["raw_payload"])["return_id"]))
}

// MarkPendingRefundManual records that an open refund was given back outside
// the ERP, which ends the refund to the card it may still have waiting. The
// refund row is locked; repeating it on a settled refund returns
// the record unchanged.
func (s *DefaultService) MarkPendingRefundManual(ctx context.Context, req PendingRefundActionRequest) (map[string]any, error) {
	id := strings.TrimSpace(req.PaymentID)
	if id == "" {
		return nil, apperr.Validation("payment_id is required")
	}
	reference := strings.TrimSpace(req.Reference)
	if reference == "" {
		return nil, apperr.Validation("reference is required: the terminal receipt, gateway refund id or bank transfer that gave the money back")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	repo := s.Repo()
	now := s.deps.Now(ctx)
	var out map[string]any
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		row, err := lockRefundPayment(txCtx, repo, resolved.TenantID, resolved.CompanyID, id)
		if err != nil {
			return err
		}
		if !refundOpen(row) {
			out = row
			return nil
		}
		if returnID := cardRefundReturn(row); returnID != "" {
			if err := onlinepay.CancelCardRefund(txCtx, returnID); err != nil {
				return err
			}
		}
		notes := strings.TrimSpace(crud.Stringify(row["void_reason"]))
		if notes != "" {
			notes += "\n"
		}
		line := "Refunded manually (" + reference + ")"
		if who := tenant.FromContext(txCtx).UserID; who != "" {
			line += " by " + who
		}
		if note := strings.TrimSpace(req.Note); note != "" {
			line += ": " + note
		}
		// The money is back with the customer: no rule can refuse that now.
		updated, err := updateRecord(rulehooks.Settled(txCtx), repo, "Payment", row, map[string]any{
			"status":        "completed",
			"paid_at":       now,
			"refund_status": refundStatusManual,
			"void_reason":   notes + line, // payments has no notes column
			"updated_at":    now,
		})
		if err != nil {
			return logging.LogInfraErrorAndReturn(txCtx, "sales.refund.manual_failed", "sales.service", "mark_refund_manual", err)
		}
		out = updated
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func lockRefundPayment(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID, paymentID string) (map[string]any, error) {
	rows, _, err := repo.ListForUpdate(ctx, "Payment", map[string]any{
		"id":           paymentID,
		"tenant_id":    tenantID,
		"company_id":   companyID,
		"payment_type": refundPaymentTypes(),
		"__skip_total": true,
	}, 1, 0)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "sales.refund.lock_failed", "sales.service", "mark_refund_manual", err)
	}
	if len(rows) == 0 {
		return nil, apperr.NotFound("refund", paymentID)
	}
	return rows[0], nil
}

// refundOpen reports whether the refund's money is still owed.
func refundOpen(row map[string]any) bool {
	return strings.EqualFold(strings.TrimSpace(crud.Stringify(row["status"])), "pending") &&
		crud.Stringify(row["refund_status"]) != refundStatusManual
}
