package repository

import (
	"context"

	systemtypes "github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/store"
)

type SystemRepository interface {
	// Typed sub-repository accessors.
	AuditLogs() store.Repository[systemtypes.AuditLog]
	Settings() store.Repository[systemtypes.SystemSettings]
	Tenants() store.Repository[systemtypes.Tenant]
	Companies() store.Repository[systemtypes.Company]

	// Direct operations.
	GetTenantByHosts(ctx context.Context, hosts []string) (*systemtypes.Tenant, error)
	GetSettings(ctx context.Context, tenantID, companyID, category string) ([]systemtypes.SystemSettings, error)
	SetSetting(ctx context.Context, setting *systemtypes.SystemSettings) error
	GetUnreadNotifications(
		ctx context.Context,
		tenantID, companyID, userID string,
		limit int32,
	) ([]systemtypes.Notification, error)
}
