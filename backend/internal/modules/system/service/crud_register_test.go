package service_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/system/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestRegisterCRUDServices_UsesInjectedBinder(t *testing.T) {
	reg := crud.NewServiceRegistry()
	repo := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	svc := service.NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo,
		Config: testutil.Config(),
		Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			return r
		}(),
	}), nil, nil)
	service.RegisterCRUDServices(reg.Binder(), svc)

	if got := reg.Get("AuditLog"); got == nil {
		t.Fatal(`expected "AuditLog" registered on injected binder`)
	}
	if crud.DefaultRegistry().Get("AuditLog") != nil {
		t.Fatal(`"AuditLog" leaked onto process-wide DefaultRegistry`)
	}
}
