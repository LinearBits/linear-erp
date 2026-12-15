package payroll

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	payrollservice "github.com/LinearBits/linear-erp/internal/modules/payroll/service"
	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/localepack"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// A company that the Egypt pack applies to and that pays in EGP gets the
// pack's tax brackets, decided from its stored row whatever the event says;
// an Egyptian company paying in USD, or one in a country without a pack,
// gets none.
func TestCompanyProvisionedAddsLocaleTaxBrackets(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	port := crud.NewCRUDPort(repo)
	svc := payrollservice.New(depstest.Complete(pluginkit.ServiceDeps{CRUD: port}))
	bus := events.NewBus()
	registerSubscribers(svc, port)(bus)

	pack := len(localepack.Egypt().PayrollBrackets)
	for _, tc := range []struct {
		company, country, currency string
		payload                    map[string]any
		want                       int
	}{
		{"eg", "Egypt", "EGP", map[string]any{"country": "Egypt", "currency": "EGP"}, pack},
		{"egp", "", "EGP", map[string]any{"country": "", "currency": "EGP"}, pack},
		{"eg-usd", "Egypt", "USD", map[string]any{"country": "Egypt", "currency": "USD"}, 0},
		{"us", "United States", "USD", map[string]any{"country": "United States", "currency": "USD"}, 0},
		{"edited", "Egypt", "EGP", map[string]any{"country": "United States", "currency": "USD"}, pack},
		{"older-build", "Egypt", "EGP", map[string]any{}, pack},
	} {
		repo.Seed("Company", map[string]any{"id": tc.company, "tenant_id": "t1", "country": tc.country, "currency": tc.currency})
		tc.payload["sales_tax_rate"] = 0.0
		event := events.Event{Type: events.CompanyProvisioned, TenantID: "t1", CompanyID: tc.company, EntityID: tc.company, Payload: tc.payload}
		if ok, _ := bus.PublishSkipping(context.Background(), event, nil); !ok {
			t.Fatalf("%s: a company.provisioned subscriber failed", tc.company)
		}
		scoped := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: tc.company})
		n, err := port.Count(scoped, payrolltypes.EntityPayrollTaxBracket, map[string]any{"tenant_id": "t1", "company_id": tc.company})
		if err != nil || int(n) != tc.want {
			t.Fatalf("%s: %d brackets, %v; want %d", tc.company, n, err, tc.want)
		}
	}
}

func TestPayrollManifestSubscribesToCompanyProvisioned(t *testing.T) {
	if got := pluginManifest.Events.Subscribes; len(got) != 1 || got[0] != string(events.CompanyProvisioned) {
		t.Fatalf("payroll subscribes to %v", got)
	}
}
