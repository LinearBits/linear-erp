package payroll

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	payrollservice "github.com/LinearBits/linear-erp/internal/modules/payroll/service"
	"github.com/LinearBits/linear-erp/internal/platform/localepack"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// registerSubscribers gives a company provisioned with a locale pack (Egypt)
// the pack's income-tax brackets when it pays in the pack's currency
// (localepack.Company.PayrollBrackets), so its first payroll run has a tax
// table. A redelivery adds nothing.
func registerSubscribers(svc *payrollservice.Service, companies localepack.RowReader) func(*events.Bus) {
	return func(bus *events.Bus) {
		if bus == nil {
			return
		}
		bus.Subscribe(events.CompanyProvisioned, "payroll.locale_tax_brackets", func(ctx context.Context, event events.Event) error {
			return onCompanyProvisioned(ctx, svc, companies, event)
		})
	}
}

func onCompanyProvisioned(ctx context.Context, svc *payrollservice.Service, companies localepack.RowReader, event events.Event) error {
	if event.TenantID == "" || event.CompanyID == "" {
		return nil
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: event.TenantID, CompanyID: event.CompanyID})
	company, err := localepack.LoadCompany(ctx, companies, event.CompanyID)
	if err != nil {
		return err
	}
	brackets := company.PayrollBrackets()
	if len(brackets) == 0 {
		return nil
	}
	_, err = svc.SetUpLocaleTaxBrackets(ctx, event.TenantID, event.CompanyID, brackets)
	return err
}
