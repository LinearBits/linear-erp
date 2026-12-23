package service

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/inventorysettings"
	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/bookingsettings"
	"github.com/LinearBits/linear-erp/internal/platform/collectionsettings"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/hrsettings"
	"github.com/LinearBits/linear-erp/internal/platform/membershipsettings"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/reportsettings"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
	"github.com/LinearBits/linear-erp/internal/platform/taxsettings"
	"github.com/LinearBits/linear-erp/internal/platform/workflowsettings"
)

func newSystemSettingService(deps pluginkit.ServiceDeps) *crud.CompositeService {
	cfg := crud.EntityConfigFor("SystemSetting", "system")
	cfg.NoArchivable = true
	cfg.NoVoidable = true
	cfg.NormalizeCreate = func(ctx context.Context, data map[string]any) error {
		if err := rejectSystemSettingWrite(data); err != nil {
			return err
		}
		// Readers look rows up by the lower-case category: "Inventory" would be
		// stored, skip its module's checks and never be read.
		if raw, ok := data["category"]; ok {
			data["category"] = strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
		}
		if err := validateModuleSettingValue(conv.AsString(data["category"]), conv.AsString(data["setting_key"]), data["setting_value"]); err != nil {
			return err
		}
		if err := checkBarcodePrefixes(ctx, deps.CRUD, data); err != nil {
			return err
		}
		return checkDrawerTenders(ctx, deps.CRUD, data)
	}
	cfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		if err := rejectSystemSettingWrite(data); err != nil {
			return err
		}
		row, err := deps.CRUD.Get(ctx, "SystemSetting", id)
		if err != nil {
			return err
		}
		if row == nil {
			return apperr.NotFound("SystemSetting", id)
		}
		if conv.ToBool(row["is_encrypted"]) || conv.ToBool(row["is_system"]) {
			return apperr.Forbidden("a setting cannot store a secret; updateTenantSsoConfig owns workspace secrets")
		}
		if err := rejectSystemSettingWrite(map[string]any{"setting_key": row["setting_key"], "key": row["key"]}); err != nil {
			return err
		}
		if raw, ok := data["category"]; ok {
			data["category"] = strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
		}
		merged := map[string]any{"category": row["category"], "setting_key": row["setting_key"], "setting_value": row["setting_value"]}
		for _, field := range []string{"category", "setting_key", "setting_value"} {
			if v, ok := data[field]; ok {
				merged[field] = v
			}
		}
		if err := validateModuleSettingValue(conv.AsString(merged["category"]), conv.AsString(merged["setting_key"]), merged["setting_value"]); err != nil {
			return err
		}
		merged["company_id"], merged["tenant_id"] = row["company_id"], row["tenant_id"]
		if err := checkBarcodePrefixes(ctx, deps.CRUD, merged); err != nil {
			return err
		}
		return checkDrawerTenders(ctx, deps.CRUD, merged)
	}
	// A delete is held to what an update is: a system or secret row, and a
	// key only its owner writes, cannot be removed through the entity API.
	cfg.BeforeDelete = func(ctx context.Context, id string) error {
		row, err := deps.CRUD.Get(ctx, "SystemSetting", id)
		if err != nil {
			return err
		}
		if row == nil {
			return apperr.NotFound("SystemSetting", id)
		}
		if conv.ToBool(row["is_encrypted"]) || conv.ToBool(row["is_system"]) {
			return apperr.Forbidden("a system setting cannot be deleted")
		}
		return rejectSystemSettingWrite(map[string]any{"setting_key": row["setting_key"], "key": row["key"]})
	}
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}

// settingLister reads other setting rows of the same company.
type settingLister interface {
	List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
}

// checkDrawerTenders refuses switching off accept_cash or accept_card while
// the company's other one is off: the till would have no way to be paid.
func checkDrawerTenders(ctx context.Context, repo settingLister, row map[string]any) error {
	if !strings.EqualFold(strings.TrimSpace(conv.AsString(row["category"])), possettings.Category) {
		return nil
	}
	other, ok := possettings.OtherDrawerTender(conv.AsString(row["setting_key"]))
	if !ok || possettings.SettingOn(row["setting_value"]) || repo == nil {
		return nil
	}
	filters := map[string]any{
		"category": possettings.Category, "setting_key": other,
		"company_id": row["company_id"], "__skip_total": true,
	}
	if tenantID := strings.TrimSpace(conv.AsString(row["tenant_id"])); tenantID != "" {
		filters["tenant_id"] = tenantID
	}
	rows, _, err := repo.List(ctx, "SystemSetting", filters, 1, 0)
	if err != nil {
		return err
	}
	if len(rows) > 0 && !possettings.SettingOn(rows[0]["setting_value"]) {
		return apperr.Validation(possettings.ErrNoDrawerTender.Error())
	}
	return nil
}

