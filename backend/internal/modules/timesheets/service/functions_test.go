package service

import (
	"encoding/json"
	"testing"

	timesheetstypes "github.com/LinearBits/linear-erp/internal/modules/timesheets/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestRegisterFunctions_timesheetLifecycle(t *testing.T) {
	cases := []struct {
		fn, from, want string
	}{
		{"submitTimesheet", "draft", "submitted"},
		{"submitTimesheet", "submitted", ""},
		{"approveTimesheet", "submitted", "approved"},
		{"approveTimesheet", "draft", ""},
	}
	for _, tc := range cases {
		t.Run(tc.fn+"/"+tc.from, func(t *testing.T) {
			fx := newTimesheetFixture(t, tc.from)
			ctx := scopeFor("e-owner", "u-owner")
			if tc.fn == "approveTimesheet" {
				ctx = scopeFor("e-mgr", "u-mgr")
			}
			out, err := fx.fnReg.Dispatch(ctx, tc.fn, json.RawMessage(`{"id":"ts-1"}`))
			if tc.want == "" {
				if err == nil {
					t.Fatalf("expected %s from %s to be rejected", tc.fn, tc.from)
				}
				return
			}
			if err != nil {
				t.Fatalf("Dispatch: %v", err)
			}
			if m, _ := out.(map[string]any); m["status"] != tc.want {
				t.Fatalf("unexpected result: %#v", out)
			}
		})
	}
}

func TestPluginSpecFunctionsMatchRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	spec := timesheetstypes.PluginSpec()
	for _, fn := range spec.Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in PluginSpec but not registered", fn)
		}
	}
}
