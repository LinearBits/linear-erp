package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

var scheduleNow = time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)

func scheduleService() *Service {
	return New(depstest.Complete(pluginkit.ServiceDeps{Clock: pluginkit.FixedClock{Fixed: scheduleNow}}))
}

func TestAppointmentWindowValidation(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name    string
		data    map[string]any
		wantErr string
	}{
		{"end after start", map[string]any{"appointment_start": "2026-10-01T10:00:00Z", "appointment_end": "2026-10-01T10:30:00Z"}, ""},
		{"end omitted", map[string]any{"appointment_start": "2026-10-01T10:00:00Z"}, ""},
		{"fractional seconds", map[string]any{"appointment_start": "2026-10-01T10:00:00.000Z", "appointment_end": "2026-10-01T10:30:00.000Z"}, ""},
		{"end equals start", map[string]any{"appointment_start": "2026-10-01T10:00:00Z", "appointment_end": "2026-10-01T10:00:00Z"}, "appointment_end must be after"},
		{"end before start", map[string]any{"appointment_start": "2026-10-01T10:00:00Z", "appointment_end": "2026-10-01T09:00:00Z"}, "appointment_end must be after"},
		{"offsets compared as instants", map[string]any{"appointment_start": "2026-10-01T10:00:00+03:00", "appointment_end": "2026-10-01T08:00:00Z"}, ""},
		{"date-only start", map[string]any{"appointment_start": "2026-10-01"}, "appointment_start must be an RFC 3339 date-time"},
		{"date-only end", map[string]any{"appointment_start": "2026-10-01T10:00:00Z", "appointment_end": "2026-10-01"}, "appointment_end must be an RFC 3339 date-time"},
		{"offset-less datetime-local", map[string]any{"appointment_start": "2026-10-01T10:00"}, "RFC 3339"},
		{"postgres text format", map[string]any{"appointment_start": "2026-10-01 10:00:00+03"}, "RFC 3339"},
		{"garbage start", map[string]any{"appointment_start": "tomorrow"}, "RFC 3339"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for name, normalize := range map[string]func(context.Context, map[string]any) error{
				"create": NormalizeAppointmentCreate, "update": NormalizeAppointmentUpdate,
			} {
				data := map[string]any{}
				for k, v := range tt.data {
					data[k] = v
				}
				err := normalize(ctx, data)
				if tt.wantErr == "" {
					if err != nil {
						t.Fatalf("%s: unexpected error: %v", name, err)
					}
					continue
				}
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("%s: error = %v, want %q", name, err, tt.wantErr)
				}
			}
		})
	}

	blankEnd := map[string]any{"appointment_start": "2026-10-01T10:00:00Z", "appointment_end": " "}
	if err := NormalizeAppointmentCreate(ctx, blankEnd); err != nil {
		t.Fatal(err)
	}
	if v, ok := blankEnd["appointment_end"]; !ok || v != nil {
		t.Fatalf("blank end = %#v, want nil (derived from the service duration)", v)
	}
}

type storedAppointmentPort struct {
	plugincaps.CRUDPort
	rows map[string]map[string]any
}

func (p storedAppointmentPort) Get(_ context.Context, entity, id string) (map[string]any, error) {
	if row, ok := p.rows[entity+"/"+id]; ok {
		return row, nil
	}
	return nil, errors.New("not found")
}

