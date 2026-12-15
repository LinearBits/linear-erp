package service

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	forecastingtypes "github.com/LinearBits/linear-erp/internal/modules/forecasting/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestPluginSpecFunctionsMatchRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	for _, fn := range forecastingtypes.PluginSpec().Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in PluginSpec but not registered", fn)
		}
		perm, _ := reg.GetPermission(fn)
		want := "edit"
		if fn == "getForecastOutlook" || fn == "planReplenishment" {
			want = "view"
		}
		if perm.Resource != "forecastmodel" || perm.Action != want {
			t.Fatalf("%s permission = %+v, want forecastmodel:%s", fn, perm, want)
		}
		if reg.IsReadOnly(fn) != (want == "view") {
			t.Fatalf("%s read-only = %v, want %v", fn, reg.IsReadOnly(fn), want == "view")
		}
	}
}

func TestFunctionsTakeOnlyTheModelID(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	cases := []struct {
		name    string
		payload any
		status  int
	}{
		{"model nested under forecastModel", map[string]any{"forecastModel": map[string]any{"id": "m1"}}, http.StatusBadRequest},
		{"client status", map[string]any{"id": "m1", "status": "trained"}, http.StatusBadRequest},
		{"missing id", map[string]any{}, http.StatusUnprocessableEntity},
	}
	for _, fn := range []string{"trainForecastModel", "publishForecast", "getForecastOutlook"} {
		for _, tc := range cases {
			t.Run(fn+"/"+tc.name, func(t *testing.T) {
				raw, _ := json.Marshal(tc.payload)
				_, err := reg.Dispatch(context.Background(), fn, raw)
				if err == nil {
					t.Fatal("expected an error")
				}
				if got := apperr.HTTPStatus(err); got != tc.status {
					t.Fatalf("status = %d (%v), want %d", got, err, tc.status)
				}
			})
		}
	}
}
