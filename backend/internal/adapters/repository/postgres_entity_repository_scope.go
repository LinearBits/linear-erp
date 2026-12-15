package repository

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func shouldStampGlobalEntityTenant(entityKey string, scope tenant.Scope, hasTenantColumn bool) bool {
	needsTenant := entitypolicy.IsGlobalWriteProtected(entityKey) ||
		(entitypolicy.IsGlobal(entityKey) && strings.TrimSpace(scope.TenantID) != "")
	if !needsTenant || strings.TrimSpace(scope.TenantID) == "" || !hasTenantColumn {
		return false
	}
	return !scope.IsPlatformSuperUser() && !scope.IsSuperAdmin()
}

func validatePayloadScopeMatch(entityKey string, payload map[string]any, scope tenant.Scope) error {
	if payload == nil {
		return nil
	}
	if raw, exists := payload["tenant_id"]; exists {
		payloadTenantID := strings.TrimSpace(asString(raw))
		if payloadTenantID != "" && scope.TenantID != "" && payloadTenantID != scope.TenantID {
			return tenant.ScopeMismatchError("tenant_id")
		}
	}
	if raw, exists := payload["company_id"]; exists {
		payloadCompanyID := strings.TrimSpace(asString(raw))
		if entityKey == "userrole" {
			return nil
		}
		// A product or variant naming another company is refused by
		// refuseCompanyMove with words that point at the product move.
		if payloadCompanyID != "" &&
			scope.CompanyID != "" &&
			payloadCompanyID != scope.CompanyID &&
			!companyMovesOnlyThroughMove(entityKey) {
			return tenant.ScopeMismatchError("company_id")
		}
	}
	return nil
}
