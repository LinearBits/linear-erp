package returns

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestReturnsManifestFunctionsMatchModuleRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(testutil.NewMockEntityRepository()),
		Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			return r
		}(),
	})
	module := NewModule(deps)

	module.RegisterFunctions(reg)

	for _, fn := range pluginManifest.Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in returns manifest but not registered", fn)
		}
	}
}
