package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/bookings/online"
	bookingstypes "github.com/LinearBits/linear-erp/internal/modules/bookings/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// dispatchAppointment runs fn with payload on a stored appointment "a-1" in
// status.
func dispatchAppointment(t *testing.T, status, fn string, payload map[string]any) (map[string]any, error) {
	t.Helper()
	deps, _ := depstest.Stored(t, "Appointment", map[string]any{
		"id": "a-1", "appointment_start": "2026-07-01T10:00:00Z", "status": status,
	})
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	payload["id"] = "a-1"
	raw, _ := json.Marshal(payload)
	out, err := reg.Dispatch(context.Background(), fn, raw)
	if err != nil {
		return nil, err
	}
	m, _ := out.(map[string]any)
	return m, nil
}

func TestRegisterFunctions_bookingLifecycle(t *testing.T) {
	cases := []struct {
		fn, from, want string
		payload        map[string]any
	}{
		{"confirmBooking", "draft", "confirmed", nil},
		{"confirmBooking", "completed", "", nil},
		{"cancelBooking", "confirmed", "cancelled", map[string]any{"reason": "Customer request"}},
		{"markNoShow", "confirmed", "no_show", nil},
		{"markNoShow", "draft", "", nil},
	}
	for _, tc := range cases {
		t.Run(tc.fn+"/"+tc.from, func(t *testing.T) {
			payload := map[string]any{}
			for k, v := range tc.payload {
				payload[k] = v
			}
			out, err := dispatchAppointment(t, tc.from, tc.fn, payload)
			if tc.want == "" {
				if err == nil {
					t.Fatalf("expected %s from %s to be rejected, got %#v", tc.fn, tc.from, out)
				}
				return
			}
			if err != nil {
				t.Fatalf("Dispatch: %v", err)
			}
			if out["status"] != tc.want {
				t.Fatalf("status = %v, want %s", out["status"], tc.want)
			}
		})
	}
}

func TestRegisterFunctions_cancelBookingRecordsReason(t *testing.T) {
	out, err := dispatchAppointment(t, "confirmed", "cancelBooking", map[string]any{"reason": "Customer request"})
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if out["cancellation_reason"] != "Customer request" {
		t.Fatalf("unexpected result: %#v", out)
	}
}

func TestRegisterFunctions_markNoShowStampsTime(t *testing.T) {
	out, err := dispatchAppointment(t, "confirmed", "markNoShow", map[string]any{})
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if out["no_show_at"] == nil {
		t.Fatalf("unexpected result: %#v", out)
	}
}

func TestPluginSpecFunctionsMatchRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	deps := depstest.Complete(pluginkit.ServiceDeps{})
	svc := New(deps)
	RegisterFunctions(reg, svc)
	online.RegisterFunctions(reg, online.New(deps, svc))
	spec := bookingstypes.PluginSpec()
	for _, fn := range spec.Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in PluginSpec but not registered", fn)
		}
	}
}
