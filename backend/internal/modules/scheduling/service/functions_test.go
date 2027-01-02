package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	schedulingtypes "github.com/LinearBits/linear-erp/internal/modules/scheduling/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

const (
	tTenant  = "t1"
	tCompany = "c1"
)

var fixedNow = time.Date(2026, 6, 3, 12, 0, 0, 0, time.UTC)

type fixture struct {
	repo *testutil.MockEntityRepository
	svc  *Service
	ctx  context.Context
	// access is what the caller's role may do; everything by default.
	access *roleAccess
}

// roleAccess is the caller's role as the authorization port answers for it:
// every permission but the denied ones, and a data scope type.
type roleAccess struct {
	authztest.DenyAll
	denied map[string]bool
	scope  string
}

// CheckPermission denies a resource ("employee") or one action on it
// ("employee:edit").
func (a *roleAccess) CheckPermission(_ context.Context, resource, action string) error {
	resource = strings.ToLower(resource)
	if a.denied[resource] || a.denied[resource+":"+strings.ToLower(action)] {
		return apperr.Forbidden("denied " + resource)
	}
	return nil
}

func (a *roleAccess) DataScopeType(context.Context, string) string { return a.scope }

// newFixture seeds a draft schedule "sch-draft" (Jun 1-7 2026, UTC), a
// published one "sch-pub", a cancelled one "sch-cancel" and three employees.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.ListFilterFunc = rangeAwareFilter
	schedule := func(id, status string) map[string]any {
		return map[string]any{"id": id, "tenant_id": tTenant, "company_id": tCompany, "name": id, "status": status,
			"start_date": "2026-06-01", "end_date": "2026-06-07", "timezone": "UTC"}
	}
	repo.Seed("Schedule", schedule("sch-draft", "draft"), schedule("sch-pub", "published"), schedule("sch-cancel", "cancelled"))
	repo.Seed("Employee",
		map[string]any{"id": "emp-1", "tenant_id": tTenant, "company_id": tCompany, "status": "active"},
		map[string]any{"id": "emp-gone", "tenant_id": tTenant, "company_id": tCompany, "employment_status": "terminated"},
		map[string]any{"id": "emp-other", "tenant_id": tTenant, "company_id": "c2", "status": "active"},
	)
	repo.Seed("Company", map[string]any{"id": tCompany, "tenant_id": tTenant, "timezone": "Africa/Cairo"})
	reg := pluginkit.NewServiceRegistry()
	access := &roleAccess{denied: map[string]bool{}, scope: "company"}
	pluginkit.RegisterCapability(reg, pluginkit.AuthorizationCapability, plugincaps.AuthorizationPort(access))
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: reg, TxMgr: testutil.NoOpTxManager{}, Clock: pluginkit.FixedClock{Fixed: fixedNow}}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: tTenant, CompanyID: tCompany, UserID: "u1", EmployeeID: "emp-1"})
	return &fixture{repo: repo, svc: svc, ctx: ctx, access: access}
}

func (f *fixture) seedShift(id, schedule, employee, status, start, end string) {
	f.repo.Seed("Shift", map[string]any{"id": id, "tenant_id": tTenant, "company_id": tCompany, "schedule_id": schedule,
		"employee_id": employee, "status": status, "shift_start": start, "shift_end": end})
}

func (f *fixture) get(t *testing.T, entity, id string) map[string]any {
	t.Helper()
	row, err := f.repo.Get(f.ctx, entity, id)
	if err != nil {
		t.Fatalf("get %s %s: %v", entity, id, err)
	}
	return row
}

// rangeAwareFilter mirrors the repository's equality and range filters.
func rangeAwareFilter(_ string, filters map[string]any, items []map[string]any) []map[string]any {
	var out []map[string]any
	for _, item := range items {
		match := true
		for k, v := range filters {
			if strings.HasPrefix(k, "__") || k == "include_archived" {
				continue
			}
			got := conv.AsString(item[k])
			if ops, ok := v.(map[string]any); ok {
				if lo, ok := ops["$gt"]; ok && got <= conv.AsString(lo) {
					match = false
				}
				if lo, ok := ops["$gte"]; ok && got < conv.AsString(lo) {
					match = false
				}
				if hi, ok := ops["$lt"]; ok && got >= conv.AsString(hi) {
					match = false
				}
				continue
			}
			if got != conv.AsString(v) {
				match = false
			}
		}
		if match {
			out = append(out, item)
		}
	}
	return out
}

func newShiftDoc(schedule, employee, start, end string) map[string]any {
	return map[string]any{"schedule_id": schedule, "employee_id": employee, "shift_start": start, "shift_end": end}
}

func assertCode(t *testing.T, err error, want apperr.Code) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected %s error, got nil", want)
	}
	if got := apperr.ToCode(err); got != want {
		t.Fatalf("expected %s error, got %s: %v", want, got, err)
	}
}

func TestPluginSpecFunctionsMatchRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	spec := schedulingtypes.PluginSpec()
	for _, fn := range spec.Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in PluginSpec but not registered", fn)
		}
		p, _ := reg.GetPermission(fn)
		if !p.AllowAll && (p.Resource == "" || p.Action == "") {
			t.Fatalf("function %q has no permission policy", fn)
		}
	}
}

func TestShiftCreate(t *testing.T) {
	tests := []struct {
		name       string
		doc        map[string]any
		wantCode   apperr.Code
		wantStatus string
	}{
		{"draft schedule gives a draft shift", newShiftDoc("sch-draft", "emp-1", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z"), "", "draft"},
		{"published schedule gives a published shift", newShiftDoc("sch-pub", "emp-1", "2026-06-02T09:00:00+03:00", "2026-06-02T17:00:00+03:00"), "", "published"},
		{"overnight shift on the last day", newShiftDoc("sch-draft", "emp-1", "2026-06-07T22:00:00Z", "2026-06-08T06:00:00Z"), "", "draft"},
		{"cancelled schedule", newShiftDoc("sch-cancel", "emp-1", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z"), apperr.CodeConflict, ""},
		{"unknown schedule", newShiftDoc("sch-none", "emp-1", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z"), apperr.CodeValidation, ""},
		{"starts before the schedule", newShiftDoc("sch-draft", "emp-1", "2026-05-31T23:00:00Z", "2026-06-01T07:00:00Z"), apperr.CodeValidation, ""},
		{"starts after the schedule", newShiftDoc("sch-draft", "emp-1", "2026-06-08T00:00:00Z", "2026-06-08T08:00:00Z"), apperr.CodeValidation, ""},
		{"end before start", newShiftDoc("sch-draft", "emp-1", "2026-06-02T17:00:00Z", "2026-06-02T09:00:00Z"), apperr.CodeValidation, ""},
		{"longer than a day", newShiftDoc("sch-draft", "emp-1", "2026-06-02T08:00:00Z", "2026-06-03T09:00:00Z"), apperr.CodeValidation, ""},
		{"no timezone offset", newShiftDoc("sch-draft", "emp-1", "2026-06-02T09:00", "2026-06-02T17:00"), apperr.CodeValidation, ""},
		{"employee of another company", newShiftDoc("sch-draft", "emp-other", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z"), apperr.CodeValidation, ""},
		{"terminated employee", newShiftDoc("sch-draft", "emp-gone", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z"), apperr.CodeValidation, ""},
		{"unknown employee", newShiftDoc("sch-draft", "emp-none", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z"), apperr.CodeValidation, ""},
		{"missing employee", newShiftDoc("sch-draft", " ", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z"), apperr.CodeValidation, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			doc := tc.doc
			doc["status"] = "published" // a client status is always replaced
			err := NormalizeShiftCreate(f.ctx, doc)
			if err == nil {
				err = f.svc.BeforeShiftCreate(f.ctx, doc)
			}
			if tc.wantCode != "" {
				assertCode(t, err, tc.wantCode)
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if doc["status"] != tc.wantStatus {
				t.Fatalf("status = %v, want %s", doc["status"], tc.wantStatus)
			}
		})
	}
}

func TestShiftCreate_StoresUTC(t *testing.T) {
	f := newFixture(t)
	doc := newShiftDoc("sch-draft", "emp-1", "2026-06-02T09:00:00+03:00", "2026-06-02T17:00:00+03:00")
	if err := NormalizeShiftCreate(f.ctx, doc); err != nil {
		t.Fatal(err)
	}
	if doc["shift_start"] != "2026-06-02T06:00:00Z" || doc["shift_end"] != "2026-06-02T14:00:00Z" {
		t.Fatalf("times not normalized to UTC: %v %v", doc["shift_start"], doc["shift_end"])
	}
}

func TestShiftCreate_ScheduleTimezoneBoundsTheDays(t *testing.T) {
	f := newFixture(t)
	f.repo.Seed("Schedule", map[string]any{"id": "sch-cairo", "tenant_id": tTenant, "company_id": tCompany, "status": "draft",
		"start_date": "2026-06-01", "end_date": "2026-06-07", "timezone": "Africa/Cairo"})
	// 22:30Z on May 31 is 01:30 on June 1 in Cairo (UTC+3): inside the schedule.
	inside := newShiftDoc("sch-cairo", "emp-1", "2026-05-31T22:30:00Z", "2026-06-01T06:30:00Z")
	if err := f.svc.BeforeShiftCreate(f.ctx, inside); err != nil {
		t.Fatalf("shift on June 1 Cairo time rejected: %v", err)
	}
	// 21:30Z on June 7 is 00:30 on June 8 in Cairo: outside.
	outside := newShiftDoc("sch-cairo", "emp-1", "2026-06-07T21:30:00Z", "2026-06-08T05:30:00Z")
	assertCode(t, f.svc.BeforeShiftCreate(f.ctx, outside), apperr.CodeValidation)
}

func TestShiftUpdate(t *testing.T) {
	tests := []struct {
		name     string
		shiftID  string
		patch    map[string]any
		wantCode apperr.Code
	}{
		{"edit a draft shift", "sh-draft", map[string]any{"shift_end": "2026-06-02T18:00:00Z"}, ""},
		{"edit a published shift", "sh-pub", map[string]any{"shift_start": "2026-06-02T10:00:00Z"}, ""},
		{"move to another schedule", "sh-draft", map[string]any{"schedule_id": "sch-pub"}, apperr.CodeValidation},
		{"client status change", "sh-draft", map[string]any{"status": "published"}, apperr.CodeValidation},
		{"edit a cancelled shift", "sh-cancel", map[string]any{"role": "cashier"}, apperr.CodeConflict},
		{"reassign to another company's employee", "sh-draft", map[string]any{"employee_id": "emp-other"}, apperr.CodeValidation},
		{"end before start", "sh-draft", map[string]any{"shift_end": "2026-06-02T08:00:00Z"}, apperr.CodeValidation},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.seedShift("sh-draft", "sch-draft", "emp-1", "draft", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z")
			f.seedShift("sh-pub", "sch-pub", "emp-1", "published", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z")
			f.seedShift("sh-cancel", "sch-pub", "emp-1", "cancelled", "2026-06-03T09:00:00Z", "2026-06-03T17:00:00Z")
			if err := NormalizeShiftUpdate(f.ctx, tc.patch); err != nil {
				assertCode(t, err, tc.wantCode)
				return
			}
			doc := f.get(t, "Shift", tc.shiftID)
			for k, v := range tc.patch {
				doc[k] = v
			}
			err := f.svc.BeforeShiftUpdate(f.ctx, tc.shiftID, doc)
			if tc.wantCode != "" {
				assertCode(t, err, tc.wantCode)
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestShiftDelete(t *testing.T) {
	f := newFixture(t)
	f.seedShift("sh-draft", "sch-draft", "emp-1", "draft", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z")
	f.seedShift("sh-pub", "sch-pub", "emp-1", "published", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z")
	if err := f.svc.BeforeShiftDelete(f.ctx, "sh-draft"); err != nil {
		t.Fatalf("draft shift delete rejected: %v", err)
	}
	assertCode(t, f.svc.BeforeShiftDelete(f.ctx, "sh-pub"), apperr.CodeConflict)
}

func TestScheduleCreate(t *testing.T) {
	tests := []struct {
		name     string
		data     map[string]any
		wantCode apperr.Code
		wantTZ   string
	}{
		{"defaults to the company timezone", map[string]any{"name": " Week 23 ", "start_date": "2026-06-01", "end_date": "2026-06-07"}, "", "Africa/Cairo"},
		{"explicit timezone", map[string]any{"name": "W", "start_date": "2026-06-01", "end_date": "2026-06-01", "timezone": "Europe/Berlin"}, "", "Europe/Berlin"},
		{"unknown timezone", map[string]any{"name": "W", "start_date": "2026-06-01", "end_date": "2026-06-07", "timezone": "Mars/Base"}, apperr.CodeValidation, ""},
		{"end before start", map[string]any{"name": "W", "start_date": "2026-06-07", "end_date": "2026-06-01"}, apperr.CodeValidation, ""},
		{"missing dates", map[string]any{"name": "W"}, apperr.CodeValidation, ""},
		{"missing name", map[string]any{"start_date": "2026-06-01", "end_date": "2026-06-07"}, apperr.CodeValidation, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.data["status"] = "published"
			tc.data["published_at"] = "2026-06-01T00:00:00Z"
			err := f.svc.NormalizeScheduleCreate(f.ctx, tc.data)
			if tc.wantCode != "" {
				assertCode(t, err, tc.wantCode)
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.data["status"] != "draft" || tc.data["published_at"] != nil {
				t.Fatalf("new schedule must be an unpublished draft: %v", tc.data)
			}
			if tc.data["timezone"] != tc.wantTZ {
				t.Fatalf("timezone = %v, want %s", tc.data["timezone"], tc.wantTZ)
			}
		})
	}
}

func TestScheduleUpdate(t *testing.T) {
	tests := []struct {
		name     string
		id       string
		patch    map[string]any
		wantCode apperr.Code
	}{
		{"rename a draft", "sch-draft", map[string]any{"name": "Renamed"}, ""},
		{"rename a published schedule", "sch-pub", map[string]any{"name": "Renamed"}, ""},
		{"extend the dates", "sch-draft", map[string]any{"end_date": "2026-06-14"}, ""},
		{"shrink past a shift", "sch-draft", map[string]any{"end_date": "2026-06-04"}, apperr.CodeValidation},
		{"client publish", "sch-draft", map[string]any{"status": "published"}, apperr.CodeValidation},
		{"edit a cancelled schedule", "sch-cancel", map[string]any{"name": "Again"}, apperr.CodeConflict},
		{"blank timezone", "sch-draft", map[string]any{"timezone": ""}, apperr.CodeValidation},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.seedShift("sh-late", "sch-draft", "emp-1", "draft", "2026-06-06T09:00:00Z", "2026-06-06T17:00:00Z")
			if err := NormalizeScheduleUpdate(f.ctx, tc.patch); err != nil {
				assertCode(t, err, tc.wantCode)
				return
			}
			doc := f.get(t, "Schedule", tc.id)
			for k, v := range tc.patch {
				doc[k] = v
			}
			err := f.svc.BeforeScheduleUpdate(f.ctx, tc.id, doc)
			if tc.wantCode != "" {
				assertCode(t, err, tc.wantCode)
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestScheduleDelete(t *testing.T) {
	f := newFixture(t)
	if err := f.svc.BeforeScheduleDelete(f.ctx, "sch-draft"); err != nil {
		t.Fatalf("draft schedule delete rejected: %v", err)
	}
	assertCode(t, f.svc.BeforeScheduleDelete(f.ctx, "sch-pub"), apperr.CodeConflict)
	assertCode(t, f.svc.BeforeScheduleDelete(f.ctx, "sch-cancel"), apperr.CodeConflict)
}

func TestPublishSchedule(t *testing.T) {
	f := newFixture(t)
	f.seedShift("sh-1", "sch-draft", "emp-1", "draft", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z")
	f.seedShift("sh-2", "sch-draft", "emp-1", "draft", "2026-06-03T09:00:00Z", "2026-06-03T17:00:00Z")
	f.seedShift("sh-x", "sch-draft", "emp-1", "cancelled", "2026-06-04T09:00:00Z", "2026-06-04T17:00:00Z")

	out, err := f.svc.PublishSchedule(f.ctx, "sch-draft")
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if out["status"] != "published" || out["published_at"] != fixedNow {
		t.Fatalf("schedule not published: %v", out)
	}
	for id, want := range map[string]string{"sh-1": "published", "sh-2": "published", "sh-x": "cancelled"} {
		if got := f.get(t, "Shift", id)["status"]; got != want {
			t.Fatalf("shift %s status = %v, want %s", id, got, want)
		}
	}

	// Idempotent: a second publish (a retried request) changes nothing.
	again, err := f.svc.PublishSchedule(f.ctx, "sch-draft")
	if err != nil || again["published_at"] != fixedNow {
		t.Fatalf("republish: %v %v", again, err)
	}
}

func TestPublishSchedule_Rejects(t *testing.T) {
	tests := []struct {
		name     string
		schedule string
		seed     func(f *fixture)
		wantCode apperr.Code
	}{
		{"no shifts", "sch-draft", func(*fixture) {}, apperr.CodeValidation},
		{"cancelled schedule", "sch-cancel", func(*fixture) {}, apperr.CodeConflict},
		{"unknown schedule", "sch-none", func(*fixture) {}, apperr.CodeNotFound},
		{"employee terminated after the shift was planned", "sch-draft", func(f *fixture) {
			f.seedShift("sh-1", "sch-draft", "emp-gone", "draft", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z")
		}, apperr.CodeValidation},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.seed(f)
			_, err := f.svc.PublishSchedule(f.ctx, tc.schedule)
			assertCode(t, err, tc.wantCode)
			if tc.schedule == "sch-draft" && f.get(t, "Schedule", "sch-draft")["status"] != "draft" {
				t.Fatal("a rejected publish changed the schedule")
			}
		})
	}
}

func TestCancelSchedule(t *testing.T) {
	f := newFixture(t)
	f.seedShift("sh-1", "sch-pub", "emp-1", "published", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z")
	out, err := f.svc.CancelSchedule(f.ctx, "sch-pub")
	if err != nil || out["status"] != "cancelled" {
		t.Fatalf("cancel: %v %v", out, err)
	}
	if got := f.get(t, "Shift", "sh-1")["status"]; got != "cancelled" {
		t.Fatalf("shift status = %v, want cancelled", got)
	}
	if _, err := f.svc.CancelSchedule(f.ctx, "sch-pub"); err != nil {
		t.Fatalf("second cancel must be a no-op: %v", err)
	}
}

func TestCancelShift(t *testing.T) {
	f := newFixture(t)
	f.seedShift("sh-draft", "sch-draft", "emp-1", "draft", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z")
	f.seedShift("sh-pub", "sch-pub", "emp-1", "published", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z")

	_, err := f.svc.CancelShift(f.ctx, "sh-draft")
	assertCode(t, err, apperr.CodeConflict)

	out, err := f.svc.CancelShift(f.ctx, "sh-pub")
	if err != nil || out["status"] != "cancelled" {
		t.Fatalf("cancel shift: %v %v", out, err)
	}
	if _, err := f.svc.CancelShift(f.ctx, "sh-pub"); err != nil {
		t.Fatalf("second cancel must be a no-op: %v", err)
	}
	if got := f.get(t, "Schedule", "sch-pub")["status"]; got != "published" {
		t.Fatalf("cancelling one shift changed the schedule: %v", got)
	}
}

func TestMyShifts(t *testing.T) {
	f := newFixture(t)
	f.seedShift("mine-late", "sch-pub", "emp-1", "published", "2026-06-05T09:00:00Z", "2026-06-05T17:00:00Z")
	f.seedShift("mine-early", "sch-pub", "emp-1", "published", "2026-06-04T09:00:00Z", "2026-06-04T17:00:00Z")
	f.seedShift("mine-draft", "sch-draft", "emp-1", "draft", "2026-06-04T09:00:00Z", "2026-06-04T17:00:00Z")
	f.seedShift("mine-cancelled", "sch-pub", "emp-1", "cancelled", "2026-06-06T09:00:00Z", "2026-06-06T17:00:00Z")
	f.seedShift("mine-old", "sch-pub", "emp-1", "published", "2026-05-01T09:00:00Z", "2026-05-01T17:00:00Z")
	f.seedShift("colleague", "sch-pub", "emp-2", "published", "2026-06-04T09:00:00Z", "2026-06-04T17:00:00Z")

	got, err := f.svc.MyShifts(f.ctx, MyShiftsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, row := range got {
		ids = append(ids, conv.AsString(row["id"]))
	}
	if strings.Join(ids, ",") != "mine-early,mine-late" {
		t.Fatalf("my shifts = %v", ids)
	}

	none, err := f.svc.MyShifts(tenant.WithScope(context.Background(), tenant.Scope{TenantID: tTenant, CompanyID: tCompany, UserID: "admin"}), MyShiftsRequest{})
	if err != nil || len(none) != 0 {
		t.Fatalf("a user with no employee record has no shifts: %v %v", none, err)
	}
	_, err = f.svc.MyShifts(context.Background(), MyShiftsRequest{})
	assertCode(t, err, apperr.CodeForbidden)
}

// A user who works in a second company signs in with the employee of their
// home company in the session; their shifts here are those of their own
// record in this company.
func TestMyShifts_UsesTheCallersRecordInThisCompany(t *testing.T) {
	f := newFixture(t)
	f.repo.Seed("Employee", map[string]any{"id": "emp-here", "tenant_id": tTenant, "company_id": tCompany, "user_id": "u-two"})
	f.seedShift("here", "sch-pub", "emp-here", "published", "2026-06-04T09:00:00Z", "2026-06-04T17:00:00Z")
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: tTenant, CompanyID: tCompany, UserID: "u-two", EmployeeID: "emp-home"})

	got, err := f.svc.MyShifts(ctx, MyShiftsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || conv.AsString(got[0]["id"]) != "here" {
		t.Fatalf("my shifts = %v, want the shift of the caller's record in this company", got)
	}
}

func TestMyShifts_UsesCompanyDayAndIncludesOvernightShifts(t *testing.T) {
	f := newFixture(t)
	f.seedShift("ends-at-opening", "sch-pub", "emp-1", "published", "2026-06-03T18:00:00Z", "2026-06-03T21:00:00Z")
	f.seedShift("overnight", "sch-pub", "emp-1", "published", "2026-06-03T20:00:00Z", "2026-06-04T06:00:00Z")
	f.seedShift("at-end", "sch-pub", "emp-1", "published", "2026-06-04T21:00:00Z", "2026-06-05T02:00:00Z")
	got, err := f.svc.MyShifts(f.ctx, MyShiftsRequest{From: "2026-06-04", To: "2026-06-05"})
	if err != nil || len(got) != 1 || got[0]["id"] != "overnight" {
		t.Fatalf("my shifts = %v, %v; want overnight", got, err)
	}
}

func TestMyShiftsRange(t *testing.T) {
	tests := []struct {
		name     string
		req      MyShiftsRequest
		from, to string
		wantErr  bool
	}{
		{"default window", MyShiftsRequest{}, "2026-06-02", "2026-06-16", false},
		{"explicit window", MyShiftsRequest{From: "2026-07-01", To: "2026-08-01"}, "2026-07-01", "2026-08-01", false},
		{"from only", MyShiftsRequest{From: "2026-07-01"}, "2026-07-01", "2026-07-15", false},
		{"to before from", MyShiftsRequest{From: "2026-07-02", To: "2026-07-01"}, "", "", true},
		{"too long", MyShiftsRequest{From: "2026-01-01", To: "2026-06-01"}, "", "", true},
		{"bad date", MyShiftsRequest{From: "July"}, "", "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			from, to, err := myShiftsRange(tc.req, fixedNow)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if from.Format(entityplugin.DateOnlyLayout) != tc.from || to.Format(entityplugin.DateOnlyLayout) != tc.to {
				t.Fatalf("range = %s..%s, want %s..%s", from.Format(entityplugin.DateOnlyLayout), to.Format(entityplugin.DateOnlyLayout), tc.from, tc.to)
			}
		})
	}
}

func TestPublishScheduleFunction_StrictPayload(t *testing.T) {
	f := newFixture(t)
	reg := functions.NewRegistry()
	RegisterFunctions(reg, f.svc)
	// A client-supplied status or shift list is not part of the contract.
	raw, _ := json.Marshal(map[string]any{"id": "sch-draft", "status": "published"})
	if _, err := reg.Dispatch(f.ctx, "publishSchedule", raw); err == nil {
		t.Fatal("publishSchedule accepted a client status")
	}
	raw, _ = json.Marshal(map[string]any{"id": "sch-draft", "shifts": []any{}})
	if _, err := reg.Dispatch(f.ctx, "publishSchedule", raw); err == nil {
		t.Fatal("publishSchedule accepted a client shift list")
	}
	f.seedShift("s-1", "sch-draft", "emp-1", "draft", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z")
	out, err := reg.Dispatch(f.ctx, "publishSchedule", json.RawMessage(`{"id":"sch-draft"}`))
	if err != nil {
		t.Fatalf("publishSchedule: %v", err)
	}
	if m, _ := out.(map[string]any); m["status"] != "published" {
		t.Fatalf("publishSchedule result = %#v", out)
	}
}

func TestOnEmployeeTerminated_CancelsFutureShifts(t *testing.T) {
	f := newFixture(t)
	if _, err := f.repo.Update(f.ctx, "Employee", "emp-1", map[string]any{"employment_status": "terminated"}); err != nil {
		t.Fatal(err)
	}
	f.seedShift("past", "sch-pub", "emp-1", "published", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z")
	f.seedShift("future-pub", "sch-pub", "emp-1", "published", "2026-06-05T09:00:00Z", "2026-06-05T17:00:00Z")
	f.seedShift("future-draft", "sch-draft", "emp-1", "draft", "2026-06-06T09:00:00Z", "2026-06-06T17:00:00Z")
	f.seedShift("colleague", "sch-pub", "emp-2", "published", "2026-06-05T09:00:00Z", "2026-06-05T17:00:00Z")
	evt := events.Event{Type: events.EmployeeTerminated, TenantID: tTenant, CompanyID: tCompany, EntityID: "emp-1", Timestamp: fixedNow}
	for i := 0; i < 2; i++ { // redelivery is a no-op
		if err := f.svc.OnEmployeeTerminated(context.Background(), evt); err != nil {
			t.Fatal(err)
		}
	}
	for id, want := range map[string]string{"past": "published", "future-pub": "cancelled", "future-draft": "cancelled", "colleague": "published"} {
		if got := f.get(t, "Shift", id)["status"]; got != want {
			t.Fatalf("shift %s status = %v, want %s", id, got, want)
		}
	}
}

func TestDepartureLeavesTheRosterAlsoWhileSchedulingIsOff(t *testing.T) {
	f := newFixture(t)
	if _, err := f.repo.Update(f.ctx, "Employee", "emp-1", map[string]any{"employment_status": "terminated"}); err != nil {
		t.Fatal(err)
	}
	f.seedShift("future", "sch-pub", "emp-1", "published", "2026-06-05T09:00:00Z", "2026-06-05T17:00:00Z")
	f.svc.deps.PluginEnabled = func(context.Context, string, string) (bool, error) { return false, nil }
	bus := events.NewBus()
	f.svc.RegisterSubscribers(bus)
	bus.Publish(context.Background(), events.Event{Type: events.EmployeeTerminated, TenantID: tTenant, CompanyID: tCompany, EntityID: "emp-1", Timestamp: fixedNow})
	if got := f.get(t, "Shift", "future")["status"]; got != "cancelled" {
		t.Fatalf("shift of somebody who left is %v once scheduling is on again", got)
	}
}

func TestDepartureReconcilesShiftsAtTheCompanyCalendarBoundary(t *testing.T) {
	f := newFixture(t)
	f.seedShift("last-day", "sch-pub", "emp-1", "published", "2026-06-05T20:59:00Z", "2026-06-05T21:00:00Z")
	f.seedShift("after-last-day", "sch-pub", "emp-1", "published", "2026-06-05T21:00:00Z", "2026-06-05T22:00:00Z")
	f.seedShift("after-rehire", "sch-pub", "emp-1", "published", "2026-06-04T22:00:00Z", "2026-06-04T23:00:00Z")
	setEmployment := func(status, lastDay string) {
		t.Helper()
		if _, err := f.repo.Update(f.ctx, "Employee", "emp-1", map[string]any{
			"employment_status": status, "termination_date": lastDay,
		}); err != nil {
			t.Fatal(err)
		}
	}
	assertStatus := func(id, want string) {
		t.Helper()
		if got := f.get(t, "Shift", id)["status"]; got != want {
			t.Errorf("shift %s status = %v, want %s", id, got, want)
		}
	}
	departure := events.Event{Type: events.EmployeeTerminated, TenantID: tTenant, CompanyID: tCompany, EntityID: "emp-1", Timestamp: fixedNow}
	setEmployment("resigned", "2026-06-05")
	if err := f.svc.OnEmployeeTerminated(context.Background(), departure); err != nil {
		t.Fatal(err)
	}
	assertStatus("last-day", "published")
	assertStatus("after-last-day", "cancelled")

	setEmployment("resigned", "2026-06-04")
	if err := f.svc.OnEmployeeTerminated(context.Background(), events.Event{
		Type: events.EmployeeTerminationDateChanged, TenantID: tTenant, CompanyID: tCompany, EntityID: "emp-1", Timestamp: fixedNow,
	}); err != nil {
		t.Fatal(err)
	}
	assertStatus("last-day", "cancelled")
	assertStatus("after-rehire", "cancelled")

	setEmployment("active", "")
	f.seedShift("rehired-assignment", "sch-pub", "emp-1", "published", "2026-06-06T09:00:00Z", "2026-06-06T17:00:00Z")
	if err := f.svc.OnEmployeeTerminated(context.Background(), departure); err != nil {
		t.Fatal(err)
	}
	assertStatus("rehired-assignment", "published")
}

func TestDepartureCutoffIsTheLastCompanyDayNotTheEventInstant(t *testing.T) {
	t.Run("no termination date: the departure's company day is the last", func(t *testing.T) {
		f := newFixture(t)
		if _, err := f.repo.Update(f.ctx, "Employee", "emp-1", map[string]any{"employment_status": "terminated"}); err != nil {
			t.Fatal(err)
		}
		// fixedNow is 15:00 in Cairo; 21:00 UTC is midnight there.
		f.seedShift("same-day", "sch-pub", "emp-1", "published", "2026-06-03T18:00:00Z", "2026-06-03T20:00:00Z")
		f.seedShift("next-day", "sch-pub", "emp-1", "published", "2026-06-03T21:30:00Z", "2026-06-03T23:00:00Z")
		evt := events.Event{Type: events.EmployeeTerminated, TenantID: tTenant, CompanyID: tCompany, EntityID: "emp-1", Timestamp: fixedNow}
		if err := f.svc.OnEmployeeTerminated(context.Background(), evt); err != nil {
			t.Fatal(err)
		}
		for id, want := range map[string]string{"same-day": "published", "next-day": "cancelled"} {
			if got := f.get(t, "Shift", id)["status"]; got != want {
				t.Errorf("shift %s status = %v, want %s", id, got, want)
			}
		}
	})
	t.Run("a late delivery keeps shifts that started before it ran", func(t *testing.T) {
		f := newFixture(t)
		if _, err := f.repo.Update(f.ctx, "Employee", "emp-1", map[string]any{
			"employment_status": "terminated", "termination_date": "2026-06-01",
		}); err != nil {
			t.Fatal(err)
		}
		f.seedShift("started", "sch-pub", "emp-1", "published", "2026-06-03T10:00:00Z", "2026-06-03T14:00:00Z")
		f.seedShift("ahead", "sch-pub", "emp-1", "published", "2026-06-03T13:00:00Z", "2026-06-03T17:00:00Z")
		evt := events.Event{Type: events.EmployeeTerminated, TenantID: tTenant, CompanyID: tCompany, EntityID: "emp-1",
			Timestamp: fixedNow.Add(-4 * time.Hour)}
		if err := f.svc.OnEmployeeTerminated(context.Background(), evt); err != nil {
			t.Fatal(err)
		}
		for id, want := range map[string]string{"started": "published", "ahead": "cancelled"} {
			if got := f.get(t, "Shift", id)["status"]; got != want {
				t.Errorf("shift %s status = %v, want %s", id, got, want)
			}
		}
	})
}

// An employee working out their notice (terminated or resigned with a later
// last day) keeps the shifts up to the end of that day, the company's: they
// are added, edited and published like anyone's; a shift after it is refused.
func TestEmployeeOnNoticeIsScheduledUpToTheLastDay(t *testing.T) {
	// Cairo is UTC+3 in June: 20:00Z is 23:00 on 3 June, 21:30Z is 00:30 on 4 June.
	const lastDayStart, lastDayEnd = "2026-06-03T18:00:00Z", "2026-06-03T20:00:00Z"
	const afterStart, afterEnd = "2026-06-03T21:30:00Z", "2026-06-03T23:00:00Z"
	notice := func(f *fixture) {
		f.repo.Seed("Employee", map[string]any{"id": "emp-leaving", "tenant_id": tTenant, "company_id": tCompany,
			"employment_status": "resigned", "termination_date": "2026-06-03"})
	}
	t.Run("create", func(t *testing.T) {
		f := newFixture(t)
		notice(f)
		if err := f.svc.BeforeShiftCreate(f.ctx, newShiftDoc("sch-draft", "emp-leaving", lastDayStart, lastDayEnd)); err != nil {
			t.Fatalf("a shift on the last day refused: %v", err)
		}
		assertCode(t, f.svc.BeforeShiftCreate(f.ctx, newShiftDoc("sch-draft", "emp-leaving", afterStart, afterEnd)), apperr.CodeValidation)
	})
	t.Run("edit a kept shift", func(t *testing.T) {
		f := newFixture(t)
		notice(f)
		f.seedShift("kept", "sch-pub", "emp-leaving", "published", lastDayStart, lastDayEnd)
		doc := f.get(t, "Shift", "kept")
		doc["role"] = "Cashier"
		if err := f.svc.BeforeShiftUpdate(f.ctx, "kept", doc); err != nil {
			t.Fatalf("editing a shift on the last day refused: %v", err)
		}
		doc["shift_start"], doc["shift_end"] = afterStart, afterEnd
		assertCode(t, f.svc.BeforeShiftUpdate(f.ctx, "kept", doc), apperr.CodeValidation)
	})
	t.Run("publish", func(t *testing.T) {
		f := newFixture(t)
		notice(f)
		f.seedShift("early", "sch-draft", "emp-leaving", "draft", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z")
		f.seedShift("last", "sch-draft", "emp-leaving", "draft", lastDayStart, lastDayEnd)
		if _, err := f.svc.PublishSchedule(f.ctx, "sch-draft"); err != nil {
			t.Fatalf("a schedule keeping the leaver's last shifts refused: %v", err)
		}
		f2 := newFixture(t)
		notice(f2)
		f2.seedShift("early", "sch-draft", "emp-leaving", "draft", "2026-06-02T09:00:00Z", "2026-06-02T17:00:00Z")
		f2.seedShift("after", "sch-draft", "emp-leaving", "draft", afterStart, afterEnd)
		_, err := f2.svc.PublishSchedule(f2.ctx, "sch-draft")
		assertCode(t, err, apperr.CodeValidation)
	})
}

func TestCallerEmployeeID_ScopesToCompanyAndVerifiesFallback(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.ListFilterFunc = rangeAwareFilter
	repo.Seed("Employee",
		map[string]any{"id": "emp-c1", "tenant_id": tTenant, "company_id": "c1", "user_id": "u-multi"},
		map[string]any{"id": "emp-c2", "tenant_id": tTenant, "company_id": "c2", "user_id": "u-multi"},
		map[string]any{"id": "emp-c1-linked", "tenant_id": tTenant, "company_id": "c1"},
		map[string]any{"id": "emp-c1-other", "tenant_id": tTenant, "company_id": "c1", "user_id": "u-someone-else"},
	)
	port := crud.NewCRUDPort(repo)

	for _, tc := range []struct {
		name  string
		scope tenant.Scope
		want  string
	}{
		{"multi-company user in c2 resolves c2 employee", tenant.Scope{TenantID: tTenant, CompanyID: "c2", UserID: "u-multi"}, "emp-c2"},
		{"fallback uses own unlinked-user_id employee in current company", tenant.Scope{TenantID: tTenant, CompanyID: "c1", UserID: "u-new", EmployeeID: "emp-c1-linked"}, "emp-c1-linked"},
		{"fallback rejects another company's employee", tenant.Scope{TenantID: tTenant, CompanyID: "c2", UserID: "u-new", EmployeeID: "emp-c1-linked"}, ""},
		{"fallback rejects another user's employee", tenant.Scope{TenantID: tTenant, CompanyID: "c1", UserID: "u-new", EmployeeID: "emp-c1-other"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := callerEmployeeID(tenant.WithScope(context.Background(), tc.scope), port)
			if err != nil {
				t.Fatalf("callerEmployeeID: %v", err)
			}
			if got != tc.want {
				t.Fatalf("callerEmployeeID = %q, want %q", got, tc.want)
			}
		})
	}
}
