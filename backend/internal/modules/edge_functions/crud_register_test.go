package edge_functions_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/edge_functions"
	"github.com/LinearBits/linear-erp/internal/modules/edge_functions/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestRegisterCRUDServices_UsesInjectedBinder(t *testing.T) {
	reg := crud.NewServiceRegistry()
	repo := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	svc := service.NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo,
		Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			return r
		}(),
	}))
	edge_functions.RegisterCRUDServices(reg.Binder(), svc)

	if got := reg.Get("ServerlessFunction"); got == nil {
		t.Fatal(`expected "ServerlessFunction" registered on injected binder`)
	}
	if crud.DefaultRegistry().Get("ServerlessFunction") != nil {
		t.Fatal(`"ServerlessFunction" leaked onto process-wide DefaultRegistry`)
	}
}
