package coderevision

import (
	"context"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type scopeKey struct {
	ScopeLevel   ScopeLevel
	TenantID     string
	CompanyID    string
	ResourceType string
	ResourceID   string
}

func scopeForResource(ctx context.Context, resourceType, resourceID string) scopeKey {
	scope := tenant.FromContext(ctx)
	switch resourceType {
	case ResourcePlatformLogicTemplate, ResourcePlatformWorkflowTemplate, ResourceFeatureFlagBundle:
		if resourceType == ResourceFeatureFlagBundle && resourceID != "platform" {
			return scopeKey{
				ScopeLevel:   ScopeTenant,
				TenantID:     resourceID,
				ResourceType: resourceType,
				ResourceID:   resourceID,
			}
		}
		return scopeKey{
			ScopeLevel:   ScopePlatform,
			ResourceType: resourceType,
			ResourceID:   resourceID,
		}
	case ResourceTenantLogicTemplate, ResourceTenantWorkflowTemplate, ResourcePluginSettings:
		return scopeKey{
			ScopeLevel:   ScopeTenant,
			TenantID:     scope.TenantID,
			ResourceType: resourceType,
			ResourceID:   resourceID,
		}
	default:
		return scopeKey{
			ScopeLevel:   ScopeCompany,
			TenantID:     scope.TenantID,
			CompanyID:    scope.CompanyID,
			ResourceType: resourceType,
			ResourceID:   resourceID,
		}
	}
}

func nullableScopeID(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// ensureRestoreTarget refuses a live restore whose source revision lies outside
// the scope the restore is submitted to. A platform operator reads revisions of
// every tenant, and the restore lands in the operator's own scope.
func ensureRestoreTarget(ctx context.Context, source *Revision) error {
	target := scopeForResource(ctx, source.ResourceType, source.ResourceID)
	if source.ScopeLevel != target.ScopeLevel || source.TenantID != target.TenantID || source.CompanyID != target.CompanyID {
		return apperr.NotFoundMsg("code revision not found")
	}
	return nil
}
