package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var budgetLineStatuses = []string{"draft", "approved", "locked"}

// A budget line is an amount for one account over one period, in a budget.
var budgetLineRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "name is required"},
	{Field: "budget_id", Message: "budget is required"},
	{Field: "account_id", Message: "account is required"},
	{Field: "period_start", Message: "period start is required"},
	{Field: "period_end", Message: "period end is required"},
}

// NormalizeBudgetLineCreate validates and normalizes a new budget line. A
// line starts as a draft; approveBudgetLine and lockBudgetLine move it on.
func NormalizeBudgetLineCreate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, budgetLineRequiredStrings, false); err != nil {
		return err
	}
	if _, ok := data["amount"]; !ok {
		return apperr.Validation("amount is required")
	}
	if err := normalizeBudgetLineAmount(data); err != nil {
		return err
	}
	// A missing currency is filled with the company base currency by the
	// database (budget lines are kept in base currency).
	if err := entityplugin.NormalizeCurrency(data, false); err != nil {
		return err
	}
	if status := strings.ToLower(strings.TrimSpace(conv.AsString(data["status"]))); status != "" && status != "draft" {
		return apperr.Validation("a budget line starts as a draft")
	}
	data["status"] = "draft"
	return entityplugin.NormalizeDatePeriod(data, "period_start", "period_end")
}

// NormalizeBudgetLineUpdate validates the fields a budget line update sets.
func NormalizeBudgetLineUpdate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, budgetLineRequiredStrings, true); err != nil {
		return err
	}
	if _, ok := data["amount"]; ok {
		if err := normalizeBudgetLineAmount(data); err != nil {
			return err
		}
	}
	if err := entityplugin.NormalizeCurrency(data, false); err != nil {
		return err
	}
	if err := entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: budgetLineStatuses, Message: "invalid status"}, true); err != nil {
		return err
	}
	return entityplugin.NormalizeDatePeriod(data, "period_start", "period_end")
}

func normalizeBudgetLineAmount(data map[string]any) error {
	val, ok := conv.AsFloat64(data["amount"])
	if !ok {
		return apperr.Validation("amount must be a number")
	}
	if val < 0 {
		return apperr.Validation("amount cannot be negative")
	}
	data["amount"] = val
	return nil
}
