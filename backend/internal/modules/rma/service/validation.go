package service

import (
	"context"
	"strings"

	rmatypes "github.com/LinearBits/linear-erp/internal/modules/rma/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var rmaRequestStatusRule = entityplugin.StatusRule{
	Allowed: rmatypes.Statuses,
	Message: "invalid RMA request status",
}

var rmaRequestRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "reason", Message: "RMA reason is required"},
}
var rmaItemRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "rma_request_id", Message: "rma_request_id is required"},
}
var rmaItemProductStrings = []entityplugin.TrimmedStringRule{
	{Field: "product_id", Message: "choose the product being returned"},
}

var allowedRmaItemConditions = map[string]struct{}{
	"new":       {},
	"opened":    {},
	"damaged":   {},
	"defective": {},
}

var allowedRmaItemDispositions = map[string]struct{}{
	"restock":          {},
	"refurbish":        {},
	"scrap":            {},
	"return_to_vendor": {},
}

// NormalizeRmaRequestCreate validates RMA request payloads.
func NormalizeRmaRequestCreate(_ context.Context, data map[string]any) error {
	return normalizeRmaRequest(data, false)
}

func NormalizeRmaRequestUpdate(_ context.Context, data map[string]any) error {
	return normalizeRmaRequest(data, true)
}

func normalizeRmaRequest(data map[string]any, isUpdate bool) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, rmaRequestRequiredStrings, isUpdate); err != nil {
		return err
	}
	if !isUpdate {
		if err := requireDraftOnCreate(data); err != nil {
			return err
		}
	}
	rule := rmaRequestStatusRule
	if !isUpdate {
		rule.Default = "draft"
	}
	// A lifecycle persist includes the new status. Generic writes have already
	// had status stripped, so accepting a known status here does not open a bypass.
	return entityplugin.NormalizeStatusRule(data, rule, isUpdate)
}

// requireDraftOnCreate rejects a request opened already submitted, approved or rejected.
func requireDraftOnCreate(data map[string]any) error {
	rawStatus, ok := data["status"]
	if !ok || rawStatus == nil {
		return nil
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(rawStatus)))
	if status != "" && status != "draft" {
		return apperr.Validation("RMA request status must be draft on create; use submit, approve and reject to advance")
	}
	return nil
}

// NormalizeRmaItemCreate validates line items belong to a request.
func NormalizeRmaItemCreate(_ context.Context, data map[string]any) error {
	return normalizeRmaItem(data, false)
}

func NormalizeRmaItemUpdate(_ context.Context, data map[string]any) error {
	return normalizeRmaItem(data, true)
}

func normalizeRmaItem(data map[string]any, isUpdate bool) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, rmaItemRequiredStrings, isUpdate); err != nil {
		return err
	}
	if val, ok := data["quantity"]; ok || !isUpdate {
		qty, valid := conv.AsFloat64(val)
		if !valid || qty <= 0 {
			return apperr.Validation("quantity must be greater than zero")
		}
		if !validate.NumericFitsScale(qty, 10, 4) {
			return apperr.Validation("RMA quantity must fit the supported range with at most four decimal places")
		}
		data["quantity"] = money.Round(qty, money.MaxDecimals)
	}
	if err := entityplugin.RequireTrimmedStrings(data, rmaItemProductStrings, isUpdate); err != nil {
		return err
	}
	// The line value is derived, never taken from the client.
	if err := entityplugin.NormalizeNonNegativeFloat(data, "unit_price"); err != nil {
		return err
	}
	_, hasPrice := data["unit_price"]
	_, hasQty := data["quantity"]
	if !isUpdate || hasPrice || hasQty {
		if isUpdate && hasPrice != hasQty {
			return apperr.Validation("quantity and unit_price change together")
		}
		qty, _ := conv.AsFloat64(data["quantity"])
		price := conv.ToFloat64(data["unit_price"])
		if !validate.NumericFitsScale(price, 10, 4) {
			return apperr.Validation("RMA unit price must fit the supported range with at most four decimal places")
		}
		lineTotal := money.Round(qty*price, money.MaxDecimals)
		if !validate.NumericFitsScale(lineTotal, 10, 4) {
			return apperr.Validation("RMA line total exceeds the supported range")
		}
		data["line_total"] = lineTotal
	} else {
		delete(data, "line_total")
	}
	itemRule := rmaRequestStatusRule
	itemRule.Default = "draft"
	itemRule.Message = "invalid RMA item status"
	if err := entityplugin.NormalizeStatusRule(data, itemRule, isUpdate); err != nil {
		return err
	}
	if err := normalizeRmaItemCondition(data); err != nil {
		return err
	}
	return normalizeRmaItemDisposition(data)
}

func normalizeRmaItemCondition(data map[string]any) error {
	val, ok := data["condition"]
	if !ok {
		return nil
	}
	condition := strings.ToLower(strings.TrimSpace(conv.AsString(val)))
	if condition == "" {
		data["condition"] = nil
		return nil
	}
	if _, ok := allowedRmaItemConditions[condition]; !ok {
		return apperr.Validation("invalid RMA item condition")
	}
	data["condition"] = condition
	return nil
}

func normalizeRmaItemDisposition(data map[string]any) error {
	val, ok := data["disposition"]
	if !ok {
		return nil
	}
	disposition := strings.ToLower(strings.TrimSpace(conv.AsString(val)))
	if disposition == "" {
		data["disposition"] = nil
		return nil
	}
	if _, ok := allowedRmaItemDispositions[disposition]; !ok {
		return apperr.Validation("invalid RMA item disposition")
	}
	data["disposition"] = disposition
	return nil
}
