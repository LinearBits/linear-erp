package finance_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance"
	"github.com/LinearBits/linear-erp/internal/modules/finance/repository/repomock"
	"github.com/LinearBits/linear-erp/internal/modules/finance/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestRegisterCRUDServices_UsesInjectedBinder(t *testing.T) {
	reg := crud.NewServiceRegistry()
	entityRepo := testutil.NewMockEntityRepository()
	repo := crud.NewCRUDPort(entityRepo)
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: repo,
		Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			return r
		}(),
	})
	svc := service.NewService(deps, repomock.New(entityRepo))
	finance.RegisterCRUDServices(reg.Binder(), svc)

	for _, name := range []string{"Payment", "Invoice", "JournalEntry", "Account", "Budget", "Currency", "ExchangeRate", "FiscalPeriod"} {
		if got := reg.Get(name); got == nil {
			t.Fatalf("expected %q registered on injected binder", name)
		}
		if crud.DefaultRegistry().Get(name) != nil {
			t.Fatalf("%q leaked onto process-wide DefaultRegistry", name)
		}
	}
}
