package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/tax/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var taxZoneRequired = []entityplugin.TrimmedStringRule{{Field: "name", Message: "name is required"}}

var taxRuleRequired = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "name is required"},
	{Field: "tax_zone_id", Message: "tax_zone_id is required: a rule applies through its zone"},
}

func normalizeTaxZone(data map[string]any, isUpdate bool) error {
	if err := entityplugin.RequireTrimmedStrings(data, taxZoneRequired, isUpdate); err != nil {
		return err
	}
	if _, ok := data["tax_rate"]; ok {
		return apperr.Validation("a tax zone does not set a rate; add a tax rule")
	}
	if err := normalizeTaxZoneStatus(data, !isUpdate); err != nil {
		return err
	}
	for _, f := range []string{"country_code", "state_code"} {
		if v, ok := data[f]; ok && v != nil {
			data[f] = strings.ToUpper(strings.TrimSpace(conv.AsString(v)))
		}
	}
	return nil
}

func normalizeTaxZoneStatus(data map[string]any, create bool) error {
	raw, ok := data["status"]
	if !ok || strings.TrimSpace(conv.AsString(raw)) == "" {
		if create {
			data["status"] = "active"
		} else if ok {
			delete(data, "status")
		}
		return nil
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
	switch status {
	case "active", "inactive":
		data["status"] = status
		return nil
	default:
		return apperr.Validation("status must be active or inactive")
	}
}

// taxRuleNormalizer validates a TaxRule (TaxRate) write: a named rule with a
// rate between 0 and 100 %, a non-negative priority, attached to a zone the
// caller's company can use.
func taxRuleNormalizer(repo types.Repository, isUpdate bool) func(context.Context, map[string]any) error {
	return func(ctx context.Context, data map[string]any) error {
		if err := entityplugin.RequireTrimmedStrings(data, taxRuleRequired, isUpdate); err != nil {
			return err
		}
		if _, ok := data["status"]; ok {
			return apperr.Validation("a tax rule has no status; use is_active")
		}
		if _, ok := data["amount"]; ok {
			return apperr.Validation("a tax rule sets a rate, not a posted tax amount")
		}
		if err := normalizeTaxRuleActive(data, !isUpdate); err != nil {
			return err
		}
		if v, ok := data["rate"]; ok || !isUpdate {
			rate, okRate := conv.AsFloat64(v)
			if !okRate || rate < 0 || rate > 100 {
				return apperr.Validation("rate must be a percentage between 0 and 100")
			}
			data["rate"] = rate
		}
		if v, ok := data["priority"]; ok && v != nil {
			priority, okInt := conv.AsWholeInt64(v)
			if !okInt || priority < 0 {
				return apperr.Validation("priority must be a whole number of at least 0")
			}
			data["priority"] = priority
		}
		zoneID := strings.TrimSpace(conv.AsString(data["tax_zone_id"]))
		if zoneID == "" {
			return nil
		}
		scope := tenant.FromContext(ctx)
		zone, err := repo.GetZoneByID(ctx, scope.TenantID, scope.CompanyID, zoneID)
		if err != nil {
			return err
		}
		if zone == nil {
			return apperr.Validation("tax_zone_id does not name a tax zone of this company")
		}
		data["tax_zone_id"] = zoneID
		return nil
	}
}

func normalizeTaxRuleActive(data map[string]any, create bool) error {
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
