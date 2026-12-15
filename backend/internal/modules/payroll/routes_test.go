package payroll_test

import (
	"testing"

	payroll "github.com/LinearBits/linear-erp/internal/modules/payroll"
	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestPayrollManifest(t *testing.T) {
	mod := payroll.NewModule(depstest.Complete(pluginkit.ServiceDeps{}))
	if got := mod.Name(); got != "payroll" {
		t.Errorf("module name: expected %q, got %q", "payroll", got)
	}
	if mod.Manifest().CatalogStatus != "production" {
		t.Fatalf("expected catalogStatus production, got %q", mod.Manifest().CatalogStatus)
	}
	if len(payrolltypes.PluginSpec().Permissions) == 0 {
		t.Fatal("payroll PluginSpec must declare permissions for tenant enablement")
	}
}
