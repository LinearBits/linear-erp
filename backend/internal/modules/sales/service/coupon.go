package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	salesdomain "github.com/LinearBits/linear-erp/internal/modules/sales/domain"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

const couponRedemptionEntity = "CouponRedemption"

// RedeemSaleCoupon consumes one use of the company's coupon code for saleID
// inside the caller's transaction and records the discount it gave (the
// verified coupon discount). A sale the coupon gave no discount to consumes
// nothing. The coupon row is locked FOR UPDATE, so concurrent sales cannot
// overspend max_uses; the loser gets a 409 and its transaction rolls back. A
// sale that already redeemed the coupon consumes nothing. A code that is not a
// coupon (a promotion unlock code travels in the same field) is not an error.
func RedeemSaleCoupon(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID, saleID, customerID, code string,
	discount float64,
) error {
	code = couponLookupCode(code)
	if code == "" || saleID == "" || discount <= 0 {
		return nil
	}
	coupon, err := lookupSaleCoupon(ctx, repo, tenantID, companyID, code)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.coupon.lookup_failed", "sales.coupon", "redeem", err)
	}
	if coupon == nil {
		return nil
	}
	couponID := conv.AsString(coupon["id"])
	locked, _, err := repo.ListForUpdate(ctx, "Coupon", map[string]any{"id": couponID, "tenant_id": tenantID}, 1, 0)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.coupon.lock_failed", "sales.coupon", "redeem", err)
	}
	if len(locked) == 0 {
		return apperr.NotFoundMsg("coupon not found")
	}
	coupon = locked[0]
	prior, err := couponRedeemedBySale(ctx, repo, tenantID, couponID, saleID)
	if err != nil || prior != nil {
		return err
	}
	if reason := saleCouponIneligibility(ctx, repo, companyID, coupon); reason != "" {
		return apperr.Validation(fmt.Sprintf("coupon %s cannot be used: %s", code, reason))
	}
	return redeemLockedCoupon(ctx, repo, tenantID, companyID, coupon, saleID, customerID, discount)
}

// lookupSaleCoupon returns the company's live coupon with code (in its stored
// form, couponLookupCode), or nil. Every coupon belongs to one company
// (coupons_owner_scope_chk). Both the sale's coupon check (verifiedSaleCouponDiscount)
// and its redemption (RedeemSaleCoupon) find the coupon here, so a coupon that
// discounted a sale is the one the sale redeems.
func lookupSaleCoupon(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID, code string) (map[string]any, error) {
	coupons, _, err := repo.List(ctx, "Coupon", map[string]any{"code": code, "tenant_id": tenantID}, 50, 0)
	if err != nil {
		return nil, err
	}
	return pickScopedCoupon(coupons, companyID), nil
}

// saleCouponIneligibility is couponIneligibility when the sale is made, in the company's timezone.
func saleCouponIneligibility(ctx context.Context, repo plugincaps.CRUDPort, companyID string, coupon map[string]any) string {
	return couponIneligibility(coupon, sellingTime(ctx), companyLocation(ctx, repo, companyID))
}

// couponIneligibility returns why a coupon cannot be used now, or "": it must
// be active and inside its valid_from..valid_to window (whole-day rule in the
// company's timezone).
func couponIneligibility(coupon map[string]any, now time.Time, loc *time.Location) string {
	if status := strings.ToLower(strings.TrimSpace(crud.Stringify(coupon["status"]))); status != "active" {
		return fmt.Sprintf("coupon is %s", status)
	}
	if raw := crud.Stringify(coupon["valid_from"]); raw != "" {
		start, err := validitywindow.ParseBound(raw, loc, false)
		if err != nil {
			return "coupon has an unreadable start date"
		}
		if now.Before(start) {
			return "coupon is not yet active"
		}
	}
	if raw := crud.Stringify(coupon["valid_to"]); raw != "" {
		end, err := validitywindow.ParseBound(raw, loc, true)
		if err != nil {
			return "coupon has an unreadable end date"
		}
		if now.After(end) {
			return "coupon has expired"
		}
	}
	return ""
}

// couponRedeemedBySale returns saleID's redemption of couponID, or nil.
func couponRedeemedBySale(ctx context.Context, repo plugincaps.CRUDPort, tenantID, couponID, saleID string) (map[string]any, error) {
	prior, _, err := repo.List(ctx, couponRedemptionEntity, map[string]any{
		"tenant_id": tenantID,
		"coupon_id": couponID,
		"sale_id":   saleID,
		"released":  false,
	}, 1, 0)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "sales.coupon.redemption_lookup_failed", "sales.coupon", "redeem", err)
	}
	if len(prior) == 0 {
		return nil, nil
	}
	return prior[0], nil
}

