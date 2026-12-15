package service

import (
	"context"
	"encoding/json"
	"testing"

	vendorstypes "github.com/LinearBits/linear-erp/internal/modules/vendors/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestRegisterFunctions_vendorLifecycle(t *testing.T) {
	svc, _ := vendorsServiceWith(t,
		map[string]any{"id": "v-1", "name": "Acme Supplies", "status": "inactive"},
		map[string]any{"id": "v-2", "name": "Beta Supplies", "status": "active"},
	)
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc)
	for fn, tc := range map[string]struct{ id, want string }{
		"activateVendor": {"v-1", "active"},
		"suspendVendor":  {"v-2", "suspended"},
	} {
		out, err := reg.Dispatch(context.Background(), fn, json.RawMessage(`{"id":"`+tc.id+`"}`))
		if err != nil {
			t.Fatalf("%s: %v", fn, err)
		}
		if m, _ := out.(map[string]any); m["status"] != tc.want {
			t.Fatalf("%s: unexpected result %#v", fn, out)
		}
	}
}

func TestPluginSpecFunctionsMatchRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	spec := vendorstypes.PluginSpec()
	for _, fn := range spec.Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in PluginSpec but not registered", fn)
		}
	}
}
