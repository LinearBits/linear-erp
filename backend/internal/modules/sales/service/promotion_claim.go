package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const salePromotionClaimEntity = "SalePromotionClaim"

// claimSalePromotionUse reserves one use of promotionID for saleID inside the
// sale transaction. The promotion row is locked FOR UPDATE before anything else,
// so the replay check, the per-customer count, the claim insert and the
// current_uses increment are serialized per promotion. Nothing here relies on a
// unique-index violation: inside a Postgres transaction a failed INSERT aborts
// every later statement, so "insert and treat 23505 as already claimed" would
// poison a resumed sale.
func claimSalePromotionUse(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID, saleID, customerID, promotionID string,
) error {
	if promotionID == "" || saleID == "" {
		return nil
	}
	promoRow, promo, err := lockScopedPromotionRow(ctx, repo, tenantID, companyID, promotionID)
	if err != nil {
		return err
	}

	existing, _, err := repo.List(ctx, salePromotionClaimEntity, map[string]any{
		"tenant_id":    tenantID,
		"sale_id":      saleID,
		"promotion_id": promotionID,
		"released":     false,
	}, 1, 0)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return nil
	}

	if !promo.Usable {
		return apperr.Conflict(fmt.Sprintf("promotion %s is no longer active", promotionID))
	}
	if promo.MaxUses > 0 && promo.CurrentUses >= promo.MaxUses {
		return apperr.Conflict(fmt.Sprintf("promotion %s has reached its maximum number of uses", promotionID))
	}
	customerID = strings.TrimSpace(customerID)
	if promo.MaxUsesPerCustomer > 0 {
		if customerID == "" {
			return apperr.Validation(fmt.Sprintf("promotion %s is limited per customer; add the customer to the sale", promotionID))
		}
		used, countErr := countCustomerPromotionUses(ctx, repo, tenantID, companyID, customerID, promotionID)
		if countErr != nil {
			return countErr
		}
		if used >= int64(promo.MaxUsesPerCustomer) {
			return apperr.Conflict(fmt.Sprintf("promotion %s has reached its limit of %d uses for this customer", promotionID, promo.MaxUsesPerCustomer))
		}
	}

	claim := map[string]any{
		"id":           uuid.New().String(),
		"tenant_id":    tenantID,
		"company_id":   companyID,
		"sale_id":      saleID,
		"promotion_id": promotionID,
		"released":     false,
	}
	if customerID != "" {
		claim["customer_id"] = customerID
	}
	if _, err := createRecord(ctx, repo, salePromotionClaimEntity, claim); err != nil {
		return err
	}
	updated, err := repo.Update(ctx, "Promotion", promotionID, map[string]any{
		"current_uses": promo.CurrentUses + 1,
	})
	if err != nil {
		return err
	}
	return crud.PublishUpdated(ctx, "Promotion", promotionID, promoRow, updated)
}

func countCustomerPromotionUses(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID, customerID, promotionID string) (int64, error) {
	return repo.Count(ctx, salePromotionClaimEntity, map[string]any{
		"tenant_id":    tenantID,
		"company_id":   companyID,
		"promotion_id": promotionID,
		"customer_id":  customerID,
		"released":     false,
	})
}

// lockScopedPromotion locks the promotion row and rejects rows owned by another
// company of the tenant.
func lockScopedPromotion(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID, promotionID string,
) (promotionRecord, error) {
	_, rec, err := lockScopedPromotionRow(ctx, repo, tenantID, companyID, promotionID)
	return rec, err
}

func lockScopedPromotionRow(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID, promotionID string,
) (map[string]any, promotionRecord, error) {
	filters := map[string]any{"id": promotionID}
	if tenantID != "" {
		filters["tenant_id"] = tenantID
	}
	rows, _, err := repo.ListForUpdate(ctx, "Promotion", filters, 1, 0)
	if err != nil {
		return nil, promotionRecord{}, err
	}
	if len(rows) == 0 || !rowVisibleToCompany(rows[0], companyID) {
		return nil, promotionRecord{}, apperr.NotFound("Promotion", promotionID)
	}
	rec, err := promotionRecordFromRow(rows[0])
	if err != nil {
		return nil, promotionRecord{}, fmt.Errorf("map promotion %s: %w", promotionID, err)
	}
	return rows[0], rec, nil
}

// salePromotionClaimIDs returns the promotions saleID already holds a use of.
func salePromotionClaimIDs(ctx context.Context, repo plugincaps.CRUDPort, tenantID, saleID string) (map[string]bool, error) {
	out := map[string]bool{}
	if saleID == "" || repo == nil {
		return out, nil
	}
	filters := map[string]any{"sale_id": saleID, "released": false}
	if tenantID != "" {
		filters["tenant_id"] = tenantID
	}
	rows, _, err := repo.List(ctx, salePromotionClaimEntity, filters, 200, 0)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if pid := conv.AsString(row["promotion_id"]); pid != "" {
			out[pid] = true
		}
	}
	return out, nil
}

// appliedPromotionEntry is one client-claimed promotion on a sale payload. The
// coupon_code is required for coupon-gated promotions.
type appliedPromotionEntry struct {
	PromotionID string `json:"promotion_id"`
	CouponCode  string `json:"coupon_code,omitempty"`
}

// appliedPromotionEntries parses applied_promotions, dropping blank and
// duplicate promotion ids. A non-array payload yields no entries.
func appliedPromotionEntries(appliedPromos []byte) []appliedPromotionEntry {
	if len(appliedPromos) == 0 || string(appliedPromos) == "null" {
		return nil
	}
	var raw []appliedPromotionEntry
	if err := json.Unmarshal(appliedPromos, &raw); err != nil {
		return nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]appliedPromotionEntry, 0, len(raw))
	for _, e := range raw {
		e.PromotionID = strings.TrimSpace(e.PromotionID)
		e.CouponCode = strings.TrimSpace(e.CouponCode)
		if e.PromotionID == "" {
			continue
		}
		if _, dup := seen[e.PromotionID]; dup {
			continue
		}
		seen[e.PromotionID] = struct{}{}
		out = append(out, e)
	}
	return out
}
