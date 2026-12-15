package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var warehouseRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "name is required"},
	{Field: "code", Message: "code is required"},
}

// NormalizeWarehouseCreate validates warehouse records on create.
func NormalizeWarehouseCreate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("warehouse data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, warehouseRequiredStrings, false); err != nil {
		return err
	}
	return normalizeWarehouseFlags(data, true)
}

// NormalizeWarehouseUpdate validates partial warehouse updates.
func NormalizeWarehouseUpdate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("warehouse data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, warehouseRequiredStrings, true); err != nil {
		return err
	}
	return normalizeWarehouseFlags(data, false)
}

// A warehouse is a place. On-hand quantity lives on stock levels.
var warehouseStockFields = []string{
	"status", "quantity", "quantity_on_hand", "quantity_available", "quantity_reserved",
}

func normalizeWarehouseFlags(data map[string]any, create bool) error {
	for _, f := range warehouseStockFields {
		if _, ok := data[f]; ok {
			return apperr.Validation("a warehouse does not store " + f + "; stock stays on stock levels")
		}
	}
	raw, ok := data["is_active"]
	if !ok {
		if create {
			data["is_active"] = true
		}
		return nil
	}
	active, ok := raw.(bool)
	if !ok {
		return apperr.Validation("is_active must be true or false")
	}
	data["is_active"] = active
	return nil
}
