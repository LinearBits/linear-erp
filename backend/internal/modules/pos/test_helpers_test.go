package pos

import (
	"github.com/LinearBits/linear-erp/internal/modules/pos/service"
	"github.com/LinearBits/linear-erp/internal/modules/pos/service/postest"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// posTestDeps is depstest.New(repo) with the real authorizer registered.
func posTestDeps(repo plugincaps.CRUDPort) pluginkit.ServiceDeps {
	deps := depstest.New(repo)
	deps.Registry.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	return deps
}

// posInitDataTestService wires CRUD-backed catalog/HR/customer lookups required by getPosInitData.
func posInitDataTestService(repo *testutil.MockEntityRepository) service.Service {
	return postest.NewService(repo)
}
