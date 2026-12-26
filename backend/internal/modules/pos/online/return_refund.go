package online

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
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
