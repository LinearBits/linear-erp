package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var memberStatuses = []string{"pending", "active", "inactive", "suspended"}
var membershipTierStatuses = []string{"active", "inactive"}

var memberRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "customer_id", Message: "customer_id is required"},
}
var membershipTierRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "membership tier name is required"},
}

// NormalizeMemberCreate validates and normalizes Member payloads.
func NormalizeMemberCreate(ctx context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, memberRequiredStrings, false); err != nil {
		return err
	}

	if err := entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: memberStatuses, Default: "active", Message: "invalid membership status"}, false); err != nil {
		return err
	}
	if !strings.EqualFold(conv.AsString(data["status"]), "active") {
		return apperr.Validation("a member must be created as active")
	}

	if val, ok := data["membership_tier_id"]; ok {
		if tierID := strings.TrimSpace(conv.AsString(val)); tierID == "" {
			data["membership_tier_id"] = nil
		} else {
			data["membership_tier_id"] = tierID
		}
	}

	entityplugin.NormalizeNullableString(data, "member_number")

	if val, ok := data["joined_at"]; ok {
		if joinedAt := strings.TrimSpace(conv.AsString(val)); joinedAt == "" {
			data["joined_at"] = nil
		} else {
			data["joined_at"] = joinedAt
		}
	}

	if val, ok := data["expires_at"]; ok {
		if expiresAt := strings.TrimSpace(conv.AsString(val)); expiresAt == "" {
			data["expires_at"] = nil
		} else {
			data["expires_at"] = expiresAt
		}
	}

	if email := strings.TrimSpace(conv.AsString(data["email"])); email != "" {
		data["email"] = strings.ToLower(email)
	}

	if phone := strings.TrimSpace(conv.AsString(data["phone"])); phone != "" {
		data["phone"] = phone
	}

	if name := strings.TrimSpace(conv.AsString(data["name"])); name != "" {
		data["name"] = name
	}

	return CheckMemberDates(ctx, data)
}

// CheckMemberDates refuses an expiry before the join date (the database's
// members_customer_lifecycle_chk). An update runs it on the stored member
// merged with the patch, which may carry one of the two dates.
func CheckMemberDates(_ context.Context, data map[string]any) error {
	joinedRaw := strings.TrimSpace(conv.AsString(data["joined_at"]))
	expiresRaw := strings.TrimSpace(conv.AsString(data["expires_at"]))
	// The database reads a value without an offset in its session time zone:
	// the offset a stored value comes back with.
	zone := time.UTC
	for _, raw := range []string{joinedRaw, expiresRaw} {
		if stored, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			zone = stored.Location()
		}
	}
	joined, hasJoined := memberInstant(joinedRaw, zone)
	expires, hasExpiry := memberInstant(expiresRaw, zone)
	if hasJoined && hasExpiry && expires.Before(joined) {
		return apperr.Validation("expires_at must be on or after joined_at")
	}
	return nil
}

// memberInstant reads a timestamp as a form sends it or the database returns
// it; anything else is left for the database to judge.
func memberInstant(raw string, zone *time.Location) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04", time.DateOnly} {
		if t, err := time.ParseInLocation(layout, raw, zone); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func NormalizeMemberUpdate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, memberRequiredStrings, true); err != nil {
		return err
	}
	if err := entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: memberStatuses, Default: "", Message: "invalid membership status"}, true); err != nil {
		return err
	}
	entityplugin.NormalizeNullableString(data, "membership_tier_id")
	entityplugin.NormalizeNullableString(data, "joined_at")
	entityplugin.NormalizeNullableString(data, "expires_at")
	entityplugin.NormalizeNullableString(data, "member_number")
	entityplugin.NormalizeNullableStringCase(data, "email", true)
	entityplugin.NormalizeNullableString(data, "phone")
	entityplugin.NormalizeNullableString(data, "name")
	return nil
}

// NormalizeMembershipTierCreate validates and normalizes MembershipTier payloads.
func NormalizeMembershipTierCreate(ctx context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, membershipTierRequiredStrings, false); err != nil {
		return err
	}

	if tierCode := strings.TrimSpace(conv.AsString(data["tier_code"])); tierCode != "" {
		data["tier_code"] = tierCode
	}

	if val, ok := data["points_required"]; ok && val != nil {
		fVal, okFloat := conv.AsFloat64(val)
		if !okFloat {
			return apperr.Validation("points_required must be a valid number")
		}
		if fVal < 0 {
			return apperr.Validation("points_required cannot be negative")
		}
		data["points_required"] = fVal
	}

	if val, ok := data["discount_percent"]; ok && val != nil {
		fVal, okFloat := conv.AsFloat64(val)
		if !okFloat {
			return apperr.Validation("discount_percent must be a valid number")
		}
		if fVal < 0 || fVal > 100 {
			return apperr.Validation("discount_percent must be between 0 and 100")
		}
		data["discount_percent"] = fVal
	}

	if desc := strings.TrimSpace(conv.AsString(data["description"])); desc != "" {
		data["description"] = desc
	}
	if err := normalizeTierTerms(data); err != nil {
		return err
	}
	if err := CheckTierTerms(ctx, data); err != nil {
		return err
	}

	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: membershipTierStatuses, Default: "active", Message: "invalid membership status"}, false)
}

func NormalizeMembershipTierUpdate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, membershipTierRequiredStrings, true); err != nil {
		return err
	}
	entityplugin.NormalizeNullableString(data, "tier_code")
	if err := entityplugin.NormalizeNonNegativeFloat(data, "points_required"); err != nil {
		return err
	}
	if val, ok := data["discount_percent"]; ok && val != nil {
		fVal, okFloat := conv.AsFloat64(val)
		if !okFloat {
			return apperr.Validation("discount_percent must be a valid number")
		}
		if fVal < 0 || fVal > 100 {
			return apperr.Validation("discount_percent must be between 0 and 100")
		}
		data["discount_percent"] = fVal
	}
	entityplugin.NormalizeNullableString(data, "description")
	if err := normalizeTierTerms(data); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: membershipTierStatuses, Default: "", Message: "invalid membership status"}, true)
}

// maxPeriodMonths is ten years.
const maxPeriodMonths = 120

// normalizeTierTerms reads what a tier costs and how long one payment lasts;
// blank is neither.
func normalizeTierTerms(data map[string]any) error {
	entityplugin.NormalizeNullableString(data, "product_id")
	for _, field := range []string{"price", "period_months"} {
		if val, ok := data[field]; ok && entityplugin.IsBlank(val) {
			data[field] = nil
		}
	}
	if val := data["price"]; val != nil {
		price, ok := conv.AsFloat64(val)
		if !ok || price < 0 {
			return apperr.Validation("the price must be zero or more")
		}
		data["price"] = price
	}
	if val := data["period_months"]; val != nil {
		months, ok := conv.AsFloat64(val)
		if !ok || months != float64(int(months)) || months < 1 || months > maxPeriodMonths {
			return apperr.Validation(fmt.Sprintf("a period is 1 to %d whole months", maxPeriodMonths))
		}
		data["period_months"] = int(months)
	}
	return nil
}

// CheckTierTerms refuses a price without a period: nobody would know what it
// pays for. An update runs it on the stored tier merged with the patch.
func CheckTierTerms(_ context.Context, data map[string]any) error {
	if conv.ToFloat64(data["price"]) > 0 && conv.ToFloat64(data["period_months"]) <= 0 {
		return apperr.Validation("say how many months the price pays for")
	}
	return nil
}
