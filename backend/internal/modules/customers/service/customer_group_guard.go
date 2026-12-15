package service

import (
	"context"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// customerGroup is a pricing segment. It is active through is_active, and
// status stays active or inactive with that flag.
type customerGroup struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	IsActive bool   `json:"is_active"`
}

func newCustomerGroupService(deps pluginkit.ServiceDeps) *crud.BaseService[customerGroup] {
	cfg := crud.EntityConfigFor("CustomerGroup", "customers")
	cfg.NormalizeCreate = normalizeCustomerGroupCreate
	cfg.NormalizeUpdate = normalizeCustomerGroupUpdate
	return crud.NewBaseServiceFromDeps[customerGroup](cfg, deps)
}

func normalizeCustomerGroupCreate(_ context.Context, data map[string]any) error {
	return prepareCustomerGroup(data, false)
}

func normalizeCustomerGroupUpdate(_ context.Context, _ string, data map[string]any) error {
	return prepareCustomerGroup(data, true)
}

func prepareCustomerGroup(data map[string]any, update bool) error {
	if data == nil {
		return apperr.Validation("customer group data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, []entityplugin.TrimmedStringRule{
		{Field: "name", Message: "name is required"},
	}, update); err != nil {
		return err
	}
	if err := syncCustomerGroupActive(data, !update); err != nil {
		return err
	}
	return normalizeCustomerGroupDiscount(data, !update)
}

func syncCustomerGroupActive(data map[string]any, create bool) error {
	status := ""
	if raw, ok := data["status"]; ok && raw != nil {
		status = strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
		if status != "" && status != "active" && status != "inactive" {
			return apperr.Validation("a customer group is active or inactive; use is_active")
		}
	}
	var active *bool
	if raw, ok := data["is_active"]; ok {
		flag, isBool := raw.(bool)
		if !isBool {
			return apperr.Validation("is_active must be true or false")
		}
		active = &flag
	}
	if active != nil && status != "" {
		want := "inactive"
		if *active {
			want = "active"
		}
		if status != want {
			return apperr.Validation("status must match is_active")
		}
	}
	if active == nil && status != "" {
		flag := status == "active"
		active = &flag
	}
	if active == nil {
		if !create {
			return nil
		}
		flag := true
		active = &flag
	}
	data["is_active"] = *active
	if *active {
		data["status"] = "active"
	} else {
		data["status"] = "inactive"
	}
	return nil
}

func normalizeCustomerGroupDiscount(data map[string]any, create bool) error {
	raw, ok := data["discount_percentage"]
	if !ok || raw == nil {
		if create {
			data["discount_percentage"] = 0.0
		}
		return nil
	}
	discount, ok := groupDiscount(raw)
	if !ok || discount < 0 || discount > 100 || math.IsNaN(discount) || math.IsInf(discount, 0) {
		return apperr.Validation("discount_percentage must be from 0 to 100")
	}
	data["discount_percentage"] = discount
	return nil
}

func groupDiscount(raw any) (float64, bool) {
	switch n := raw.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}
