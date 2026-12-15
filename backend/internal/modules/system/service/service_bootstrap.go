package service

import (
	"github.com/LinearBits/linear-erp/internal/modules/system/repository"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"

	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// BootstrapService constructs the system service from platform deps, the
// system repository and the auth account-provisioning port.
func BootstrapService(deps pluginkit.ServiceDeps, sysRepo repository.Repository, auth plugincaps.AuthServicePort) types.Service {
	return NewService(deps, auth, sysRepo)
}

// RegisterGlobalCRUDEntities registers system-owned entities on the EntityCRUD binder
// (or process-wide default when deps.EntityCRUD is nil) plus configured entity metadata.
func RegisterGlobalCRUDEntities(deps pluginkit.ServiceDeps, svc types.Service) {
	RegisterCRUDServices(deps.EntityCRUD, svc)
	binder := deps.EntityCRUD
	if binder == nil {
		binder = crud.DefaultRegistry().Binder()
	}
	binder.Register("SystemSetting", newSystemSettingService(deps))
	binder.Register("CompanySettings", newCompanySettingsService(deps))
	binder.Register("IdempotencyRecord", newIdempotencyRecordService(deps))
	binder.Register("ApprovalWorkflow", newApprovalWorkflowService(deps))
	binder.Register("ApprovalChain", newApprovalChainService(deps))
	binder.Register("Notification", newNotificationService(deps))
	var provisionCompany crud.Hook
	if ds, ok := svc.(*DefaultService); ok {
		provisionCompany = ds.provisionCompany
	}
	binder.Register("Company", newCompanyService(deps, provisionCompany))
	binder.Register("Module", newModuleService(deps))
	binder.Register("TenantModule", newTenantModuleService(deps))
}
