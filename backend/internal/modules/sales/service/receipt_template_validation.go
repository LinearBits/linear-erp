package service

import (
	"context"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var (
	receiptPaperSizes = []string{"58", "80", "A4"}
	receiptFontSizes  = []string{"small", "medium", "large"}
)

// newReceiptTemplateService validates receipt templates. A template has no
// status column: checkout prints the company's active default, so a default
// stays active and a company keeps one default.
func newReceiptTemplateService(deps pluginkit.ServiceDeps, repo plugincaps.CRUDPort) *crud.BaseService[types.ReceiptTemplate] {
	cfg := crud.EntityConfigFor("ReceiptTemplate", "sales")
	cfg.NormalizeCreate = NormalizeReceiptTemplateCreate
	cfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		if err := NormalizeReceiptTemplateUpdate(ctx, data); err != nil {
			return err
		}
		stored, err := repo.Get(ctx, "ReceiptTemplate", id)
		if err != nil {
			return err
		}
		if stored == nil {
			return apperr.NotFound("ReceiptTemplate", id)
		}
		if _, sent := data["is_active"]; !sent && conv.ToBool(stored["is_default"]) && conv.ToBool(data["is_default"]) {
			data["is_active"] = true
		}
		return nil
	}
	cfg.BeforeCreate = func(ctx context.Context, data map[string]any) error {
		if !conv.ToBool(data["is_default"]) {
			return nil
		}
		return clearOtherDefaultReceiptTemplates(ctx, repo, "")
	}
	cfg.BeforeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		if !conv.ToBool(data["is_default"]) {
			return nil
		}
		return clearOtherDefaultReceiptTemplates(ctx, repo, id)
	}
	return crud.NewBaseServiceFromDeps[types.ReceiptTemplate](cfg, deps)
}

// NormalizeReceiptTemplateCreate validates a new template. A blank active
// flag becomes true. A default template is active.
func NormalizeReceiptTemplateCreate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	name := strings.TrimSpace(conv.AsString(data["name"]))
	if name == "" {
		return apperr.Validation("template name is required")
	}
	data["name"] = name
	if _, ok := data["is_active"]; !ok {
		data["is_active"] = true
	}
	return normalizeReceiptTemplateFields(data)
}

// NormalizeReceiptTemplateUpdate validates the fields present on a save.
func NormalizeReceiptTemplateUpdate(_ context.Context, data map[string]any) error {
	if data == nil {
		return apperr.Validation("data is required")
	}
	if _, ok := data["name"]; ok {
		name := strings.TrimSpace(conv.AsString(data["name"]))
		if name == "" {
			return apperr.Validation("template name is required")
		}
		data["name"] = name
	}
	return normalizeReceiptTemplateFields(data)
}

func normalizeReceiptTemplateFields(data map[string]any) error {
	// receipt_templates has no status column. Active is is_active.
	delete(data, "status")
	// Nothing prints these: paper_size is the layout, and the tax lines
	// always print. They keep their column defaults.
	delete(data, "template_type")
	delete(data, "show_tax_breakdown")
	if err := oneOf(data, "paper_size", receiptPaperSizes); err != nil {
		return err
	}
	if err := oneOf(data, "font_size", receiptFontSizes); err != nil {
		return err
	}
	if conv.ToBool(data["is_default"]) {
		data["is_active"] = true
		data["is_default"] = true
	} else if active, ok := data["is_active"]; ok && !conv.ToBool(active) {
		data["is_active"] = false
		data["is_default"] = false
	}
	return nil
}

func oneOf(data map[string]any, field string, allowed []string) error {
	raw, ok := data[field]
	if !ok || raw == nil {
		return nil
	}
	value := strings.TrimSpace(conv.AsString(raw))
	if value == "" {
		delete(data, field)
		return nil
	}
	if field != "paper_size" {
		value = strings.ToLower(value)
	}
	if !slices.Contains(allowed, value) {
		return apperr.Validation(field + " must be one of: " + strings.Join(allowed, ", "))
	}
	data[field] = value
	return nil
}

func clearOtherDefaultReceiptTemplates(ctx context.Context, repo plugincaps.CRUDPort, keepID string) error {
	ctx = rulehooks.Settled(ctx)
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" {
		return nil
	}
	others, _, err := repo.List(ctx, "ReceiptTemplate", map[string]any{
		"tenant_id":    scope.TenantID,
		"company_id":   scope.CompanyID,
		"is_default":   true,
		"__skip_total": true,
	}, 50, 0)
	if err != nil {
		return err
	}
	for _, other := range others {
		otherID := conv.AsString(other["id"])
		if otherID == "" || otherID == keepID || !conv.ToBool(other["is_default"]) {
			continue
		}
		if _, err := updateRecord(ctx, repo, "ReceiptTemplate", other, map[string]any{"is_default": false}); err != nil {
			return err
		}
	}
	return nil
}
