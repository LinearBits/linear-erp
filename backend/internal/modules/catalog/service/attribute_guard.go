package service

import (
	"context"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// attributeRecord is a variant option list. It is active through is_active.
type attributeRecord struct {
	ID       string `json:"id"`
	Name     string `json:"attribute_name"`
	IsActive bool   `json:"is_active"`
}

var attributeTypes = map[string]struct{}{
	"select": {}, "text": {}, "number": {},
}

func normalizeAttributeCreate(_ context.Context, data map[string]any) error {
	return prepareAttributeWrite(data, false)
}

func normalizeAttributeUpdate(_ context.Context, _ string, data map[string]any) error {
	return prepareAttributeWrite(data, true)
}

func prepareAttributeWrite(data map[string]any, update bool) error {
	if data == nil {
		return apperr.Validation("attribute data is required")
	}
	if _, ok := data["status"]; ok {
		return apperr.Validation("an attribute has no status; use is_active")
	}
	if err := entityplugin.RequireTrimmedStrings(data, []entityplugin.TrimmedStringRule{
		{Field: "attribute_name", Message: "attribute_name is required"},
	}, update); err != nil {
		return err
	}
	if err := normalizeAttributeCode(data, update); err != nil {
		return err
	}
	if err := normalizeAttributeType(data, !update); err != nil {
		return err
	}
	if name := strings.TrimSpace(conv.AsString(data["attribute_name"])); name != "" {
		if strings.TrimSpace(conv.AsString(data["name"])) == "" {
			data["name"] = name
		}
	}
	if err := normalizeUnitFlag(data, "is_active", !update, true); err != nil {
		return err
	}
	if err := normalizeUnitFlag(data, "is_required", !update, false); err != nil {
		return err
	}
	if err := normalizeUnitFlag(data, "use_in_variants", !update, true); err != nil {
		return err
	}
	return normalizeAttributeValues(data, !update)
}

func normalizeAttributeCode(data map[string]any, update bool) error {
	raw, ok := data["attribute_code"]
	if !ok {
		if update {
			return nil
		}
		return apperr.Validation("attribute_code is required")
	}
	code := attributeCode(conv.AsString(raw))
	if code == "" {
		return apperr.Validation("attribute_code is required")
	}
	data["attribute_code"] = code
	return nil
}

func attributeCode(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	raw = strings.ReplaceAll(raw, " ", "_")
	var b strings.Builder
	for _, r := range raw {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			b.WriteRune(r)
		}
	}
	return strings.Trim(b.String(), "_")
}

func normalizeAttributeType(data map[string]any, create bool) error {
	raw, ok := data["attribute_type"]
	if !ok {
		if create {
			data["attribute_type"] = "select"
		}
		return nil
	}
	kind := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
	if _, known := attributeTypes[kind]; !known {
		return apperr.Validation("attribute_type must be select, text, or number")
	}
	data["attribute_type"] = kind
	return nil
}

func normalizeAttributeValues(data map[string]any, create bool) error {
	raw, ok := data["values"]
	if !ok {
		if create {
			data["values"] = []any{}
		}
		return nil
	}
	items, ok := raw.([]any)
	if !ok {
		return apperr.Validation("values must be a list")
	}
	seen := map[string]struct{}{}
	out := make([]any, 0, len(items))
	for _, item := range items {
		row, ok := item.(map[string]any)
		if !ok {
			return apperr.Validation("each attribute value must be an object")
		}
		value := strings.TrimSpace(conv.AsString(row["value"]))
		if value == "" {
			continue
		}
		key := strings.ToLower(value)
		if _, dup := seen[key]; dup {
			return apperr.Validation("attribute values must be unique")
		}
		seen[key] = struct{}{}
		next := map[string]any{"value": value, "display_order": len(out)}
		if color := strings.TrimSpace(conv.AsString(row["color"])); color != "" {
			next["color"] = color
		}
		out = append(out, next)
	}
	data["values"] = out
	return nil
}

// attributeInUseSQL finds a live variant or product of the company whose
// options name the attribute (variants store them by attribute name).
const attributeInUseSQL = `SELECT EXISTS (
	SELECT 1 FROM product_variants
	WHERE tenant_id = $1::uuid AND company_id = $2 AND deleted_at IS NULL AND attributes ? $3
) OR EXISTS (
	SELECT 1 FROM products
	WHERE tenant_id = $1::uuid AND company_id = $2 AND deleted_at IS NULL AND attributes ? $3
)`

// refuseAttributeInUse refuses deleting an attribute whose name variants or
// products still carry as an option: the generator could no longer match
// them, and a new attribute of that name would start without their values.
// It is archived (or deactivated) instead.
func (s *DefaultService) refuseAttributeInUse(ctx context.Context, id string) error {
	tx := db.TxFromContext(ctx)
	if tx == nil || s.repo == nil {
		return nil
	}
	row, err := s.repo.Get(ctx, "ProductAttribute", id)
	if err != nil || row == nil {
		return err
	}
	name := strings.TrimSpace(conv.AsString(row["attribute_name"]))
	if name == "" {
		return nil
	}
	used, err := attributeInUse(ctx, tx, row, name)
	if err != nil {
		return err
	}
	if used {
		return apperr.Conflict("variants or products still use the attribute " + name + "; deactivate it instead of deleting it")
	}
	return nil
}

// refuseAttributeRenameInUse refuses renaming an attribute while variants or
// products (archived ones included, as for delete) carry its name as an
// option: they key their options by it, so the generator would offer every
// existing combination again under the new name. Its code and other fields
// stay editable; nothing keys on the code.
func (s *DefaultService) refuseAttributeRenameInUse(ctx context.Context, id string, data map[string]any) error {
	raw, renames := data["attribute_name"]
	tx := db.TxFromContext(ctx)
	if !renames || tx == nil || s.repo == nil {
		return nil
	}
	row, err := s.repo.Get(ctx, "ProductAttribute", id)
	if err != nil || row == nil {
		return err
	}
	name := strings.TrimSpace(conv.AsString(row["attribute_name"]))
	if name == "" || name == strings.TrimSpace(conv.AsString(raw)) {
		return nil
	}
	used, err := attributeInUse(ctx, tx, row, name)
	if err != nil {
		return err
	}
	if used {
		return apperr.Conflict("variants or products still use the attribute " + name + "; add a new attribute instead of renaming it")
	}
	return nil
}

// attributeInUse runs attributeInUseSQL for the stored attribute row's
// company and name.
func attributeInUse(ctx context.Context, tx pgx.Tx, row map[string]any, name string) (bool, error) {
	var used bool
	err := tx.QueryRow(ctx, attributeInUseSQL, conv.AsString(row["tenant_id"]), conv.AsString(row["company_id"]), name).Scan(&used)
	return used, err
}
