package service

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var (
	couponDiscountTypes = []string{"percentage", "fixed_amount"}
	couponStatuses      = []string{"active", "inactive"}
)

// newCouponService is the generic CRUD service for coupons: creates are
// validated as complete records, an update against the stored row it patches.
func newCouponService(deps pluginkit.ServiceDeps, repo plugincaps.CRUDPort) *crud.BaseService[types.Coupon] {
	cfg := crud.EntityConfigFor("Coupon", "sales")
	cfg.NormalizeCreate = NormalizeCouponCreate
	cfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		if err := NormalizeCouponUpdate(ctx, data); err != nil {
			return err
		}
		stored, err := repo.Get(ctx, "Coupon", id)
		if err != nil {
			return err
		}
		if stored == nil {
			return apperr.NotFound("Coupon", id)
		}
		merged := maps.Clone(stored)
		maps.Copy(merged, data)
		return validateCouponRecord(merged)
	}
	return crud.NewBaseServiceFromDeps[types.Coupon](cfg, deps)
}

// NormalizeCouponCreate validates a new coupon.
func NormalizeCouponCreate(_ context.Context, data map[string]any) error {
	if err := normalizeCouponCode(data); err != nil {
		return err
	}
	if _, ok := data["status"]; !ok {
		data["status"] = "active"
	}
	if err := normalizeCouponFields(data); err != nil {
		return err
	}
	return validateCouponRecord(data)
}

// NormalizeCouponUpdate normalizes the fields present in a partial update.
func NormalizeCouponUpdate(_ context.Context, data map[string]any) error {
	if _, ok := data["code"]; ok {
		if err := normalizeCouponCode(data); err != nil {
			return err
		}
	}
	return normalizeCouponFields(data)
}

// normalizeCouponCode stores a code trimmed and upper-cased: a code is typed
// at the till in any case, so "save10" and "SAVE10" are one coupon.
func normalizeCouponCode(data map[string]any) error {
	code, err := validate.RequireTrimmedString(data, "code", "coupon code is required")
	if err != nil {
		return err
	}
	data["code"] = strings.ToUpper(code)
	return nil
}

// couponLookupCode is the stored form of a code typed at the till.
func couponLookupCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func normalizeCouponFields(data map[string]any) error {
	// Checkout increments current_uses. A generic save cannot set it.
	delete(data, "current_uses")
	for _, field := range []struct {
		key     string
		allowed []string
	}{
		{"discount_type", couponDiscountTypes},
		{"status", couponStatuses},
	} {
		raw, ok := data[field.key]
		if !ok {
			continue
		}
		v := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
		if !slices.Contains(field.allowed, v) {
			return apperr.Validation(field.key + " must be one of: " + strings.Join(field.allowed, ", "))
		}
		data[field.key] = v
	}
	for _, field := range []string{"discount_value", "min_order_amount"} {
		if _, _, err := validate.OptionalNonNegative(data, field); err != nil {
			return err
		}
	}
	for _, field := range []string{"max_uses", "max_uses_per_customer"} {
		v, ok := data[field]
		if !ok || v == nil {
			continue
		}
		n, okNum := conv.AsFloat64(v)
		if !okNum || n < 0 || n != float64(int64(n)) {
			return apperr.Validation(field + " must be a non-negative whole number")
		}
		data[field] = int64(n)
	}
	for _, field := range []string{"valid_from", "valid_to"} {
		raw, ok := data[field]
		if !ok || raw == nil {
			continue
		}
		s := strings.TrimSpace(conv.AsString(raw))
		if s == "" {
			data[field] = nil
			continue
		}
		if _, err := validitywindow.ParseBound(s, time.UTC, false); err != nil {
			return apperr.Validation(field + " must be a date")
		}
		data[field] = s
	}
	return nil
}

// validateCouponRecord checks the cross-field rules of a complete coupon.
func validateCouponRecord(rec map[string]any) error {
	value := conv.ToFloat64(rec["discount_value"])
	switch strings.TrimSpace(conv.AsString(rec["discount_type"])) {
	case "percentage":
		if value <= 0 || value > 100 {
			return apperr.Validation("a percentage coupon needs a discount_value above 0 and at most 100")
		}
	case "fixed_amount":
		if value <= 0 {
			return apperr.Validation("a fixed_amount coupon needs a discount_value above 0")
		}
	default:
		return apperr.Validation("discount_type must be one of: " + strings.Join(couponDiscountTypes, ", "))
	}
	from := strings.TrimSpace(conv.AsString(rec["valid_from"]))
	to := strings.TrimSpace(conv.AsString(rec["valid_to"]))
	if from != "" && to != "" {
		start, errStart := validitywindow.ParseBound(from, time.UTC, false)
		end, errEnd := validitywindow.ParseBound(to, time.UTC, true)
		if errStart == nil && errEnd == nil && end.Before(start) {
			return apperr.Validation("valid_to must not be before valid_from")
		}
	}
	return nil
}
