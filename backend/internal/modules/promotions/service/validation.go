package service

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/promotions/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var promotionRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "promotion name is required"},
}

var promotionStatusRule = entityplugin.StatusRule{
	Allowed: types.PromotionStatuses,
	Default: types.StatusDraft,
	Message: "invalid promotion status",
}

// NormalizePromotionCreate validates a new promotion as a complete record.
func NormalizePromotionCreate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, promotionRequiredStrings, false); err != nil {
		return err
	}
	if _, ok := data["applies_to"]; !ok {
		data["applies_to"] = types.AppliesToAll
	}
	if err := normalizePromotionFields(data); err != nil {
		return err
	}
	if err := entityplugin.NormalizeStatusRule(data, promotionStatusRule, false); err != nil {
		return err
	}
	if !strings.EqualFold(conv.AsString(data["status"]), types.StatusDraft) {
		return apperr.Validation("a promotion must be created as a draft")
	}
	return validatePromotion(data)
}

// NormalizePromotionUpdate normalizes the fields present in a partial update.
// Cross-field rules are checked against the merged record by the update hook.
func NormalizePromotionUpdate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, promotionRequiredStrings, true); err != nil {
		return err
	}
	if err := normalizePromotionFields(data); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, promotionStatusRule, true)
}

// normalizeCompletePromotion validates a whole stored record (lifecycle
// transitions into active re-check it).
func normalizeCompletePromotion(_ context.Context, data map[string]any) error {
	if err := normalizePromotionFields(data); err != nil {
		return err
	}
	return validatePromotion(data)
}

var (
	// Optional amounts: NULL means none (no minimum order, no discount cap).
	promotionAmountFields = []string{"discount_value", "buy_quantity", "get_quantity", "max_discount_amount", "min_order_amount"}
	promotionCountFields  = []string{"max_uses", "max_uses_per_customer", "priority"}
	promotionIDListFields = []string{"product_ids", "category_ids", "customer_group_ids", "customer_segment_ids"}
)

// normalizePromotionFields canonicalizes and range-checks each present field.
func normalizePromotionFields(data map[string]any) error {
	for _, field := range []struct {
		key     string
		allowed []string
	}{
		{"promotion_type", types.PromotionTypes},
		{"applies_to", types.AppliesToValues},
	} {
		raw, ok := data[field.key]
		if !ok {
			continue
		}
		v := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
		if !slices.Contains(field.allowed, v) {
			return apperr.Validation(fmt.Sprintf("%s must be one of: %s", field.key, strings.Join(field.allowed, ", ")))
		}
		data[field.key] = v
	}
	for _, field := range promotionAmountFields {
		if v, ok := data[field].(string); ok && strings.TrimSpace(v) == "" {
			data[field] = nil
			continue
		}
		if _, _, err := validate.OptionalNonNegative(data, field); err != nil {
			return err
		}
	}
	for _, field := range promotionCountFields {
		v, ok := data[field]
		if !ok || v == nil {
			continue
		}
		n, okNum := conv.AsFloat64(v)
		if !okNum || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > math.MaxInt32 || n != float64(int64(n)) {
			return apperr.Validation(field + " must be a non-negative whole number")
		}
		data[field] = int64(n)
	}
	if maxUses, okAll := conv.AsFloat64(data["max_uses"]); okAll && maxUses > 0 {
		if perCust, okCust := conv.AsFloat64(data["max_uses_per_customer"]); okCust && perCust > maxUses {
			return apperr.Validation("max_uses_per_customer cannot exceed max_uses")
		}
	}
	for _, field := range promotionIDListFields {
		raw, ok := data[field]
		if !ok {
			continue
		}
		ids, err := idList(field, raw)
		if err != nil {
			return err
		}
		data[field] = ids
	}
	if raw, ok := data["tiers"]; ok {
		tiers, err := normalizeTiers(raw)
		if err != nil {
			return err
		}
		data["tiers"] = tiers
	}
	for _, field := range []string{"starts_at", "ends_at"} {
		raw, ok := data[field]
		if !ok || raw == nil {
			continue
		}
		if stored, ok := raw.(time.Time); ok {
			if stored.IsZero() {
				return apperr.Validation(field + " must be a date")
			}
			continue
		}
		s, ok := raw.(string)
		if !ok {
			return apperr.Validation(field + " must be a date")
		}
		s = strings.TrimSpace(s)
		if s == "" {
			data[field] = nil
			continue
		}
		if _, err := validitywindow.ParseBound(s, time.UTC, false); err != nil {
			return apperr.Validation(field + " must be a date")
		}
		data[field] = s
	}
	for _, field := range []string{"coupon_code", "description"} {
		entityplugin.NormalizeNullableString(data, field)
	}
	for _, field := range []string{"stackable", "requires_coupon_code"} {
		if v, ok := data[field]; ok {
			parsed, valid := promotionBool(v)
			if !valid {
				return apperr.Validation(field + " must be a boolean")
			}
			data[field] = parsed
		}
	}
	return nil
}

