package service

import (
	"context"
	"fmt"
	"maps"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var (
	priceListStatuses  = []string{"active", "inactive"}
	priceListApprovals = []string{"draft", "approved"}
)

// newPriceListService validates price lists before a generic save. Pricing
// uses only an active, approved list.
func newPriceListService(deps pluginkit.ServiceDeps, repo plugincaps.CRUDPort) *crud.BaseService[types.PriceList] {
	cfg := crud.EntityConfigFor("PriceList", "sales")
	cfg.NormalizeCreate = func(ctx context.Context, data map[string]any) error {
		if err := NormalizePriceListCreate(ctx, data); err != nil {
			return err
		}
		return validatePriceListRecord(ctx, repo, data)
	}
	// An update is checked against the stored row it patches: the dates and
	// the items are judged together, whichever of them the save sends.
	cfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		if err := NormalizePriceListUpdate(ctx, data); err != nil {
			return err
		}
		stored, err := repo.Get(ctx, "PriceList", id)
		if err != nil {
			return err
		}
		if stored == nil {
			return apperr.NotFound("PriceList", id)
		}
		merged := maps.Clone(stored)
		maps.Copy(merged, data)
		_, sentItems := data["items"]
		_, sentPayload := data["raw_payload"]
		if !sentItems && !sentPayload {
			// The stored items are judged only when this save changes them:
			// a list saved before these checks can still be renamed or
			// switched off.
			delete(merged, "items")
			delete(merged, "raw_payload")
		}
		return validatePriceListRecord(ctx, repo, merged)
	}
	return crud.NewBaseServiceFromDeps[types.PriceList](cfg, deps)
}

// validatePriceListRecord refuses a price list pricing would silently
// misread: an item without a product or with a price that is not above zero
// (it was skipped, so the product kept its catalog price), the same product
// twice (the first row won), a quantity tier without a quantity or a price, a
// window that ends before it starts (the list never applied) and a currency
// other than the company's (prices are not converted).
func validatePriceListRecord(ctx context.Context, repo plugincaps.CRUDPort, row map[string]any) error {
	from, to := conv.ToTime(row["effective_from"]), conv.ToTime(row["effective_to"])
	if !from.IsZero() && !to.IsZero() && to.Before(from) {
		return apperr.Validation("the price list ends before it starts").WithDetails(map[string]any{"field": "effective_to"})
	}
	if currency := strings.ToUpper(strings.TrimSpace(conv.AsString(row["currency"]))); currency != "" && repo != nil {
		companyID := strings.TrimSpace(conv.AsString(row["company_id"]))
		if companyID == "" {
			companyID = tenant.FromContext(ctx).CompanyID
		}
		if companyID != "" {
			base, err := plugincaps.CompanyCurrency(ctx, repo, companyID)
			if err != nil {
				return err
			}
			if base = strings.ToUpper(strings.TrimSpace(base)); base != "" && base != currency {
				return apperr.Validation(fmt.Sprintf(
					"a price list is in the company currency (%s): prices in %s would be charged as %s", base, currency, base,
				)).WithDetails(map[string]any{"field": "currency"})
			}
		}
	}
	seen := map[string]bool{}
	for i, item := range priceListLineItems(row) {
		line := i + 1
		productID := strings.TrimSpace(conv.AsString(item["product_id"]))
		if productID == "" {
			return apperr.Validation(fmt.Sprintf("price list item %d has no product", line))
		}
		key := productID + "|" + strings.TrimSpace(conv.AsString(item["variant_id"]))
		if seen[key] {
			return apperr.Validation(fmt.Sprintf("price list item %d repeats a product already on the list; keep one row per product", line))
		}
		seen[key] = true
		// Read as pricing reads them (conv.ToFloat64).
		if price := conv.ToFloat64(item["price"]); !(price > 0) || math.IsInf(price, 0) {
			return apperr.Validation(fmt.Sprintf("price list item %d needs a price above zero", line))
		}
		if qty := conv.ToFloat64(item["min_quantity"]); qty < 0 || math.IsInf(qty, 0) {
			return apperr.Validation(fmt.Sprintf("price list item %d has an invalid minimum quantity", line))
		}
		for _, tier := range mapSliceFromAny(item["tiers"]) {
			qty, price := conv.ToFloat64(tier["min_quantity"]), conv.ToFloat64(tier["price"])
			if !(qty > 0) || !(price > 0) || math.IsInf(qty, 0) || math.IsInf(price, 0) {
				return apperr.Validation(fmt.Sprintf("price list item %d has a quantity tier without a quantity or a price above zero", line))
			}
		}
	}
	return nil
}

// NormalizePriceListCreate validates a new price list. A blank status becomes
// active, and is_active follows it. Approval defaults to approved.
func NormalizePriceListCreate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, []entityplugin.TrimmedStringRule{
		{Field: "name", Message: "price list name is required"},
	}, false); err != nil {
		return err
	}
	return normalizePriceListStatus(data, false)
}

// NormalizePriceListUpdate validates a partial price list save.
func NormalizePriceListUpdate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if _, ok := data["name"]; ok {
		if err := entityplugin.RequireTrimmedStrings(data, []entityplugin.TrimmedStringRule{
			{Field: "name", Message: "price list name is required"},
		}, true); err != nil {
			return err
		}
	}
	return normalizePriceListStatus(data, true)
}

func normalizePriceListStatus(data map[string]any, isUpdate bool) error {
	applyPriceListActiveFlag(data)
	if err := entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{
		Allowed: priceListStatuses,
		Default: "active",
		Message: "invalid price list status",
	}, isUpdate); err != nil {
		return err
	}
	if status, ok := data["status"]; ok {
		data["is_active"] = strings.EqualFold(strings.TrimSpace(conv.AsString(status)), "active")
	} else if !isUpdate {
		data["status"] = "active"
		data["is_active"] = true
	}
	return normalizePriceListApproval(data, isUpdate)
}

// The Active checkbox is the form's control. When it is sent, status follows it.
func applyPriceListActiveFlag(data map[string]any) {
	raw, ok := data["is_active"]
	if !ok {
		return
	}
	if conv.ToBool(raw) {
		data["status"] = "active"
		return
	}
	data["status"] = "inactive"
}

func normalizePriceListApproval(data map[string]any, isUpdate bool) error {
	raw, ok := data["approval_status"]
	if !ok || raw == nil || strings.TrimSpace(conv.AsString(raw)) == "" {
		if !isUpdate {
			data["approval_status"] = "approved"
		}
		return nil
	}
	approval := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
	switch approval {
	case "draft", "approved":
		data["approval_status"] = approval
		return nil
	default:
		return apperr.Validation("approval_status must be one of: " + strings.Join(priceListApprovals, ", "))
	}
}