func TestValidateAppointmentUpdate(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "co-1"})
	past := map[string]any{
		"id": "a1", "status": "confirmed",
		"appointment_start": "2026-09-01T10:00:00+00:00", "appointment_end": "2026-09-01T10:30:00+00:00",
	}
	noShow := map[string]any{
		"id": "a2", "status": "no_show",
		"appointment_start": "2026-09-24T10:00:00+00:00", "appointment_end": "2026-09-24T10:30:00+00:00",
	}
	svc := New(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: storedAppointmentPort{rows: map[string]map[string]any{
			"Appointment/a1": past,
			"Appointment/a2": noShow,
		}},
		Registry: pluginkit.NewServiceRegistry(),
		Clock:    pluginkit.FixedClock{Fixed: scheduleNow},
	}))
	merged := func(stored map[string]any, patch map[string]any) map[string]any {
		out := map[string]any{}
		for k, v := range stored {
			out[k] = v
		}
		for k, v := range patch {
			out[k] = v
		}
		return out
	}

	tests := []struct {
		name    string
		stored  map[string]any
		patch   map[string]any
		wantErr string
	}{
		{"notes on a past booking (form re-sends the times)", past, map[string]any{"description": "call first", "appointment_start": "2026-09-01T10:00:00Z", "appointment_end": "2026-09-01T10:30:00Z"}, ""},
		{"cancel a past booking", past, map[string]any{"status": "cancelled"}, "booking actions"},
		{"moving start past the end", past, map[string]any{"appointment_start": "2026-10-01T10:00:00Z"}, "must be after"},
		{"moving end before the start", past, map[string]any{"appointment_end": "2026-09-01T09:00:00Z"}, "must be after"},
		{"reschedule into the past", past, map[string]any{"appointment_start": "2026-09-20T08:00:00Z", "appointment_end": "2026-09-20T09:00:00Z"}, "cannot be in the past"},
		{"reschedule to a later day", past, map[string]any{"appointment_start": "2026-10-01T08:00:00Z", "appointment_end": "2026-10-01T09:00:00Z"}, ""},
		{"record a completed visit in the past", past, map[string]any{"status": "completed", "appointment_start": "2026-09-20T08:00:00Z", "appointment_end": "2026-09-20T09:00:00Z"}, ""},
		{"complete a visit before it starts", past, map[string]any{"status": "completed", "appointment_start": "2026-10-01T08:00:00Z", "appointment_end": "2026-10-01T09:00:00Z"}, "after it starts"},
		{"notes on a no-show", noShow, map[string]any{"description": "late"}, ""},
		{"moving a no-show before it happened", noShow, map[string]any{"appointment_start": "2026-10-02T10:00:00Z", "appointment_end": "2026-10-02T10:30:00Z"}, "only be marked no-show after"},
		{"marking a future appointment no-show", past, map[string]any{"status": "no_show", "appointment_start": "2026-10-01T08:00:00Z", "appointment_end": "2026-10-01T09:00:00Z"}, "booking actions"},
		{"date-only value in the patch", past, map[string]any{"appointment_start": "2026-10-01"}, "RFC 3339"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := svc.ValidateAppointmentUpdate(ctx, tt.stored["id"].(string), merged(tt.stored, tt.patch))
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestValidateAppointmentCreateTiming(t *testing.T) {
	ctx := context.Background()
	svc := scheduleService()
	tests := []struct {
		name    string
		status  string
		start   string
		wantErr string
	}{
		{"future scheduled", "scheduled", "2026-09-26T09:00:00Z", ""},
		{"walk-in confirmed", "confirmed", "2026-09-25T11:50:00Z", "booking actions"},
		{"past scheduled", "scheduled", "2026-09-24T09:00:00Z", "cannot be in the past"},
		{"past draft", "draft", "2026-09-25T11:00:00Z", "cannot be in the past"},
		{"past completed record", "completed", "2026-09-20T09:00:00Z", ""},
		{"future completed record", "completed", "2026-09-26T09:00:00Z", "after it starts"},
		{"past no-show record", "no_show", "2026-09-20T09:00:00Z", "booking actions"},
		{"future no-show", "no_show", "2026-09-25T11:50:00Z", "booking actions"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := svc.ValidateAppointmentCreate(ctx, map[string]any{"status": tt.status, "appointment_start": tt.start})
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestAnInactiveBookingServiceCannotTakeANewSlot(t *testing.T) {
	ctx := context.Background()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("BookingService", map[string]any{"id": "retired-service", "status": "inactive"})
	start := scheduleNow.Add(time.Hour)
	draft := map[string]any{"id": "draft", "status": "draft", "service_id": "retired-service", "appointment_start": start}
	scheduled := map[string]any{"id": "existing", "status": "scheduled", "service_id": "retired-service", "appointment_start": start}
	repo.Seed("Appointment", draft, scheduled)
	svc := New(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(repo), Clock: pluginkit.FixedClock{Fixed: scheduleNow},
	}))
	if err := svc.ValidateAppointmentCreate(ctx, scheduled); err == nil || !strings.Contains(err.Error(), "active booking service") {
		t.Fatalf("booking an inactive service: %v", err)
	}
	confirm := map[string]any{"id": draft["id"], "status": "confirmed", "service_id": draft["service_id"], "appointment_start": start}
	if err := svc.ValidateAppointmentUpdate(crud.WithLifecyclePersist(ctx), "draft", confirm); err == nil || !strings.Contains(err.Error(), "active booking service") {
		t.Fatalf("claiming a slot for a draft with an inactive service: %v", err)
	}
	note := map[string]any{"id": scheduled["id"], "status": "scheduled", "service_id": scheduled["service_id"], "appointment_start": start, "notes": "Call ahead"}
	if err := svc.ValidateAppointmentUpdate(ctx, "existing", note); err != nil {
		t.Fatalf("adding a note to a previously scheduled visit: %v", err)
	}
	note["appointment_start"] = start.Add(time.Hour)
	if err := svc.ValidateAppointmentUpdate(ctx, "existing", note); err == nil || !strings.Contains(err.Error(), "active booking service") {
		t.Fatalf("rescheduling with an inactive service: %v", err)
	}
}

func TestValidateAppointmentUpdateMergedDocument(t *testing.T) {
	ctx := context.Background()
	svc := scheduleService()
	stored := time.Date(2026, 9, 25, 13, 0, 0, 0, time.UTC)

	// Merged documents carry the stored row's time.Time values.
	if err := svc.ValidateAppointmentUpdate(ctx, "", map[string]any{
		"status": "no_show", "appointment_start": stored,
	}); err == nil {
		t.Fatal("no-show of an appointment that has not started must fail")
	}
	if err := svc.ValidateAppointmentUpdate(ctx, "", map[string]any{
		"status": "confirmed", "appointment_start": stored, "appointment_end": "2026-09-25T12:30:00Z",
	}); err == nil {
		t.Fatal("moving end before the stored start must fail")
	}
	// Without a readable stored row a past start counts as moved.
	if err := svc.ValidateAppointmentUpdate(ctx, "", map[string]any{
		"status": "confirmed", "appointment_start": time.Date(2026, 9, 1, 9, 0, 0, 0, time.UTC), "description": "x",
	}); err == nil || !strings.Contains(err.Error(), "booking actions") {
		t.Fatalf("confirming without a stored row: %v", err)
	}
}

func TestMarkNoShowRequiresStartedAppointment(t *testing.T) {
	for _, tc := range []struct {
		start string
		ok    bool
	}{
		{"2026-09-25T11:30:00Z", true},
		{"2026-09-25T11:50:00Z", false},
		{"2026-09-26T09:00:00Z", false},
		{"", false},
	} {
		appt := map[string]any{"id": "a-1", "status": "confirmed"}
		if tc.start != "" {
			appt["appointment_start"] = tc.start
		}
		deps, _ := depstest.Stored(t, "Appointment", appt)
		deps.Clock = pluginkit.FixedClock{Fixed: scheduleNow}
		reg := functions.NewRegistry()
		RegisterFunctions(reg, New(deps))
		_, err := reg.Dispatch(context.Background(), "markNoShow", json.RawMessage(`{"id":"a-1"}`))
		if tc.ok && err != nil {
			t.Fatalf("start %q: unexpected error %v", tc.start, err)
		}
		if !tc.ok && err == nil {
			t.Fatalf("start %q: expected no-show to be rejected", tc.start)
		}
	}
}
