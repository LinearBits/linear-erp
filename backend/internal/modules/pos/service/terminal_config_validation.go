package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const postTerminalConfigEntity = "POSTerminalConfig"

// terminalConfigDrawerFields belong to the register. A terminal-settings save
// must not store them.
var terminalConfigDrawerFields = []string{
	"status", "current_balance", "opening_balance",
	"is_locked", "opened_at", "opened_by", "closed_at", "closed_by",
}

func mergeEntityPatch(existing, patch map[string]any) map[string]any {
	merged := make(map[string]any, len(existing)+len(patch))
	for k, v := range existing {
		merged[k] = v
	}
	for k, v := range patch {
		merged[k] = v
	}
	return merged
}

func resolvePOSTerminalConfigTenantID(ctx context.Context, data map[string]any) string {
	if tid := strings.TrimSpace(crud.Stringify(data["tenant_id"])); tid != "" {
		return tid
	}
	return strings.TrimSpace(tenant.FromContext(ctx).TenantID)
}

// validatePOSTerminalConfigWrite enforces tenant → company → register ownership and
// one active config row per register.
func validatePOSTerminalConfigWrite(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	systemLookup plugincaps.SystemLookupPort,
	data map[string]any,
	existingID string,
) error {
	stripTerminalConfigDrawerFields(data)
	if err := normalizeTerminalConfigActive(data); err != nil {
		return err
	}

	registerID := strings.TrimSpace(crud.Stringify(data["register_id"]))
	companyID := strings.TrimSpace(crud.Stringify(data["company_id"]))
	tenantID := resolvePOSTerminalConfigTenantID(ctx, data)

	if registerID == "" {
		return apperr.Validation("register_id is required")
	}
	if companyID == "" {
		return apperr.Validation("company_id is required")
	}
	if tenantID == "" {
		return apperr.Validation("tenant_id is required")
	}

	data["tenant_id"] = tenantID
	data["company_id"] = companyID
	data["register_id"] = registerID
	if strings.TrimSpace(crud.Stringify(data["last_used_register_id"])) == "" {
		data["last_used_register_id"] = registerID
	}

	tenantScope := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID})
	companyRow, err := systemLookup.GetCompany(tenantScope, tenantID, companyID)
	if err != nil {
		return apperr.Validation("company_id is not valid for this tenant")
	}
	if strings.TrimSpace(crud.Stringify(companyRow["tenant_id"])) != tenantID {
		return apperr.Validation("company_id does not belong to tenant_id")
	}

	registerScope := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	regData, err := repo.Get(registerScope, "Register", registerID)
	if err != nil {
		return err
	}
	regTenant, _ := regData["tenant_id"].(string)
	regCompany, _ := regData["company_id"].(string)
	if regCompany != companyID {
		return apperr.Validation("register_id does not belong to company_id")
	}
	if regTenant != tenantID {
		return apperr.Validation("register_id does not belong to tenant_id")
	}

	if data["is_active"] == true {
		if err := assertUniqueActivePOSTerminalConfig(ctx, repo, tenantID, companyID, registerID, existingID); err != nil {
			return err
		}
	}

	return nil
}

func stripTerminalConfigDrawerFields(data map[string]any) {
	for _, key := range terminalConfigDrawerFields {
		delete(data, key)
	}
}

func normalizeTerminalConfigActive(data map[string]any) error {
	raw, ok := data["is_active"]
	if !ok {
		data["is_active"] = true
		return nil
	}
	active, ok := raw.(bool)
	if !ok {
		return apperr.Validation("is_active must be true or false")
	}
	data["is_active"] = active
	return nil
}

func assertUniqueActivePOSTerminalConfig(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID, registerID, existingID string,
) error {
	scope := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	rows, _, err := repo.List(scope, postTerminalConfigEntity, map[string]any{
		"register_id": registerID,
		"company_id":  companyID,
		"tenant_id":   tenantID,
		"is_active":   true,
	}, 10, 0)
	if err != nil {
		return apperr.Internal("failed to verify terminal config uniqueness", err)
	}

	for _, row := range rows {
		rowID := strings.TrimSpace(crud.Stringify(row["id"]))
		if existingID != "" && rowID == existingID {
			continue
		}
		if rowIsArchived(row) {
			continue
		}
		return apperr.Validation("an active terminal config already exists for this register")
	}
	return nil
}

func rowIsArchived(row map[string]any) bool {
	switch v := row["archived"].(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(strings.TrimSpace(v), "true")
	default:
		return false
	}
}

func newPOSTerminalConfigEntityConfig(repo plugincaps.CRUDPort, systemLookup plugincaps.SystemLookupPort) crud.EntityConfig {
	return crud.EntityConfig{
		EntityName: postTerminalConfigEntity,
		Module:     "pos",
		BeforeCreate: func(ctx context.Context, data map[string]any) error {
			return validatePOSTerminalConfigWrite(ctx, repo, systemLookup, data, "")
		},
		BeforeUpdate: func(ctx context.Context, id string, data map[string]any) error {
			stripTerminalConfigDrawerFields(data)
			existing, err := repo.Get(ctx, postTerminalConfigEntity, id)
			if err != nil {
				return err
			}
			merged := mergeEntityPatch(existing, data)
			if err := validatePOSTerminalConfigWrite(ctx, repo, systemLookup, merged, id); err != nil {
				return err
			}
			data["tenant_id"] = merged["tenant_id"]
			data["company_id"] = merged["company_id"]
			data["register_id"] = merged["register_id"]
			if v := merged["last_used_register_id"]; v != nil {
				data["last_used_register_id"] = v
			}
			return nil
		},
	}
}
