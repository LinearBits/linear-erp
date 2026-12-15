package service

import (
	"context"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// unitRecord is a measurement unit. It is active through is_active.
type unitRecord struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	IsActive bool   `json:"is_active"`
}

var unitTypes = map[string]struct{}{
	"weight": {}, "length": {}, "volume": {}, "quantity": {},
	"time": {}, "area": {}, "other": {},
}

func (s *DefaultService) normalizeUnitCreate(ctx context.Context, data map[string]any) error {
	if err := prepareUnitWrite(data, false); err != nil {
		return err
	}
	if err := s.rejectDuplicateFields(ctx, "UnitOfMeasure", conv.AsString(data["id"]), data, unitUniqueFields); err != nil {
		return err
	}
	return s.normalizeUnitConversion(ctx, conv.AsString(data["id"]), data, true)
}

func (s *DefaultService) normalizeUnitUpdate(ctx context.Context, id string, data map[string]any) error {
	if err := prepareUnitWrite(data, true); err != nil {
		return err
	}
	if err := s.rejectDuplicateFields(ctx, "UnitOfMeasure", id, data, unitUniqueFields); err != nil {
		return err
	}
	return s.normalizeUnitConversion(ctx, id, data, false)
}

func prepareUnitWrite(data map[string]any, update bool) error {
	if data == nil {
		return apperr.Validation("unit data is required")
	}
	if _, ok := data["status"]; ok {
		return apperr.Validation("a unit has no status; use is_active")
	}
	if err := entityplugin.RequireTrimmedStrings(data, []entityplugin.TrimmedStringRule{
		{Field: "name", Message: "name is required"},
		{Field: "abbreviation", Message: "abbreviation is required"},
	}, update); err != nil {
		return err
	}
	if err := normalizeUnitType(data, !update); err != nil {
		return err
	}
	if err := normalizeUnitFlag(data, "is_active", !update, true); err != nil {
		return err
	}
	baseByDefault := !update && strings.TrimSpace(conv.AsString(data["base_unit_id"])) == ""
	return normalizeUnitFlag(data, "is_base_unit", !update, baseByDefault)
}

func normalizeUnitType(data map[string]any, create bool) error {
	raw, ok := data["uom_type"]
	if !ok {
		if create {
			data["uom_type"] = "quantity"
		}
		return nil
	}
	kind := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
	if _, known := unitTypes[kind]; !known {
		return apperr.Validation("uom_type must be weight, length, volume, quantity, time, area, or other")
	}
	data["uom_type"] = kind
	return nil
}

func normalizeUnitFlag(data map[string]any, field string, create bool, fallback bool) error {
	raw, ok := data[field]
	if !ok {
		if create {
			data[field] = fallback
		}
		return nil
	}
	flag, ok := raw.(bool)
	if !ok {
		return apperr.Validation(field + " must be true or false")
	}
	data[field] = flag
	return nil
}

// normalizeUnitConversion keeps a base unit equal to itself and a derived
// unit pointed at a base unit of the same type.
func (s *DefaultService) normalizeUnitConversion(ctx context.Context, id string, data map[string]any, create bool) error {
	if base, ok := data["is_base_unit"].(bool); ok && base {
		// NULL, not "": the conversion check and the base-reference trigger
		// treat any non-NULL base_unit_id as a reference to another unit.
		data["base_unit_id"] = nil
		data["base_unit_name"] = nil
		data["conversion_factor"] = 1.0
		return nil
	}
	raw, present := data["base_unit_id"]
	if !present {
		if create {
			return apperr.Validation("a derived unit requires a base unit")
		}
		// The patch carries the flag or the factor without the rest of the
		// conversion: the stored unit supplies it.
		_, setsFlag := data["is_base_unit"]
		_, setsFactor := data["conversion_factor"]
		storedBase := false
		if setsFlag || setsFactor {
			current, err := s.repo.Get(ctx, "UnitOfMeasure", id)
			if err != nil {
				return err
			}
			if setsFlag && strings.TrimSpace(conv.AsString(current["base_unit_id"])) == "" {
				return apperr.Validation("a derived unit requires a base unit")
			}
			storedBase = !setsFlag && current["is_base_unit"] == true
		}
		if err := normalizeUnitFactor(data); err != nil {
			return err
		}
		if storedBase && data["conversion_factor"] != 1.0 {
			return apperr.Validation("a base unit's conversion_factor is 1")
		}
		return nil
	}
	parentID := strings.TrimSpace(conv.AsString(raw))
	if parentID == "" {
		return apperr.Validation("a derived unit requires a base unit")
	}
	id = strings.TrimSpace(id)
	if id != "" && parentID == id {
		return apperr.Validation("a unit cannot be its own base")
	}
	row, err := s.repo.Get(ctx, "UnitOfMeasure", parentID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return apperr.Validation("base unit was not found")
		}
		return err
	}
	if row["is_base_unit"] != true {
		return apperr.Validation("the base unit must itself be a base unit")
	}
	if err := s.rejectUnitTypeMismatch(ctx, id, data, row); err != nil {
		return err
	}
	data["base_unit_id"] = parentID
	if name := strings.TrimSpace(conv.AsString(row["name"])); name != "" {
		data["base_unit_name"] = name
	}
	// A unit given a base is a derived unit, also when the patch leaves the flag out.
	if _, setsFlag := data["is_base_unit"]; !setsFlag {
		data["is_base_unit"] = false
	}
	if _, setsFactor := data["conversion_factor"]; !setsFactor && !create {
		// A patch that only moves a derived unit to another base keeps its factor.
		current, err := s.repo.Get(ctx, "UnitOfMeasure", id)
		if err != nil {
			return err
		}
		if current["is_base_unit"] == false && current["conversion_factor"] != nil {
			return nil
		}
	}
	if data["conversion_factor"] == nil {
		return apperr.Validation("conversion_factor is required when setting a base unit")
	}
	return normalizeUnitFactor(data)
}

func (s *DefaultService) rejectUnitTypeMismatch(ctx context.Context, id string, data, base map[string]any) error {
	baseType := strings.ToLower(strings.TrimSpace(conv.AsString(base["uom_type"])))
	unitType := strings.ToLower(strings.TrimSpace(conv.AsString(data["uom_type"])))
	if unitType == "" && id != "" {
		current, err := s.repo.Get(ctx, "UnitOfMeasure", id)
		if err != nil && !apperr.IsNotFound(err) {
			return err
		}
		if current != nil {
			unitType = strings.ToLower(strings.TrimSpace(conv.AsString(current["uom_type"])))
		}
	}
	if baseType != "" && unitType != "" && baseType != unitType {
		return apperr.Validation("a unit converts only within the same type")
	}
	return nil
}

func normalizeUnitFactor(data map[string]any) error {
	raw, ok := data["conversion_factor"]
	if !ok {
		return nil
	}
	if raw == nil {
		return apperr.Validation("conversion_factor must be greater than zero")
	}
	factor, ok := unitFactor(raw)
	if !ok || factor <= 0 || math.IsInf(factor, 0) || math.IsNaN(factor) {
		return apperr.Validation("conversion_factor must be greater than zero")
	}
	data["conversion_factor"] = factor
	return nil
}

func unitFactor(raw any) (float64, bool) {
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
