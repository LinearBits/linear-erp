package service

import (
	"context"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var assetCategoryStatuses = []string{"active", "inactive", "archived"}

var assetCategoryDepreciationMethods = []string{"straight_line", "declining_balance", "none"}

var assetNameRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "name is required"},
}

// NormalizeAssetCategoryCreate validates a new asset category.
func NormalizeAssetCategoryCreate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, assetNameRequiredStrings, false); err != nil {
		return err
	}
	if err := normalizeAssetCategoryFields(data); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: assetCategoryStatuses, Default: "active", Message: "invalid asset category status"}, false)
}

func NormalizeAssetCategoryUpdate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, assetNameRequiredStrings, true); err != nil {
		return err
	}
	if err := normalizeAssetCategoryFields(data); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: assetCategoryStatuses, Default: "", Message: "invalid asset category status"}, true)
}

func normalizeAssetCategoryFields(data map[string]any) error {
	if raw, ok := data["category_code"]; ok && raw != nil {
		code := strings.TrimSpace(conv.AsString(raw))
		if code == "" {
			return apperr.Validation("category_code cannot be blank")
		}
		data["category_code"] = code
	}
	if raw, ok := data["depreciation_method"]; ok && raw != nil {
		method := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
		if !slices.Contains(assetCategoryDepreciationMethods, method) {
			return apperr.Validation("invalid depreciation_method")
		}
		data["depreciation_method"] = method
	}
	if raw, ok := data["useful_life_months"]; ok && raw != nil {
		months, valid := conv.AsWholeInt64(raw)
		if !valid || months < 1 {
			return apperr.Validation("useful_life_months must be at least 1")
		}
		data["useful_life_months"] = months
	}
	return nil
}
