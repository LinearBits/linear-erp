package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/localepack"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// provisionCompany sets up a company added to an existing workspace, in the
// transaction that creates it, the way ProvisionTenant sets up the first one:
// a main warehouse and a first register, the company's shop modules, the
// creator's admin membership, the chart of accounts and the default tax zone.
func (s *DefaultService) provisionCompany(ctx context.Context, data map[string]any) error {
	scope := tenant.FromContext(ctx)
	companyID := strings.TrimSpace(conv.StringifyID(data["id"]))
	tenantID := strings.TrimSpace(conv.StringifyID(data["tenant_id"]))
	if tenantID == "" {
		tenantID = scope.TenantID
	}
	if companyID == "" || tenantID == "" {
		return apperr.Internal("provision company: missing company or tenant id", nil)
	}
	createdBy := strings.TrimSpace(scope.UserID)
	prov := s.systemRepo
	country, currency := conv.AsString(data["country"]), conv.AsString(data["currency"])
	rate, name, _ := localepack.StandardSalesTax(country, currency)
	if err := s.provisionCompanyDefaults(ctx, tenantID, companyID, createdBy, plugincaps.SalesTaxDefaults{Rate: rate, Name: name}); err != nil {
		return err
	}
	if err := prov.SeedCompanyModules(ctx, tenantID, companyID, createdBy); err != nil {
		return err
	}
	if createdBy != "" && !scope.IsSuperAdmin() {
		if err := prov.EnsureCompanyAdminRoleCompanyScope(ctx, createdBy, tenantID, companyID, time.Now().UTC()); err != nil {
			return err
		}
		// The creator runs the new company's till and cash too.
		if err := s.ensureOwnerEmployee(ctx, prov, createdBy, tenantID, companyID, ""); err != nil {
			return err
		}
	}
	return events.PublishDomainEvent(ctx, s.eventBus, s.outbox, events.CompanyProvisioned,
		tenantID, companyID, companyID, "Company", map[string]any{
			"sales_tax_rate":        rate,
			"sales_tax_name":        name,
			"sales_tax_rate_chosen": false,
			"country":               country,
			"currency":              currency,
		})
}
