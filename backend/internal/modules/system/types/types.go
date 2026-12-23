package types

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitlements"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Service defines the system-module contract for cross-cutting operational
// concerns such as audit log retrieval, entity validation, tenant provisioning,
// and analytical data aggregation.
type Service interface {
	crud.Service

	// Audit

	// Provisioning & Auth
	ProvisionTenant(ctx context.Context, req ProvisionTenantRequest) (*ProvisionTenantResponse, error)
	CheckTenantHostAvailability(ctx context.Context, req CheckTenantHostAvailabilityRequest) (*CheckTenantHostAvailabilityResponse, error)
	PublicRegisterCustomer(ctx context.Context, req PublicRegisterCustomerRequest) (PublicRegisterCustomerResponse, error)

	// Operations
	DocumentLocking(ctx context.Context, req DocumentLockRequest) (DocumentLockResponse, error)

	// Analytical Glue

	// Helpers

	// Integrations (platform env — not tenant secrets)
	GetPlatformIntegrationStatus(ctx context.Context, _ struct{}) (*PlatformIntegrationStatusResponse, error)

	GetWorkspaceUsage(ctx context.Context, _ struct{}) (*entitlements.WorkspaceUse, error)

	// Workspace settings
	GetTenantWorkspacePolicies(ctx context.Context, req struct{}) (*WorkspacePoliciesResponse, error)
	UpdateTenantWorkspacePolicies(ctx context.Context, req UpdateWorkspacePoliciesRequest) (*WorkspacePoliciesResponse, error)
	DeleteTenantWorkspace(ctx context.Context, req DeleteTenantWorkspaceRequest) (*DeleteTenantWorkspaceResponse, error)
	GetTenantSsoConfig(ctx context.Context, req struct{}) (*TenantSsoConfigResponse, error)
	UpdateTenantSsoConfig(ctx context.Context, req UpdateTenantSsoConfigRequest) (*TenantSsoConfigResponse, error)
	DeleteTenantSsoConfig(ctx context.Context, req struct{}) (*TenantSsoConfigResponse, error)
	LoadTenantOIDCForHost(ctx context.Context, workspaceHost string) (*plugincaps.TenantOIDCRuntimeConfig, error)
	LoadTenantOIDCForTenantID(ctx context.Context, tenantID string) (*plugincaps.TenantOIDCRuntimeConfig, error)
}
