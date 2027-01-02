package service

import (
	"context"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var loyaltyAccountStatuses = []string{"active", "inactive", "suspended"}
var loyaltyRewardStatuses = []string{"available", "redeemed", "expired", "cancelled"}

// A program is a catalog row. Earn and redeem use only an active one.
// Retiring a program uses the archive flag, not a status.
var loyaltyProgramStatuses = []string{"draft", "active", "inactive"}

var loyaltyProgramRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "program name is required"},
}

var loyaltyAccountRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "customer_id", Message: "customer_id is required"},
}
var loyaltyRewardRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "reward name is required"},
}

// NormalizeLoyaltyAccountCreate validates and normalizes fields for LoyaltyAccount entities.
func NormalizeLoyaltyAccountCreate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, loyaltyAccountRequiredStrings, false); err != nil {
		return err
	}

	// A new account starts empty: points enter only through AwardPoints so
	// every balance has ledger rows behind it.
	for _, field := range loyaltyAccountBalanceFields {
		if val, ok := data[field]; ok && val != nil {
			fVal, okFloat := conv.AsFloat64(val)
			if !okFloat {
				return apperr.Validation(field + " must be a valid number")
			}
			if fVal != 0 {
				return apperr.Validation(field + " must start at 0; award points through the loyalty ledger")
			}
		}
		data[field] = float64(0)
	}

	if err := entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: loyaltyAccountStatuses, Default: "active", Message: "invalid loyalty account status"}, false); err != nil {
		return err
	}

	if val, ok := data["tier"]; ok {
		data["tier"] = strings.TrimSpace(conv.AsString(val))
	}

	if val, ok := data["tier_id"]; ok {
		if tierID := strings.TrimSpace(conv.AsString(val)); tierID == "" {
			data["tier_id"] = nil
		} else {
			data["tier_id"] = tierID
		}
	}

	if val, ok := data["joined_at"]; ok {
		if joinedAt := strings.TrimSpace(conv.AsString(val)); joinedAt == "" {
			data["joined_at"] = nil
		} else {
			data["joined_at"] = joinedAt
		}
	}

	return nil
}

var loyaltyAccountBalanceFields = []string{"total_points", "total_earned", "total_redeemed"}

// NormalizeLoyaltyAccountUpdateAgainstStored drops balance and customer_id
// values that only echo the stored row (edit forms send the whole record) and
// rejects real changes: balances move through the ledger, and re-pointing an
// account would hand its points to another customer.
func NormalizeLoyaltyAccountUpdateAgainstStored(ctx context.Context, data map[string]any, load func(context.Context) (map[string]any, error)) error {
	var stored map[string]any
	for _, field := range append([]string{"customer_id"}, loyaltyAccountBalanceFields...) {
		next, ok := data[field]
		if !ok {
			continue
		}
		if stored == nil {
			row, err := load(ctx)
			if err != nil {
				return err
			}
			if row == nil {
				return apperr.NotFoundMsg("loyalty account not found")
			}
			stored = row
		}
		if sameStoredValue(stored[field], next) {
			delete(data, field)
			continue
		}
		if field == "customer_id" {
			return apperr.Validation("a loyalty account's customer cannot be changed")
		}
		return apperr.Validation("loyalty account balances must be changed via AwardPoints or RedeemPoints")
	}
	return NormalizeLoyaltyAccountUpdate(ctx, data)
}

func sameStoredValue(stored, next any) bool {
	if a, ok := conv.AsFloat64(stored); ok {
		if b, ok := conv.AsFloat64(next); ok {
			return math.Abs(a-b) < 1e-9
		}
	}
	return strings.TrimSpace(conv.AsString(stored)) == strings.TrimSpace(conv.AsString(next))
}

func NormalizeLoyaltyAccountUpdate(_ context.Context, data map[string]any) error {
	for _, field := range []string{"total_points", "total_earned", "total_redeemed"} {
		if _, ok := data[field]; ok {
			return apperr.Validation("loyalty account balances must be changed via AwardPoints or RedeemPoints")
		}
	}
	if err := entityplugin.RequireTrimmedStrings(data, loyaltyAccountRequiredStrings, true); err != nil {
		return err
	}
	if err := entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: loyaltyAccountStatuses, Default: "", Message: "invalid loyalty account status"}, true); err != nil {
		return err
	}
	if val, ok := data["tier"]; ok {
		data["tier"] = strings.TrimSpace(conv.AsString(val))
	}
	entityplugin.NormalizeNullableString(data, "tier_id")
	entityplugin.NormalizeNullableString(data, "joined_at")
	return nil
}

// loyaltyLedgerFixedFields are what a ledger row records; the balance and the
// sale/return reversals are computed from them, so no update may touch them.
var loyaltyLedgerFixedFields = []string{
	"account_id", "customer_id", "transaction_type", "points", "balance_after",
	"reference_type", "reference_id", "transaction_id",
}

// RejectLoyaltyLedgerAmountChange keeps ledger rows append-only for generic
// updates: only status/notes-style fields may change.
func RejectLoyaltyLedgerAmountChange(_ context.Context, data map[string]any) error {
	for _, field := range loyaltyLedgerFixedFields {
		if _, ok := data[field]; ok {
			return apperr.Validation("loyalty ledger " + field + " cannot be changed; post a new ledger entry instead")
		}
	}
	return nil
}