// redeemLockedCoupon consumes one use of coupon for saleID, recording the
// discount it gave. The caller holds the coupon row FOR UPDATE inside its
// transaction and has checked that the sale has not redeemed it yet, so the
// usage counts below cannot race: every redemption of the coupon waits on that
// lock. A reached use limit, overall or for the customer, is a Conflict.
func redeemLockedCoupon(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID string,
	coupon map[string]any,
	saleID, customerID string,
	discount float64,
) error {
	couponID := crud.Stringify(coupon["id"])
	code := crud.Stringify(coupon["code"])
	maxUses := conv.ToFloat64(coupon["max_uses"])
	currentUses := conv.ToFloat64(coupon["current_uses"])
	if maxUses > 0 && currentUses >= maxUses {
		return apperr.Conflict(fmt.Sprintf("coupon %s has reached its usage limit", code))
	}
	customerID = strings.TrimSpace(customerID)
	if err := checkCouponCustomerLimit(ctx, repo, tenantID, coupon, customerID); err != nil {
		return err
	}

	redemption := map[string]any{
		"id":              uuid.New().String(),
		"tenant_id":       tenantID,
		"company_id":      companyID,
		"coupon_id":       couponID,
		"sale_id":         saleID,
		"discount_amount": discount,
		"released":        false,
	}
	if customerID != "" {
		redemption["customer_id"] = customerID
	}
	if _, err := createRecord(ctx, repo, couponRedemptionEntity, redemption); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.coupon.redemption_create_failed", "sales.coupon", "redeem", err)
	}
	patch := map[string]any{
		"current_uses": currentUses + 1,
		"updated_at":   time.Now(),
	}
	if _, err := repo.Update(ctx, "Coupon", couponID, patch); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.coupon.update_failed", "sales.coupon", "redeem", err)
	}
	return crud.PublishUpdated(rulehooks.Settled(ctx), "Coupon", couponID, coupon, patch)
}

// checkCouponCustomerLimit applies the coupon's max_uses_per_customer (unset
// or 0: no limit). A limited coupon needs a customer on the sale, who may hold
// at most that many live (unreleased) redemptions of it; a voided sale's
// redemption is released and no longer counts.
func checkCouponCustomerLimit(ctx context.Context, repo plugincaps.CRUDPort, tenantID string, coupon map[string]any, customerID string) error {
	limit := int64(conv.ToFloat64(coupon["max_uses_per_customer"]))
	if limit <= 0 {
		return nil
	}
	code := crud.Stringify(coupon["code"])
	if customerID == "" {
		return apperr.Validation(fmt.Sprintf("coupon %s is limited per customer; add the customer to the sale", code)).
			WithDetails(map[string]any{"reason": "coupon_needs_customer"})
	}
	used, err := repo.Count(ctx, couponRedemptionEntity, map[string]any{
		"tenant_id":   tenantID,
		"coupon_id":   crud.Stringify(coupon["id"]),
		"customer_id": customerID,
		"released":    false,
	})
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.coupon.customer_uses_failed", "sales.coupon", "redeem", err)
	}
	if used >= limit {
		return apperr.Conflict(fmt.Sprintf("coupon %s has reached its limit for this customer", code)).
			WithDetails(map[string]any{"reason": "coupon_customer_limit"})
	}
	return nil
}

// computeCouponDiscount is the coupon's discount on orderTotal (percentage or
// fixed_amount), never more than the order.
func computeCouponDiscount(coupon map[string]any, orderTotal float64) float64 {
	discountType := strings.ToLower(strings.TrimSpace(crud.Stringify(coupon["discount_type"])))
	discountValue := conv.ToFloat64(coupon["discount_value"])
	return salesdomain.ClampDiscount(salesdomain.ComputeSimpleDiscount(discountType, discountValue, orderTotal), orderTotal, 0)
}

// pickScopedCoupon returns companyID's live (non-archived) coupon among rows
// sharing a code; other companies' rows never match.
func pickScopedCoupon(coupons []map[string]any, companyID string) map[string]any {
	for _, c := range coupons {
		if !conv.ToBool(c["archived"]) && rowVisibleToCompany(c, companyID) {
			return c
		}
	}
	return nil
}
