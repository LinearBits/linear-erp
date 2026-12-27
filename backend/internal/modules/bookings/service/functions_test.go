package service

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"strings"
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

// A workflow step and a company's rule on an action name what is done to a
// booking by these words.
func TestActionsOnABookingAreDescribed(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	got := map[string]string{}
	for _, fn := range reg.LifecycleFunctions() {
		if fn.Entity != "Appointment" || fn.IDKey != "id" {
			t.Errorf("%s is about %s by %s", fn.Name, fn.Entity, fn.IDKey)
		}
		got[fn.Name] = cmp.Or(fn.Verb, fn.ActionKey+": "+strings.Join(fn.Actions, ", "))
	}
	want := map[string]string{
		"confirmBooking":            "confirm_booking",
		"cancelBooking":             "cancel_booking",
		"cancelBookingForCustomer":  "cancel_booking_for_customer",
		"markNoShow":                "mark_no_show",
		"completeBooking":           "complete_booking",
		"billBooking":               "bill_booking",
		"settleBookingCancellation": "outcome: apply_cancellation, close_cancellation, forgive_cancellation, reopen_cancellation",
	}
	if !maps.Equal(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
}

func TestSettlingTakesBothWordsForAnOutcome(t *testing.T) {
	for outcome, want := range map[string]string{
		"close": "waived", "close_cancellation": "waived", " Forgive_Cancellation ": "waived", "forgive": "waived", "refund": "", "_cancellation": "",
	} {
		deps, repo := depstest.Stored(t, "Appointment", map[string]any{
			"id": "a-1", "appointment_start": "2026-07-01T10:00:00Z", "status": "cancelled", "price": 80.0, "currency": "USD",
			"cancellation_status": "open", "cancellation_fee": 25.0, "cancellation_refund_percent": 40.0,
		})
		reg := functions.NewRegistry()
		RegisterFunctions(reg, New(deps))
		raw, _ := json.Marshal(map[string]any{"id": "a-1", "outcome": outcome, "reason": "a regular"})
		_, err := reg.Dispatch(context.Background(), "settleBookingCancellation", raw)
		row, getErr := repo.Get(context.Background(), "Appointment", "a-1")
		if getErr != nil {
			t.Fatal(getErr)
		}
		if want == "" {
			if err == nil || row["cancellation_status"] != "open" {
				t.Errorf("%q: %v, %v", outcome, err, row["cancellation_status"])
			}
			continue
		}
		if err != nil || row["cancellation_status"] != want {
			t.Errorf("%q: %v, %v", outcome, err, row["cancellation_status"])
		}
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