func promotionBool(raw any) (bool, bool) {
	switch v := raw.(type) {
	case nil:
		return false, true
	case bool:
		return v, true
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true", "1", "yes":
			return true, true
		case "false", "0", "no":
			return false, true
		}
		return false, false
	}
	n, valid := conv.AsFloat64(raw)
	if !valid || (n != 0 && n != 1) {
		return false, false
	}
	return n == 1, true
}

// validatePromotion checks the cross-field rules of a complete record.
func validatePromotion(rec map[string]any) error {
	promotionType := strings.TrimSpace(conv.AsString(rec["promotion_type"]))
	if promotionType == "" {
		return apperr.Validation("promotion_type is required")
	}
	value := conv.ToFloat64(rec["discount_value"])
	switch promotionType {
	case types.TypePercentage:
		if value <= 0 || value > 100 {
			return apperr.Validation("a percentage-off promotion needs a discount above 0 and at most 100")
		}
	case types.TypeFixedAmount:
		if value <= 0 {
			return apperr.Validation("an amount-off promotion needs a discount above 0")
		}
	case types.TypeBuyXGetY:
		for _, field := range []string{"buy_quantity", "get_quantity"} {
			if q := conv.ToFloat64(rec[field]); math.IsNaN(q) || math.IsInf(q, 0) || q < 1 || q > math.MaxInt32 || q != float64(int64(q)) {
				return apperr.Validation(fmt.Sprintf("a buy X, get Y promotion needs a whole %s of at least 1", strings.ReplaceAll(field, "_", " ")))
			}
		}
	case types.TypeTieredDiscount:
		tiers, err := normalizeTiers(rec["tiers"])
		if err != nil {
			return err
		}
		if len(tiers) == 0 {
			return apperr.Validation("a tiered discount promotion needs at least one spend tier")
		}
	}

	switch strings.TrimSpace(conv.AsString(rec["applies_to"])) {
	case types.AppliesToProducts:
		if ids, _ := idList("product_ids", rec["product_ids"]); len(ids) == 0 {
			return apperr.Validation("a promotion that applies to products needs at least one product")
		}
	case types.AppliesToCategories:
		if ids, _ := idList("category_ids", rec["category_ids"]); len(ids) == 0 {
			return apperr.Validation("a promotion that applies to categories needs at least one category")
		}
	}

	if conv.ToBool(rec["requires_coupon_code"]) && strings.TrimSpace(conv.AsString(rec["coupon_code"])) == "" {
		return apperr.Validation("a promotion that requires a coupon code needs the code")
	}

	start, hasStart := promotionBound(rec["starts_at"], false)
	end, hasEnd := promotionBound(rec["ends_at"], true)
	if hasStart && hasEnd && end.Before(start) {
		return apperr.Validation("ends_at must not be before starts_at")
	}
	return nil
}

func promotionBound(raw any, isEnd bool) (time.Time, bool) {
	if stored, ok := raw.(time.Time); ok {
		if stored.IsZero() {
			return time.Time{}, false
		}
		if isEnd {
			return validitywindow.End(stored, time.UTC), true
		}
		return validitywindow.Start(stored, time.UTC), true
	}
	s := strings.TrimSpace(conv.AsString(raw))
	if s == "" {
		return time.Time{}, false
	}
	t, err := validitywindow.ParseBound(s, time.UTC, isEnd)
	return t, err == nil
}

// idList returns the trimmed, de-duplicated ids of a JSON id array.
func idList(field string, raw any) ([]string, error) {
	if raw == nil {
		return []string{}, nil
	}
	var items []any
	switch v := raw.(type) {
	case []string:
		for _, s := range v {
			items = append(items, s)
		}
	case []any:
		items = v
	default:
		return nil, apperr.Validation(field + " must be a list of ids")
	}
	out := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		s, ok := item.(string)
		if !ok {
			return nil, apperr.Validation(field + " must be a list of ids")
		}
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, duplicate := seen[s]; !duplicate {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	return out, nil
}

// normalizeTiers validates tiered_discount tiers: each needs a non-negative
// min_amount and a percentage above 0 and at most 100.
func normalizeTiers(raw any) ([]map[string]any, error) {
	if raw == nil {
		return []map[string]any{}, nil
	}
	var items []any
	switch v := raw.(type) {
	case []any:
		items = v
	case []map[string]any:
		for _, m := range v {
			items = append(items, m)
		}
	default:
		return nil, apperr.Validation("tiers must be a list of {min_amount, percentage}")
	}
	out := make([]map[string]any, 0, len(items))
	seen := make(map[float64]struct{}, len(items))
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, apperr.Validation("tiers must be a list of {min_amount, percentage}")
		}
		minAmount, okMin := conv.AsFloat64(m["min_amount"])
		pct, okPct := conv.AsFloat64(m["percentage"])
		if !okMin || !okPct || minAmount < 0 || pct <= 0 || pct > 100 {
			return nil, apperr.Validation("each tier needs a min_amount of at least 0 and a percentage above 0 and at most 100")
		}
		if _, duplicate := seen[minAmount]; duplicate {
			return nil, apperr.Validation("tiers must have distinct min_amount values")
		}
		seen[minAmount] = struct{}{}
		out = append(out, map[string]any{"min_amount": minAmount, "percentage": pct})
	}
	return out, nil
}
