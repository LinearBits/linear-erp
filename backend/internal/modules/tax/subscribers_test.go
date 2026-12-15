package tax

import (
	"context"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/tax/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type capturingDefaultZoneService struct {
	types.Service
	calls int
	zone  types.DefaultZone
}

func (s *capturingDefaultZoneService) SetUpDefaultZone(_ context.Context, _, _ string, zone types.DefaultZone) error {
	s.calls++
	s.zone = zone
	return nil
}

// newCapturingModule is the tax module over companies, recording the default
// zone it sets up.
func newCapturingModule(companies ...map[string]any) (*Module, *capturingDefaultZoneService) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", companies...)
	svc := &capturingDefaultZoneService{}
	return &Module{svc: svc, deps: pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}}, svc
}

func TestCompanyProvisionedDispatchesExplicitZeroTaxRate(t *testing.T) {
	m, svc := newCapturingModule(map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	err := m.onCompanyProvisioned(context.Background(), events.Event{
		TenantID: "t1", CompanyID: "c1", Payload: map[string]any{"sales_tax_rate": 0.0},
	})
	if err != nil || svc.calls != 1 || len(svc.zone.Rules) != 0 {
		t.Fatalf("zero-rate provision = calls=%d zone=%+v err=%v", svc.calls, svc.zone, err)
	}
	if err := m.onCompanyProvisioned(context.Background(), events.Event{
		TenantID: "t1", CompanyID: "c1",
	}); err != nil || svc.calls != 1 {
		t.Fatalf("missing rate provision = calls=%d err=%v", svc.calls, err)
	}
	if err := m.onCompanyProvisioned(context.Background(), events.Event{
		TenantID: "t1", CompanyID: "c1", Payload: map[string]any{"sales_tax_rate": "invalid"},
	}); err == nil || svc.calls != 1 {
		t.Fatalf("invalid rate provision = calls=%d err=%v", svc.calls, err)
	}
}

// The zone follows the company as its row stores it, not the event: an EGP
// company naming no country is Egyptian and charges the pack's 14% VAT unless
// its owner chose another rate; an event for a company edited since resolves
// the same way.
func TestCompanyProvisionedDecidesTheZoneFromTheStoredCompany(t *testing.T) {
	vat14 := types.DefaultZone{Name: "Egypt", Description: "Egyptian VAT", CountryCode: "EG",
		Rules: []types.DefaultZoneRule{{Name: "VAT", Code: "VAT", Rate: 14}}}
	for name, tc := range map[string]struct {
		country, currency string
		payload           map[string]any
		want              types.DefaultZone
	}{
		"EGP books, defaulted rate": {"", "EGP",
			map[string]any{"sales_tax_rate": 0.0, "sales_tax_rate_chosen": false, "country": "", "currency": "EGP"}, vat14},
		"EGP books, owner charges none": {"", "EGP", map[string]any{"sales_tax_rate": 0.0, "sales_tax_rate_chosen": true},
			types.DefaultZone{Name: "Egypt", Description: "Egyptian VAT", CountryCode: "EG"}},
		"Egypt, USD books": {"Egypt", "USD", map[string]any{"sales_tax_rate": 14.0, "sales_tax_name": "VAT", "sales_tax_rate_chosen": true}, vat14},
		"edited to Egypt before delivery": {"Egypt", "EGP",
			map[string]any{"sales_tax_rate": 15.0, "sales_tax_name": "VAT", "sales_tax_rate_chosen": false, "country": "Saudi Arabia", "currency": "SAR"}, vat14},
		"no pack, owner's rate": {"", "USD", map[string]any{"sales_tax_rate": 8.0, "sales_tax_rate_chosen": true},
			types.DefaultZone{Name: "Standard", Rules: []types.DefaultZoneRule{{Name: "Sales tax", Code: "SALES", Rate: 8}}}},
		"unknown country keeps the event's default": {"Atlantis", "USD", map[string]any{"sales_tax_rate": 7.5, "sales_tax_rate_chosen": false},
			types.DefaultZone{Name: "Standard", Rules: []types.DefaultZoneRule{{Name: "Sales tax", Code: "SALES", Rate: 7.5}}}},
	} {
		m, svc := newCapturingModule(map[string]any{"id": "c1", "tenant_id": "t1", "country": tc.country, "currency": tc.currency})
		if err := m.onCompanyProvisioned(context.Background(), events.Event{TenantID: "t1", CompanyID: "c1", Payload: tc.payload}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if svc.calls != 1 || !reflect.DeepEqual(svc.zone, tc.want) {
			t.Errorf("%s: zone = %+v (%d calls), want %+v", name, svc.zone, svc.calls, tc.want)
		}
	}
}
