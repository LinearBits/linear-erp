package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
)

var customerSubscriptionStatuses = []string{"pending", "active", "paused", "overdue", "cancelled"}
var subscriptionPlanStatuses = []string{"draft", "active", "inactive"}

var customerSubscriptionRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "customer_id", Message: "customer_id is required"},
}
var subscriptionPlanRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "name is required"},
}

// NormalizeCustomerSubscriptionCreate validates customer subscription records.
func NormalizeCustomerSubscriptionCreate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, customerSubscriptionRequiredStrings, false); err != nil {
		return err
	}
	if data["amount"] == nil {
		return apperr.Validation("amount is required")
	}
	if err := normalizeSubscriptionAmount(data); err != nil {
		return err
	}
	if err := normalizeBillingCycle(data, true); err != nil {
		return err
	}
	if err := normalizeNextBillingDate(data); err != nil {
		return err
	}
	if err := normalizeSubscriptionCurrency(data, false); err != nil {
		return err
	}
	if err := normalizeSubscriptionInvoicing(data); err != nil {
		return err
	}
	if err := entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: customerSubscriptionStatuses, Default: "pending", Message: "invalid customer subscription status"}, false); err != nil {
		return err
	}
	if !strings.EqualFold(conv.AsString(data["status"]), "pending") {
		return apperr.Validation("a subscription must be created as pending")
	}
	return nil
}

// NormalizeCustomerSubscriptionUpdate validates partial customer subscription updates.
func NormalizeCustomerSubscriptionUpdate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, customerSubscriptionRequiredStrings, true); err != nil {
		return err
	}
	if err := normalizeSubscriptionAmount(data); err != nil {
		return err
	}
	if err := normalizeBillingCycle(data, false); err != nil {
		return err
	}
	if err := normalizeNextBillingDate(data); err != nil {
		return err
	}
	if err := normalizeSubscriptionCurrency(data, true); err != nil {
		return err
	}
	if err := normalizeSubscriptionInvoicing(data); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: customerSubscriptionStatuses, Default: "", Message: "invalid customer subscription status"}, true)
}

// NormalizeSubscriptionPlanCreate validates subscription plan records.
func NormalizeSubscriptionPlanCreate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, subscriptionPlanRequiredStrings, false); err != nil {
		return err
	}
	if err := normalizePlanPrices(data); err != nil {
		return err
	}
	if err := normalizePlanRevenueRecognition(data, false); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: subscriptionPlanStatuses, Default: "draft", Message: "invalid subscription plan status"}, false)
}

// NormalizeSubscriptionPlanUpdate validates partial subscription plan updates.
func NormalizeSubscriptionPlanUpdate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, subscriptionPlanRequiredStrings, true); err != nil {
		return err
	}
	if err := normalizePlanPrices(data); err != nil {
		return err
	}
	if err := normalizePlanRevenueRecognition(data, true); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: subscriptionPlanStatuses, Default: "", Message: "invalid subscription plan status"}, true)
}

// normalizeSubscriptionInvoicing checks how the subscription's invoices fall
// due and whether they are emailed. Blank terms mean due on the day of issue,
// and no choice about email follows the company's setting.
func normalizeSubscriptionInvoicing(data map[string]any) error {
	if raw, given := data["payment_terms"]; given {
		terms := strings.TrimSpace(conv.AsString(raw))
		if terms != "" && !salessettings.IsPaymentTerms(terms) {
			return apperr.Validation("payment terms must be on receipt or a number of days from the list")
		}
		data["payment_terms"] = terms
		if terms == "" {
			data["payment_terms"] = nil
		}
	}
	if raw, given := data["email_invoices"]; given {
		choice := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
		switch choice {
		case "":
			choice = "company"
		case "company", "yes", "no":
		default:
			return apperr.Validation("email_invoices must be company, yes or no")
		}
		data["email_invoices"] = choice
	}
	return nil
}

func normalizePlanPrices(data map[string]any) error {
	if data["currency"] != nil {
		if err := entityplugin.NormalizeCurrency(data, false); err != nil {
			return err
		}
	}
	for _, field := range []string{"price_monthly", "price_yearly"} {
		if data[field] == nil {
			continue
		}
		price, ok := conv.AsFloat64(data[field])
		if !ok || price < 0 || !validate.NumericFitsScale(price, 10, 4) {
			return apperr.Validation(field + " must be a non-negative amount below 10,000,000,000 with at most four decimal places")
		}
		data[field] = price
	}
	return nil
}

// normalizeSubscriptionCurrency checks a typed currency. A new subscription may
// leave it blank to take the company currency; an edit may not clear it.
func normalizeSubscriptionCurrency(data map[string]any, isUpdate bool) error {
	raw, supplied := data["currency"]
	if !supplied {
		return nil
	}
	if str, isString := raw.(string); !isUpdate && (raw == nil || (isString && strings.TrimSpace(str) == "")) {
		delete(data, "currency")
		return nil
	}
	return entityplugin.NormalizeCurrency(data, false)
}

func normalizeSubscriptionAmount(data map[string]any) error {
	val, ok := data["amount"]
	if !ok {
		return nil
	}
	if val == nil {
		return apperr.Validation("amount must be a positive number")
	}
	amount, err := validate.RequirePositiveFloatPresent(data, "amount", "amount must be a positive number")
	if err != nil {
		return err
	}
	if !validate.NumericFitsScale(amount, 10, 4) {
		return apperr.Validation("amount must be less than 10,000,000,000 with at most four decimal places")
	}
	data["amount"] = amount
	return nil
}

func normalizeBillingCycle(data map[string]any, required bool) error {
	val, ok := data["billing_cycle"]
	if !ok {
		if required {
			return apperr.Validation("billing_cycle is required")
		}
		return nil
	}
	if val == nil {
		return apperr.Validation("billing_cycle is required")
	}
	cycle := strings.ToLower(strings.TrimSpace(conv.AsString(val)))
	switch cycle {
	case "monthly", "quarterly", "annually":
		data["billing_cycle"] = cycle
	default:
		return apperr.Validation("invalid billing_cycle")
	}
	return nil
}

// normalizeNextBillingDate accepts an ISO date (or timestamp) for the first
// billing date; blank clears it.
func normalizeNextBillingDate(data map[string]any) error {
	val, ok := data["next_billing_date"]
	if !ok || val == nil {
		return nil
	}
	if str, isString := val.(string); isString && strings.TrimSpace(str) == "" {
		data["next_billing_date"] = nil
		return nil
	}
	d, valid := parseBillingDate(val)
	if !valid {
		return apperr.Validation("next_billing_date must be a date (YYYY-MM-DD)")
	}
	data["next_billing_date"] = d.Format(time.DateOnly)
	return nil
}
