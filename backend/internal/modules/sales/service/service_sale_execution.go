package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// A sale is completed when checkout has booked it, until it is voided. Its
// returns say how much of it came back (saleReturnBookkeeping).
const (
	saleStatusCompleted = "completed"
	saleStatusVoided    = rulehooks.StatusVoided
)

// createSaleRecordTyped inserts the top-level types.Sale and its Items, and
// announces the sale.
func (s *DefaultService) createSaleRecordTyped(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	p saleParams,
) (*types.Sale, error) {
	sale := types.Sale{
		BaseModel: types.BaseModel{
			ID:        p.SaleID,
			TenantID:  p.TenantID,
			CompanyID: p.CompanyID,
			CreatedAt: p.Now,
			UpdatedAt: p.Now,
			// The user who rang the sale up: "own records" dashboards
			// narrow sales to it.
			CreatedBy: strings.TrimSpace(tenant.FromContext(ctx).UserID),
		},
		SaleNumber:        p.InvoiceNumber,
		Status:            saleStatusCompleted,
		PaymentMethod:     p.PaymentMethod,
		Currency:          p.Currency,
		Subtotal:          money.FromDecimal(p.Subtotal, money.Decimals(p.Currency)),
		Tax:               money.FromDecimal(p.Tax, money.Decimals(p.Currency)),
		Discount:          money.FromDecimal(p.Discount, money.Decimals(p.Currency)),
		Total:             money.FromDecimal(p.Total, money.Decimals(p.Currency)),
		AmountReceived:    money.FromDecimal(p.AmountReceived, money.Decimals(p.Currency)),
		ChangeGiven:       money.FromDecimal(p.ChangeGiven, money.Decimals(p.Currency)),
		CustomerID:        p.CustomerID,
		CustomerName:      p.CustomerName,
		RegisterID:        p.RegisterID,
		SessionID:         p.SessionID,
		CashierID:         p.CashierID,
		CashierName:       p.CashierName,
		SalesRepID:        p.SalesRepID,
		Notes:             p.Notes,
		IdempotencyKey:    p.IdempotencyKey,
		RequestHash:       p.RequestHash,
		LogicApplied:      p.LogicApplied,
		LateSale:          p.LateSale,
		AgeCheck:          p.AgeCheck,
		TaxExemptOverride: p.TaxExemptRecord,
		OrderType:         p.OrderType,
	}
	if len(p.PaymentDetails) > 0 && string(p.PaymentDetails) != "null" {
		sale.PaymentDetails = append(json.RawMessage(nil), p.PaymentDetails...)
	}
	if len(p.AppliedPromos) > 0 && string(p.AppliedPromos) != "null" {
		sale.AppliedPromotions = append(json.RawMessage(nil), p.AppliedPromos...)
	}
	// The tax per component, under raw_payload "tax_breakdown".
	if breakdown := buildSaleTaxBreakdown(p.Items, money.Decimals(p.Currency)); breakdown != nil {
		sale.TaxBreakdown = breakdown
	}

	rawItems, err := json.Marshal(p.Items)
	if err != nil {
		return nil, fmt.Errorf("marshal sale Items: %w", err)
	}
	sale.Items = json.RawMessage(rawItems)

	err = s.salesRepo.CreateSaleWithItems(ctx, &sale, p.SaleItems)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx,
			"sales.record.create_failed",
			"sales.service",
			"create_record",
			err,
		)
	}
	if err := s.announceSale(ctx, repo, p, &sale); err != nil {
		return nil, err
	}
	return &sale, nil
}

