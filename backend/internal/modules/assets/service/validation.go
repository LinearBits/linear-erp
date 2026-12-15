package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

var assetCategoryStatuses = []string{"active", "inactive", "archived"}

var assetNameRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "name is required"},
}

// NormalizeAssetCategoryCreate validates a new asset category.
func NormalizeAssetCategoryCreate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, assetNameRequiredStrings, false); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: assetCategoryStatuses, Default: "active", Message: "invalid asset category status"}, false)
}

func NormalizeAssetCategoryUpdate(_ context.Context, data map[string]any) error {
	if err := entityplugin.RequireTrimmedStrings(data, assetNameRequiredStrings, true); err != nil {
		return err
	}
	return entityplugin.NormalizeStatusRule(data, entityplugin.StatusRule{Allowed: assetCategoryStatuses, Default: "", Message: "invalid asset category status"}, true)
}
