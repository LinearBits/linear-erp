package loyaltyprogram

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// DefaultRedemptionRate is the value per point a new program gets when its
// save leaves the rate blank.
const DefaultRedemptionRate = 0.01

// RedemptionRate is the value of one redeemed point: the company's
// active program rate, else a tenant-wide program's. It is 0 — points cannot
// be redeemed — when no active program gives points a value: a program
// switched off, or set to 0 per point, stops redemptions. It matches the
// rate checkout uses to value redeemed points.
func RedemptionRate(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID string) (float64, error) {
	programs, err := activeLoyaltyPrograms(ctx, repo, tenantID, companyID)
	if err != nil {
		return 0, err
	}
	if rate := oldestPositiveRedemptionRate(programs, companyID); rate > 0 {
		return rate, nil
	}
	programs, err = activeLoyaltyPrograms(ctx, repo, tenantID, "")
	if err != nil {
		return 0, err
	}
	return oldestPositiveRedemptionRate(programs, ""), nil
}

func oldestPositiveRedemptionRate(programs []map[string]any, companyID string) float64 {
	var best map[string]any
	var bestRate float64
	for _, program := range programs {
		if strings.TrimSpace(conv.AsString(program["company_id"])) != companyID {
			continue
		}
		rate := conv.ToFloat64(program["redemption_rate"])
		if rate <= 0 {
			continue
		}
		if best == nil || programCreatedBefore(program, best) {
			best, bestRate = program, rate
		}
	}
	return bestRate
}

func activeLoyaltyPrograms(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID string) ([]map[string]any, error) {
	filters := map[string]any{
		"tenant_id": tenantID,
		"status":    "active",
	}
	if companyID != "" {
		filters["company_id"] = companyID
	}
	return pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		page, _, err := repo.List(ctx, "LoyaltyProgram", pagination.SkipTotal(filters), limit, offset)
		return page, err
	})
}

func programCreatedBefore(a, b map[string]any) bool {
	ta, tb := conv.AsString(a["created_at"]), conv.AsString(b["created_at"])
	if ta != tb {
		return ta < tb
	}
	return conv.AsString(a["id"]) < conv.AsString(b["id"])
}
