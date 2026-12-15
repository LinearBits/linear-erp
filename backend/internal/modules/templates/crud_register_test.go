package templates_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/templates"
	"github.com/LinearBits/linear-erp/internal/modules/templates/service"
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
	}), nil, nil)
	templates.RegisterCRUDServices(reg.Binder(), svc)

	if got := reg.Get("Template"); got == nil {
		t.Fatal(`expected "Template" registered on injected binder`)
	}
	if crud.DefaultRegistry().Get("Template") != nil {
		t.Fatal(`"Template" leaked onto process-wide DefaultRegistry`)
	}
}
