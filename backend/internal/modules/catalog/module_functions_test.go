package catalog

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/catalog/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestCatalogManifestFunctionsMatchRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	repo := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	svc := service.NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: repo,
		Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			return r
		}(),
		EventBus: events.NewBus(),
	}))

	service.RegisterFunctions(reg, svc)

	for _, fn := range catalogManifest.Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in catalog manifest but not registered", fn)
		}
	}
}