// claimAppliedPromotions reserves one use of every promotion in the sale's
// applied_promotions payload. reconcileSaleTotals has already replaced that
// payload with the server-verified promotions, so only promotions the server
// granted are claimed. Each claim locks its promotion row FOR UPDATE inside the
// sale tx: the loser of a max-use (or per-customer limit) race gets a 409 and the
// whole sale rolls back. A resumed sale finds its existing claims and does not
// claim again.
func (s *DefaultService) claimAppliedPromotions(ctx context.Context, repo plugincaps.CRUDPort, p saleParams) error {
	ctx = withSoldAt(ctx, p.QueuedAt)
	entries := appliedPromotionEntries(p.AppliedPromos)
	// Lock promotion rows in one global order so two sales claiming the same
	// promotions cannot deadlock.
	sort.Slice(entries, func(i, j int) bool { return entries[i].PromotionID < entries[j].PromotionID })
	for _, entry := range entries {
		if err := claimSalePromotionUse(ctx, repo, p.TenantID, p.CompanyID, p.SaleID, p.CustomerID, entry.PromotionID); err != nil {
			if st := apperr.HTTPStatus(err); st >= 400 && st < 500 {
				return err
			}
			return logging.LogInfraErrorAndReturn(
				ctx, "sales.promotion.claim_failed", "sales.service", "claim_promotion", err,
			)
		}
	}
	return s.redeemSaleCoupon(ctx, repo, p)
}

// redeemSaleCoupon consumes one use of the sale's coupon when it gave the sale
// a discount, inside the sale transaction, after the promotion claims (the
// void release uses the same order). The coupon row is locked FOR UPDATE, so
// concurrent sales cannot overspend max_uses; the loser gets a 409 and the
// whole sale rolls back. A resumed sale finds its redemption and consumes
// nothing.
func (s *DefaultService) redeemSaleCoupon(ctx context.Context, repo plugincaps.CRUDPort, p saleParams) error {
	return RedeemSaleCoupon(ctx, repo, p.TenantID, p.CompanyID, p.SaleID, p.CustomerID, p.CouponCode, p.CouponApplied)
}

// verifiedSaleCouponDiscount is the part of the sale's discount the coupon
// authorizes: the discount the server computes for the sale's coupon (on the
// catalog-priced subtotal after line discounts, as the POS applies it), plus
// one minor unit. The client's own coupon figure (coupon_discount) can only
// lower it; a figure above the server's is logged and its excess stays a
// manual discount under the caller's cap. unexplained is the discount not
// already covered by verified promotions. No coupon, a promotion code, or an
// ineligible coupon authorizes nothing (redeemSaleCoupon refuses the latter).
func (s *DefaultService) verifiedSaleCouponDiscount(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	p saleParams,
	serverSubtotal, lineDiscounts, unexplained float64,
) float64 {
	code := couponLookupCode(p.CouponCode)
	if code == "" || unexplained <= 0 || repo == nil {
		return 0
	}
	coupon, err := lookupSaleCoupon(ctx, repo, p.TenantID, p.CompanyID, code)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "sales.coupon.verify_lookup_failed", logging.ErrorAttr(err), slog.String("sale_id", p.SaleID))
		return 0
	}
	if coupon == nil || saleCouponIneligibility(ctx, repo, p.CompanyID, coupon) != "" {
		return 0
	}
	if minOrder := conv.ToFloat64(coupon["min_order_amount"]); minOrder > 0 && serverSubtotal < minOrder {
		return 0
	}
	server := saleRound(p, computeCouponDiscount(coupon, math.Max(0, serverSubtotal-lineDiscounts)))
	unit := saleFromMinor(p, 1)
	claimed := unexplained
	if p.CouponDiscount != nil {
		client := p.CouponDiscount.InexactFloat64()
		if saleMinor(p, math.Abs(client-server)) > 1 {
			logging.DomainEvent(ctx, "sales.coupon.discount_mismatch",
				slog.String("sale_id", p.SaleID),
				slog.Float64("client_coupon_discount", client),
				slog.Float64("server_coupon_discount", server),
			)
		}
		claimed = math.Min(claimed, math.Max(0, client))
	}
	return math.Min(claimed, server+unit)
}
