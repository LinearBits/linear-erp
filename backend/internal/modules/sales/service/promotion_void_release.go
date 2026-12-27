package service

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// releaseSaleDiscountUses gives back the promotion and coupon uses a voided sale
// consumed. It runs inside the void transaction: each promotion/coupon row is
// locked before its counter is decremented, and the claim/redemption row is
// marked released (kept as the record of what the sale used), so the use can
// never be released twice.
func releaseSaleDiscountUses(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID, saleID string,
) error {
	if saleID == "" {
		return nil
	}
	claims, err := listSaleScopedRows(ctx, repo, salePromotionClaimEntity, tenantID, saleID)
	if err != nil {
		return fmt.Errorf("list promotion claims for void: %w", err)
	}
	// Same lock order as the claim stage (promotion id ascending).
	sort.Slice(claims, func(i, j int) bool {
		return conv.AsString(claims[i]["promotion_id"]) < conv.AsString(claims[j]["promotion_id"])
	})
	for _, claim := range claims {
		promotionID := conv.AsString(claim["promotion_id"])
		if promotionID != "" {
			if err := decrementLockedUsage(ctx, repo, "Promotion", tenantID, companyID, promotionID); err != nil {
				return err
			}
		}
		if err := markDiscountUseReleased(ctx, repo, salePromotionClaimEntity, claim); err != nil {
			return err
		}
	}

	redemptions, err := listSaleScopedRows(ctx, repo, couponRedemptionEntity, tenantID, saleID)
	if err != nil {
		return fmt.Errorf("list coupon redemptions for void: %w", err)
	}
	sort.Slice(redemptions, func(i, j int) bool {
		return conv.AsString(redemptions[i]["coupon_id"]) < conv.AsString(redemptions[j]["coupon_id"])
	})
	for _, redemption := range redemptions {
		couponID := conv.AsString(redemption["coupon_id"])
		if couponID != "" {
			if err := decrementLockedUsage(ctx, repo, "Coupon", tenantID, companyID, couponID); err != nil {
				return err
			}
		}
		if err := markDiscountUseReleased(ctx, repo, couponRedemptionEntity, redemption); err != nil {
			return err
		}
	}
	return nil
}

func markDiscountUseReleased(ctx context.Context, repo plugincaps.CRUDPort, entity string, use map[string]any) error {
	now := time.Now()
	if _, err := updateRecord(ctx, repo, entity, use, map[string]any{"released": true, "released_at": now, "updated_at": now}); err != nil {
		return fmt.Errorf("release %s %s: %w", entity, conv.AsString(use["id"]), err)
	}
	return nil
}

// listSaleScopedRows lists the sale's unreleased claims or redemptions.
func listSaleScopedRows(ctx context.Context, repo plugincaps.CRUDPort, entity, tenantID, saleID string) ([]map[string]any, error) {
	filters := map[string]any{"sale_id": saleID, "released": false}
	if tenantID != "" {
		filters["tenant_id"] = tenantID
	}
	rows, _, err := repo.List(ctx, entity, filters, 500, 0)
	return rows, err
}

// decrementLockedUsage locks entity row id and lowers current_uses by one, never
// below zero. A row that no longer exists (deleted promotion/coupon) has nothing
// to release.
func decrementLockedUsage(ctx context.Context, repo plugincaps.CRUDPort, entity, tenantID, companyID, id string) error {
	filters := map[string]any{"id": id}
	if tenantID != "" {
		filters["tenant_id"] = tenantID
	}
	rows, _, err := repo.ListForUpdate(ctx, entity, filters, 1, 0)
	if err != nil {
		return fmt.Errorf("lock %s %s for void: %w", entity, id, err)
	}
	if len(rows) == 0 {
		return nil
	}
	if !rowVisibleToCompany(rows[0], companyID) {
		return apperr.Forbidden(fmt.Sprintf("%s %s belongs to another company", entity, id))
	}
	current := int64(conv.ToFloat64(rows[0]["current_uses"]))
	if current <= 0 {
		return nil
	}
	if _, err := repo.Update(ctx, entity, id, map[string]any{
		"current_uses": current - 1,
		"updated_at":   time.Now(),
	}); err != nil {
		return fmt.Errorf("release %s %s use: %w", entity, id, err)
	}
	return nil
}
