package service

import (
	"context"
	"math"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/localepack"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// A new Egyptian company gets the pack's table, which payroll reads as its
// tax bands; loading again, or for a company with its own table, adds nothing.
func TestSetUpLocaleTaxBrackets(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	port := crud.NewCRUDPort(repo)
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: port}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	pack := localepack.Egypt().PayrollBrackets
	told, registry, previous := testutil.NewEventRecorder(), crud.NewServiceRegistry(), crud.DefaultRegistry()
	registry.SetOutbox(testutil.BusOutbox{Bus: told.Bus})
	crud.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })

	created, err := svc.SetUpLocaleTaxBrackets(ctx, "t1", "c1", pack)
	if err != nil || created != len(pack) {
		t.Fatalf("created %d, %v; want %d", created, err, len(pack))
	}
	bands, err := loadCompanyTaxBrackets(ctx, port, "t1", "c1")
	if err != nil || len(bands) != len(pack) {
		t.Fatalf("bands = %+v, %v", bands, err)
	}
	for i, b := range pack {
		want := math.MaxFloat64
		if b.UpTo != nil {
			want = *b.UpTo
		}
		if bands[i].UpTo != want || bands[i].Rate != b.Rate/100 {
			t.Fatalf("band %d = %+v, want up to %v at %v%%", i, bands[i], want, b.Rate)
		}
	}
	if again, err := svc.SetUpLocaleTaxBrackets(ctx, "t1", "c1", pack); err != nil || again != 0 {
		t.Fatalf("second load created %d, %v", again, err)
	}

	repo.Seed(payrollTaxBracketEntity, map[string]any{"id": "own", "tenant_id": "t1", "company_id": "c2", "name": "All", "rate": 0.0, "up_to": nil, "is_active": true})
	ctx2 := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c2"})
	if n, err := svc.SetUpLocaleTaxBrackets(ctx2, "t1", "c2", pack); err != nil || n != 0 {
		t.Fatalf("a company with its own table got %d brackets, %v", n, err)
	}
	heard := told.Events()
	if len(heard) != len(pack) {
		t.Fatalf("workflows hear of %d brackets, want each of the %d once", len(heard), len(pack))
	}
	for i, event := range heard {
		if change, _ := events.RecordChangeOf(event); change != "created" || event.Payload["entity_type"] != payrollTaxBracketEntity || event.Payload["name"] != pack[i].Name {
			t.Fatalf("workflows hear %v", event.Payload)
		}
	}
}
