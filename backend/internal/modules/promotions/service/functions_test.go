package service

import (
	"context"
	"encoding/json"
	"testing"

	promotionstypes "github.com/LinearBits/linear-erp/internal/modules/promotions/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// dispatchPromotion runs fn on promo stored as promotion "p-1".
func dispatchPromotion(t *testing.T, fn string, promo map[string]any) (map[string]any, error) {
	t.Helper()
	promo["id"] = "p-1"
	deps, _ := depstest.Stored(t, "Promotion", promo)
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	out, err := reg.Dispatch(context.Background(), fn, json.RawMessage(`{"id":"p-1"}`))
	if err != nil {
		return nil, err
	}
	m, _ := out.(map[string]any)
	return m, nil
}

func TestPromotionLifecycleTransitions(t *testing.T) {
	complete := func(status string) map[string]any {
		return map[string]any{"name": "Summer", "promotion_type": "percentage", "discount_value": 10, "applies_to": "all", "status": status}
	}
	cases := []struct {
		fn, from, want string
	}{
		{"launchPromotion", "draft", "active"},
		{"launchPromotion", "active", ""},
		{"launchPromotion", "paused", ""},
		{"pausePromotion", "active", "paused"},
		{"pausePromotion", "draft", ""},
		{"resumePromotion", "paused", "active"},
		{"resumePromotion", "active", ""},
		{"expirePromotion", "active", "expired"},
		{"expirePromotion", "paused", "expired"},
		{"expirePromotion", "draft", ""},
		{"cancelPromotion", "draft", "cancelled"},
		{"cancelPromotion", "active", "cancelled"},
		{"cancelPromotion", "paused", "cancelled"},
		{"cancelPromotion", "expired", ""},
		{"cancelPromotion", "cancelled", ""},
	}
	for _, tc := range cases {
		t.Run(tc.fn+"/"+tc.from, func(t *testing.T) {
			out, err := dispatchPromotion(t, tc.fn, complete(tc.from))
			if tc.want == "" {
				if err == nil {
					t.Fatalf("expected %s from %s to be rejected, got %v", tc.fn, tc.from, out)
				}
				return
			}
			if err != nil {
				t.Fatalf("%s from %s: %v", tc.fn, tc.from, err)
			}
			if out["status"] != tc.want {
				t.Fatalf("status = %v, want %s", out["status"], tc.want)
			}
		})
	}
}

func TestLaunchPromotion_RevalidatesRecord(t *testing.T) {
	if _, err := dispatchPromotion(t, "launchPromotion", map[string]any{
		"name": "Broken", "promotion_type": "percentage", "discount_value": 0, "status": "draft",
	}); err == nil {
		t.Fatal("expected launch of an incomplete promotion to fail")
	}
}

func TestPluginSpecFunctionsMatchRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	for _, fn := range promotionstypes.PluginSpec().Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in PluginSpec but not registered", fn)
		}
	}
}
