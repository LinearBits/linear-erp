// Package repomock holds the system repository test double.
package repomock

import (
	"context"

	systemrepo "github.com/LinearBits/linear-erp/internal/modules/system/repository"
	systemtypes "github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// NoOp satisfies domainrepo.SystemRepository for lightweight tests.
type NoOp struct{}

func (NoOp) AuditLogs() store.Repository[systemtypes.AuditLog] {
	return testutil.NoOpRepository[systemtypes.AuditLog]{}
}

func (NoOp) Tenants() store.Repository[systemtypes.Tenant] {
	return testutil.NoOpRepository[systemtypes.Tenant]{}
}

func (NoOp) Companies() store.Repository[systemtypes.Company] {
	return testutil.NoOpRepository[systemtypes.Company]{}
}

func (NoOp) Settings() store.Repository[systemtypes.SystemSettings] {
	return testutil.NoOpRepository[systemtypes.SystemSettings]{}
}

func (NoOp) GetTenantByHosts(_ context.Context, _ []string) (*systemtypes.Tenant, error) {
	return nil, nil
}

func (NoOp) GetSettings(_ context.Context, _, _, _ string) ([]systemtypes.SystemSettings, error) {
	return nil, nil
}

func (NoOp) SetSetting(_ context.Context, _ *systemtypes.SystemSettings) error { return nil }

func (NoOp) GetUnreadNotifications(
	_ context.Context,
	_, _, _ string,
	_ int32,
) ([]systemtypes.Notification, error) {
	return nil, nil
}

var _ systemrepo.SystemRepository = NoOp{}
