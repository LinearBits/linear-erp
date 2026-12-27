package finance

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/repository/repomock"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/service"
	"github.com/LinearBits/linear-erp/internal/platform/actionrules"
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

// What a customer paid online and a card refund that still has to go out are no
// records of the company: a rule on these actions is not offered fields that
// would always be empty.
func TestWorkOnOnlinePaymentsNamesNoRecord(t *testing.T) {
	reg := functions.NewRegistry()
	service.RegisterOnlinePaymentFunctions(reg, nil, nil)
	service.RegisterOnlineRefundFunctions(reg, nil, nil)
	for _, name := range []string{"markOnlinePaymentReviewed", "retryOnlineRefundJob"} {
		if about, ok := actionrules.About(reg, name); !ok || about.Entity != "" || about.ID != "" {
			t.Errorf("a rule on %s reads the %s named by %q", name, about.Entity, about.ID)
		}
	}
}
