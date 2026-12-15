package finance

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/repository/repomock"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestFinanceManifestFunctionsMatchModuleRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	repo := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: repo,
		Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			return r
		}(),
		EventBus: events.NewBus(),
	})
	svc := service.NewService(deps, repomock.NoOp{})
	module := NewModule(svc, repo, repomock.NoOp{}, authztest.RealAuthorizationPort(), nil)

	module.RegisterFunctions(reg)

	for _, fn := range financeManifest.Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in finance manifest but not registered", fn)
		}
	}
}