// checkBarcodePrefixes refuses saving the in-store barcode prefix or the
// weighed-item prefix when it starts like the company's other one
// (inventorysettings.CheckBarcodePrefixes).
func checkBarcodePrefixes(ctx context.Context, repo settingLister, row map[string]any) error {
	if ctx.Value(batchPrefixesChecked{}) != nil {
		// saveModuleSettings judged the two prefixes as the batch leaves
		// them; row by row, the first write would be compared with the value
		// the same save is about to replace.
		return nil
	}
	key := strings.TrimSpace(conv.AsString(row["setting_key"]))
	if !strings.EqualFold(strings.TrimSpace(conv.AsString(row["category"])), inventorysettings.InventoryCategory) ||
		!inventorysettings.IsBarcodePrefixKey(key) || repo == nil {
		return nil
	}
	otherKey := inventorysettings.KeyWeightedBarcodePrefix
	if key == otherKey {
		otherKey = inventorysettings.KeyBarcodePrefix
	}
	filters := map[string]any{
		"category": inventorysettings.InventoryCategory, "setting_key": otherKey,
		"company_id": row["company_id"], "__skip_total": true,
	}
	if tenantID := strings.TrimSpace(conv.AsString(row["tenant_id"])); tenantID != "" {
		filters["tenant_id"] = tenantID
	}
	rows, _, err := repo.List(ctx, "SystemSetting", filters, 1, 0)
	if err != nil {
		return err
	}
	prefixes := map[string]string{key: settingText(row["setting_value"])}
	if len(rows) > 0 {
		prefixes[otherKey] = settingText(rows[0]["setting_value"])
	}
	if err := inventorysettings.CheckBarcodePrefixes(prefixes[inventorysettings.KeyBarcodePrefix], prefixes[inventorysettings.KeyWeightedBarcodePrefix]); err != nil {
		return apperr.Validation(err.Error())
	}
	return nil
}

// batchPrefixesChecked marks the context of a saveModuleSettings write whose
// barcode prefixes were checked together (checkBatchBarcodePrefixes).
type batchPrefixesChecked struct{}

// settingText is a stored setting value as plain text: values are saved as
// text or as a JSON string.
func settingText(value any) string {
	text := strings.TrimSpace(conv.AsString(value))
	if len(text) >= 2 && strings.HasPrefix(text, `"`) && strings.HasSuffix(text, `"`) {
		var decoded string
		if json.Unmarshal([]byte(text), &decoded) == nil {
			return strings.TrimSpace(decoded)
		}
	}
	return text
}

// validateModuleSettingValue refuses a module setting its module cannot use,
// so a bad saved value never reaches the code that reads it.
func validateModuleSettingValue(category, key string, value any) error {
	if err := salessettings.ValidateRow(category, key, value); err != nil {
		return err
	}
	if err := inventorysettings.Validate(strings.TrimSpace(category), strings.TrimSpace(key), value); err != nil {
		return apperr.Validation(err.Error())
	}
	if err := possettings.ValidateRow(category, key, value); err != nil {
		return apperr.Validation(err.Error())
	}
	if err := workflowsettings.ValidateRow(category, key, value); err != nil {
		return err
	}
	if err := reportsettings.ValidateRow(category, key, value); err != nil {
		return err
	}
	if err := bookingsettings.ValidateRow(category, key, value); err != nil {
		return err
	}
	if err := membershipsettings.ValidateRow(category, key, value); err != nil {
		return err
	}
	if err := hrsettings.ValidateRow(category, key, value); err != nil {
		return err
	}
	if err := collectionsettings.ValidateRow(category, key, value); err != nil {
		return err
	}
	return taxsettings.ValidateRow(category, key, value)
}

func rejectSystemSettingWrite(data map[string]any) error {
	for _, field := range []string{"is_encrypted", "is_system", "is_public"} {
		if _, ok := data[field]; ok {
			return apperr.Forbidden("a setting cannot store a secret; updateTenantSsoConfig owns workspace secrets")
		}
	}
	for _, field := range []string{"setting_key", "key"} {
		if secretSettingKey(conv.AsString(data[field])) {
			return apperr.Forbidden("a setting cannot store a secret; updateTenantSsoConfig owns workspace secrets")
		}
	}
	return nil
}

func secretSettingKey(key string) bool {
	key = strings.ToLower(strings.TrimSpace(key))
	if key == "" {
		return false
	}
	for _, part := range []string{"secret", "password", "token", "api_key", "apikey"} {
		if strings.Contains(key, part) {
			return true
		}
	}
	return false
}

func newCompanySettingsService(deps pluginkit.ServiceDeps) *crud.CompositeService {
	cfg := crud.EntityConfigFor("CompanySettings", "system")
	cfg.NoArchivable = true
	cfg.NoVoidable = true
	forbid := func() error {
		return apperr.Forbidden("a company setting cannot change a feature flag")
	}
	cfg.NormalizeCreate = func(context.Context, map[string]any) error { return forbid() }
	cfg.NormalizeUpdate = func(context.Context, string, map[string]any) error { return forbid() }
	cfg.BeforeDelete = func(context.Context, string) error { return forbid() }
	return crud.NewCompositeServiceFromDeps(cfg, deps)
}
