package tax

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	taxsvc "github.com/LinearBits/linear-erp/internal/modules/tax/service"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/localepack"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RegisterSubscribers creates the default tax zone of a newly provisioned
// company from the sales tax rate its owner gave at signup and, for a company
// with a locale pack, the pack's zone and rules (see taxsvc.DefaultZoneFor).
func (m *Module) RegisterSubscribers(bus *events.Bus) {
	if bus == nil {
		return
	}
	bus.Subscribe(events.CompanyProvisioned, "tax.default_zone", m.onCompanyProvisioned)
}

func (m *Module) onCompanyProvisioned(ctx context.Context, event events.Event) error {
	if event.TenantID == "" || event.CompanyID == "" {
		return nil
	}
	rawRate, provided := event.Payload["sales_tax_rate"]
	if !provided {
		return nil
	}
	rate, ok := conv.AsFloat64(rawRate)
	if !ok {
		return apperr.Validation("sales_tax_rate must be a finite number")
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: event.TenantID, CompanyID: event.CompanyID})
	taxName, _ := event.Payload["sales_tax_name"].(string)
	chosen, _ := event.Payload["sales_tax_rate_chosen"].(bool)
	return m.CreateDefaultTaxZone(ctx,
		plugincaps.CompanyDefaults{TenantID: event.TenantID, CompanyID: event.CompanyID},
		plugincaps.SalesTaxDefaults{Rate: rate, Name: taxName, Chosen: chosen})
}

func (m *Module) CreateDefaultTaxZone(ctx context.Context, ids plugincaps.CompanyDefaults, salesTax plugincaps.SalesTaxDefaults) error {
	company, err := localepack.LoadCompany(ctx, m.deps.CRUD, ids.CompanyID)
	if err != nil {
		return err
	}
	locale, _ := company.Locale()
	if !salesTax.Chosen {
		// The publisher's default came from the company's country; the
		// company as it is now decides it.
		if std, name, known := company.StandardSalesTax(); known {
			salesTax.Rate, salesTax.Name = std, name
		}
	}
	return m.svc.SetUpDefaultZone(ctx, ids.TenantID, ids.CompanyID, taxsvc.DefaultZoneFor(salesTax.Rate, salesTax.Name, locale))
}
