package online

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var _ plugincaps.OnlineOrderReturnRefundPort = (*Service)(nil)

// HasPaidOnlineOrder reports whether saleID settled a prepaid online order.
func (s *Service) HasPaidOnlineOrder(ctx context.Context, saleID string) (bool, error) {
	saleID = strings.TrimSpace(saleID)
	if saleID == "" || s == nil || s.deps.DB == nil {
		return false, nil
	}
	scope := tenant.FromContext(ctx)
	var exists bool
	err := db.Querier(ctx, s.deps.DB).QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM online_orders
		WHERE tenant_id = $1 AND company_id = $2 AND sale_id = $3 AND pay_online = true AND paid_amount > 0
	)`, scope.TenantID, scope.CompanyID, saleID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check prepaid online order for sale: %w", err)
	}
	return exists, nil
}

// QueueReturnRefund records a durable card-refund job inside the POS return
// transaction so Stripe is never called while holding a database transaction.
func (s *Service) QueueReturnRefund(ctx context.Context, req plugincaps.OnlineOrderReturnRefund) (bool, error) {
	saleID := strings.TrimSpace(req.SaleID)
	returnID := strings.TrimSpace(req.ReturnID)
	if saleID == "" || returnID == "" || req.Amount <= 0 || s == nil || s.deps.DB == nil {
		return false, nil
	}
	scope := tenant.FromContext(ctx)
	q := db.Querier(ctx, s.deps.DB)
	var orderID, currency string
	err := q.QueryRow(ctx, `SELECT id, currency FROM online_orders
		WHERE tenant_id = $1 AND company_id = $2 AND sale_id = $3 AND pay_online = true AND paid_amount > 0`,
		scope.TenantID, scope.CompanyID, saleID).Scan(&orderID, &currency)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("find prepaid online order for return refund: %w", err)
	}
	if currency == "" {
		currency = req.Currency
	}
	decimals := money.Decimals(currency)
	amount := decimal.NewFromFloat(req.Amount).Round(int32(decimals))
	if err := onlinepay.EnqueueRefundJob(ctx, q, onlinepay.RefundJob{
		Purpose:     onlinepay.PurposeOrder,
		ReferenceID: orderID,
		SaleID:      saleID,
		ReturnID:    returnID,
		Amount:      amount,
		Currency:    currency,
		RefundKey:   fmt.Sprintf("return:%s:%s", returnID, orderID),
	}); err != nil {
		return false, err
	}
	return true, nil
}

// settleReturnRefundJob marks the pending prepaid_order return refund Payment
// completed (clearing refund_status to NULL per chk_payments_refund_status)
// and updates online_orders.refunded_amount once Stripe confirms the refund.
// Idempotent when retried after a partial failure.
func (s *Service) settleReturnRefundJob(ctx context.Context, job onlinepay.RefundJob, back onlinepay.Refunded) error {
	if s == nil || s.deps.DB == nil {
		return nil
	}
	scope := tenant.FromContext(ctx)
	now := s.deps.Now(ctx)
	return db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(txCtx context.Context, _ db.Tx) error {
		settled, err := s.settleReturnRefundPayment(txCtx, job, back)
		if err != nil {
			return err
		}
		if job.Purpose == onlinepay.PurposeOrder && job.ReferenceID != "" && (settled > 0 || job.SaleID == "") {
			q := db.Querier(txCtx, s.deps.DB)
			if job.SaleID == "" {
				// Without a sale payment row to mark completed, guard the order
				// adjustment with a transactional marker per job so retries never
				// double-shift sale_paid_amount into refunded_amount.
				fresh, err := claimOrderReturnRefund(txCtx, q, scope, job)
				if err != nil {
					return err
				}
				if !fresh {
					return nil
				}
			}
			order, err := s.load(txCtx, job.ReferenceID, true)
			if err != nil {
				return err
			}
			// The sale took this money of what the guest paid, and gives it back.
			if _, err := q.Exec(txCtx, `UPDATE online_orders
				SET refunded_amount = refunded_amount + LEAST(sale_paid_amount, $4::numeric),
					sale_paid_amount = sale_paid_amount - LEAST(sale_paid_amount, $4::numeric), updated_at = $5
				WHERE tenant_id = $1 AND company_id = $2 AND id = $3`,
				scope.TenantID, scope.CompanyID, job.ReferenceID, job.Amount.String(), now); err != nil {
				return fmt.Errorf("record refunded amount on online order: %w", err)
			}
			return s.publish(txCtx, order.ID, order)
		}
		return nil
	})
}

func claimOrderReturnRefund(ctx context.Context, q db.DBTX, scope tenant.Scope, job onlinepay.RefundJob) (bool, error) {
	claimID := strings.TrimSpace(job.ID)
	if claimID == "" {
		claimID = strings.TrimSpace(job.RefundKey)
	}
	if claimID == "" {
		return false, errors.New("return refund job requires an id or refund_key for idempotency")
	}
	tag, err := q.Exec(ctx, `INSERT INTO online_payment_events (tenant_id, company_id, provider, event_id, event_type)
		VALUES ($1, $2, 'refund_job', $3, 'order_refund_applied')
		ON CONFLICT (tenant_id, company_id, provider, event_id) DO NOTHING`,
		scope.TenantID, scope.CompanyID, claimID)
	if err != nil {
		return false, fmt.Errorf("record return refund idempotency marker: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (s *Service) settleReturnRefundPayment(ctx context.Context, job onlinepay.RefundJob, back onlinepay.Refunded) (int, error) {
	if job.SaleID == "" || job.ReturnID == "" || s.deps.CRUD == nil {
		return 0, nil
	}
	now := s.deps.Now(ctx)
	rows, err := s.returnRefundPayments(ctx, job, map[string]any{"status": "pending"})
	if err != nil {
		return 0, err
	}
	settled := 0
	for _, row := range rows {
		notes := strings.TrimSpace(crud.Stringify(row["void_reason"]))
		line := "Refunded automatically to card"
		if back.ProviderRefundID != "" {
			line += " (" + back.ProviderRefundID + ")"
		}
		if notes != "" {
			line = notes + "\n" + line
		}
		patch := map[string]any{
			"status":        "completed",
			"paid_at":       now,
			"refund_status": nil,
			"void_reason":   line,
			"updated_at":    now,
		}
		if back.ProviderRefundID != "" {
			patch["reference_number"] = back.ProviderRefundID
		}
		id := crud.Stringify(row["id"])
		updated, err := s.deps.CRUD.Update(ctx, "Payment", id, patch)
		if err != nil {
			return 0, fmt.Errorf("settle prepaid return refund payment: %w", err)
		}
		// The provider has given the money back.
		if err := crud.PublishStatusChange(rulehooks.Settled(ctx), "Payment", id, row, updated); err != nil {
			return 0, err
		}
		settled++
	}
	return settled, nil
}

// returnRefundPayments are the payments of the return a job refunds that match
// also.
func (s *Service) returnRefundPayments(ctx context.Context, job onlinepay.RefundJob, also map[string]any) ([]map[string]any, error) {
	scope := tenant.FromContext(ctx)
	filter := map[string]any{
		"tenant_id":      scope.TenantID,
		"company_id":     scope.CompanyID,
		"reference_type": "sale",
		"reference_id":   job.SaleID,
		"payment_method": plugincaps.PrepaidOrderTender,
		"__skip_total":   true,
		"__fields":       []string{"id", "status", "raw_payload", "void_reason"},
	}
	maps.Copy(filter, also)
	const pageSize int32 = 50
	var matched []map[string]any
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := s.deps.CRUD.List(ctx, "Payment", filter, pageSize, offset)
		if err != nil {
			return nil, fmt.Errorf("find the prepaid refund payments of a return: %w", err)
		}
		for _, row := range rows {
			raw, _ := row["raw_payload"].(map[string]any)
			if strings.TrimSpace(conv.AsString(raw["return_id"])) == job.ReturnID {
				matched = append(matched, row)
			}
		}
		if len(rows) < int(pageSize) {
			break
		}
	}
	return matched, nil
}

// returnRefundGivenBack reports that staff gave the money of a return's queued
// card refund back by hand.
func (s *Service) returnRefundGivenBack(ctx context.Context, job onlinepay.RefundJob) (bool, error) {
	if job.SaleID == "" || job.ReturnID == "" || s.deps.CRUD == nil {
		return false, nil
	}
	rows, err := s.returnRefundPayments(ctx, job, map[string]any{"refund_status": "manual"})
	return len(rows) > 0, err
}