// NormalizeLoyaltyProgramCreate validates a loyalty program. A blank status
// becomes active, and is_active follows that status so a draft or inactive
// program is not treated as live.
func NormalizeLoyaltyProgramCreate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, loyaltyProgramRequiredStrings, false); err != nil {
		return err
	}
	// A program saved without rates earns 1 point per unit spent and redeems
	// 100 points for 1: 1% back, the rate checkout assumes without a program.
	for field, fallback := range map[string]float64{"points_per_unit": 1, "redemption_rate": 0.01} {
		if v, ok := data[field]; !ok || entityplugin.IsBlank(v) {
			data[field] = fallback
		}
	}
	if err := normalizeLoyaltyProgramRates(data); err != nil {
		return err
	}
	if err := entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: loyaltyProgramStatuses, Default: "active", Message: "invalid loyalty program status"}, false); err != nil {
		return err
	}
	syncLoyaltyProgramActive(data)
	return nil
}

// NormalizeLoyaltyProgramUpdate validates a partial program save. Status, when
// sent, must be draft, active, or inactive, and is_active follows it.
func NormalizeLoyaltyProgramUpdate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, loyaltyProgramRequiredStrings, true); err != nil {
		return err
	}
	if err := normalizeLoyaltyProgramRates(data); err != nil {
		return err
	}
	if err := entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: loyaltyProgramStatuses, Default: "", Message: "invalid loyalty program status"}, true); err != nil {
		return err
	}
	syncLoyaltyProgramActive(data)
	return nil
}

func normalizeLoyaltyProgramRates(data map[string]any) error {
	for _, field := range []string{"points_per_unit", "redemption_rate", "welcome_points"} {
		value, present := data[field]
		if !present || value == nil {
			continue
		}
		rate, ok := conv.AsFloat64(value)
		if !ok || math.IsNaN(rate) || math.IsInf(rate, 0) || rate < 0 {
			return apperr.Validation(field + " must be a non-negative finite number")
		}
		data[field] = rate
	}
	return nil
}

func syncLoyaltyProgramActive(data map[string]any) {
	status, ok := data["status"]
	if !ok {
		delete(data, "is_active")
		return
	}
	data["is_active"] = strings.EqualFold(strings.TrimSpace(conv.AsString(status)), "active")
}

// NormalizeLoyaltyRewardCreate validates loyalty reward records.
func NormalizeLoyaltyRewardCreate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, loyaltyRewardRequiredStrings, false); err != nil {
		return err
	}
	if err := normalizeRewardPointsCost(data); err != nil {
		return err
	}
	if err := entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: loyaltyRewardStatuses, Default: "available", Message: "invalid loyalty reward status"}, false); err != nil {
		return err
	}
	if !strings.EqualFold(strings.TrimSpace(conv.AsString(data["status"])), "available") {
		return apperr.Validation("a reward starts available; redeem, expire, or cancel it after that")
	}
	if strings.TrimSpace(conv.AsString(data["redeemed_at"])) != "" {
		return apperr.Validation("redeemed_at is set by redeemReward")
	}
	delete(data, "redeemed_at")
	return nil
}

// NormalizeLoyaltyRewardUpdate validates partial loyalty reward updates.
func NormalizeLoyaltyRewardUpdate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, loyaltyRewardRequiredStrings, true); err != nil {
		return err
	}
	if err := normalizeRewardPointsCost(data); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: loyaltyRewardStatuses, Default: "", Message: "invalid loyalty reward status"}, true)
}

func normalizeRewardPointsCost(data map[string]any) error {
	val, ok := data["points_cost"]
	if !ok || val == nil {
		return nil
	}
	cost, okFloat := conv.AsFloat64(val)
	if !okFloat || math.IsNaN(cost) || math.IsInf(cost, 0) || cost < 0 {
		return apperr.Validation("points_cost must be a non-negative number")
	}
	data["points_cost"] = cost
	return nil
}

// GuardLoyaltyRewardUpdate keeps a generic save from redeeming a reward.
// redeemReward persists through the repository, so this guard does not see
// that write. Expiring or cancelling a catalog reward stays a direct edit.
// An already redeemed reward keeps its redemption details.
func GuardLoyaltyRewardUpdate(ctx context.Context, data map[string]any, stored map[string]any) error {
	if err := NormalizeLoyaltyRewardUpdate(ctx, data); err != nil {
		return err
	}
	if crud.IsLifecyclePersist(ctx) {
		return nil
	}
	if _, hasRedeemedAt := data["redeemed_at"]; hasRedeemedAt && stored != nil &&
		conv.AsString(data["redeemed_at"]) != conv.AsString(stored["redeemed_at"]) {
		return apperr.Validation("redeemed_at is set by redeemReward")
	}
	if _, hasCost := data["points_cost"]; hasCost &&
		strings.EqualFold(conv.AsString(stored["status"]), "redeemed") &&
		conv.ToFloat64(data["points_cost"]) != conv.ToFloat64(stored["points_cost"]) {
		return apperr.Validation("a redeemed reward keeps its points cost")
	}
	next := strings.ToLower(strings.TrimSpace(conv.AsString(data["status"])))
	if next != "redeemed" {
		return nil
	}
	current := ""
	if stored != nil {
		current = strings.ToLower(strings.TrimSpace(conv.AsString(stored["status"])))
	}
	if next == current {
		return nil
	}
	return apperr.Validation("redeem a reward through redeemReward")
}
