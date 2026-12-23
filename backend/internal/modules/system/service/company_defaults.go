package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/system/repository"
	"github.com/LinearBits/linear-erp/internal/platform/entitlements"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) provisionCompanyDefaults(ctx context.Context, tenantID, companyID, createdBy string, salesTax plugincaps.SalesTaxDefaults) error {
	company := plugincaps.CompanyDefaults{TenantID: tenantID, CompanyID: companyID, CreatedBy: createdBy}
	var warehouseID string
	warehouses, ok, err := pluginkit.ResolveOptional(ctx, s.registry, pluginkit.InventoryProvisioningCapability)
	if err != nil {
		return err
	}
	if ok {
		if warehouseID, err = warehouses.CreateDefaultWarehouse(ctx, company); err != nil {
			return err
		}
	}
	registers, ok, err := pluginkit.ResolveOptional(ctx, s.registry, pluginkit.POSProvisioningCapability)
	if err != nil {
		return err
	}
	if ok {
		// A plan with no till left still opens the company: its first till is
		// then added when one is free.
		free, err := entitlements.TillFree(ctx, tenantID, companyID, registers)
		if err != nil {
			return err
		}
		if free {
			if err := registers.CreateDefaultRegister(ctx, company, warehouseID); err != nil {
				return err
			}
		}
	}
	scope := tenant.FromContext(ctx)
	scope.TenantID, scope.CompanyID = tenantID, companyID
	companyCtx := tenant.WithScope(ctx, scope)
	finance, ok, err := pluginkit.ResolveOptional(ctx, s.registry, pluginkit.FinanceProvisioningCapability)
	if err != nil {
		return err
	}
	if ok {
		if err := finance.CreateDefaultChart(companyCtx, company); err != nil {
			return err
		}
	}
	tax, ok, err := pluginkit.ResolveOptional(ctx, s.registry, pluginkit.TaxProvisioningCapability)
	if err != nil || !ok {
		return err
	}
	return tax.CreateDefaultTaxZone(companyCtx, company, salesTax)
}

// ensureOwnerEmployee gives the workspace owner, or the creator of a further
// company, an employee record in the company (HR's, through hr.accounts) and
// links a new one to an account that has none.
// Without HR the owner has no employee record and no till PIN.
func (s *DefaultService) ensureOwnerEmployee(ctx context.Context, prov repository.Provisioning, ownerID, tenantID, companyID, pinHash string) error {
	hr, ok, err := pluginkit.ResolveOptional(ctx, s.registry, pluginkit.HRAccountsCapability)
	if err != nil || !ok {
		return err
	}
	account, err := prov.LoadOwnerAccount(ctx, ownerID)
	if err != nil {
		return err
	}
	employeeID, created, err := hr.EnsureOwnerEmployee(ctx, plugincaps.OwnerEmployee{
		TenantID: tenantID, CompanyID: companyID, UserID: ownerID,
		Email: account.Email, FullName: account.FullName,
		PINHash: pinHash, LinkedEmployeeID: account.EmployeeID,
	})
	if err != nil || !created || account.EmployeeID != "" {
		return err
	}
	return prov.LinkOwnerEmployee(ctx, ownerID, employeeID)
}
