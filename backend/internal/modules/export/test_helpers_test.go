package export

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func exportTestDeps(repo plugincaps.CRUDPort) pluginkit.ServiceDeps {
	reg := pluginkit.NewServiceRegistry()
	return depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: reg})
}
