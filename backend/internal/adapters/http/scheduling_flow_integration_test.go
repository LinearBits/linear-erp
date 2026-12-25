//go:build integration

package http_test

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	schedservice "github.com/LinearBits/linear-erp/internal/modules/scheduling/service"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Draft a schedule of shifts, publish it, and read it back as the employee;
// overlapping shifts for one employee are refused by the database, including
// two concurrent writes to different schedules.
func TestSchedulingHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	entityRepo := repository.NewPostgresEntityRepository(db)
	deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db)})
	svc := schedservice.New(deps)
	scheduleCfg := crud.EntityConfigFor("Schedule", "scheduling")
	svc.ConfigureSchedule(&scheduleCfg)
	schedules := crud.RegisterConfiguredEntity(scheduleCfg, deps)
	shiftCfg := crud.EntityConfigFor("Shift", "scheduling")
	svc.ConfigureShift(&shiftCfg)
	shifts := crud.RegisterConfiguredEntity(shiftCfg, deps)
	handler := residualFunctionHandler(t, tenantID, companyID, "scheduling", entityRepo, func(reg *functions.Registry) {
		schedservice.RegisterFunctions(reg, svc)
	})
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-scheduling"})

	empA, empB := "emp-"+uuid.NewString(), "emp-"+uuid.NewString()
	for _, id := range []string{empA, empB} {
		if _, err := db.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, first_name, last_name, full_name, employment_status)
			VALUES ($1, $2, $3, 'Shift', 'Worker', 'Shift Worker', 'active')`, id, tenantID, companyID); err != nil {
			t.Fatalf("seed employee: %v", err)
		}
	}
	var scheduleIDs []string
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = db.Exec(bg, `DELETE FROM shifts WHERE employee_id = ANY($1)`, []string{empA, empB})
		_, _ = db.Exec(bg, `DELETE FROM schedules WHERE id = ANY($1)`, scheduleIDs)
		_, _ = db.Exec(bg, `DELETE FROM employees WHERE id = ANY($1)`, []string{empA, empB})
	})

	newSchedule := func(name string) string {
		t.Helper()
		row, err := schedules.Create(scoped, map[string]any{
			"name": name, "start_date": "2031-03-03", "end_date": "2031-03-09", "timezone": "UTC",
		})
		if err != nil {
			t.Fatalf("create schedule: %v", err)
		}
		if row["status"] != "draft" {
			t.Fatalf("new schedule status = %v, want draft", row["status"])
		}
		id := conv.AsString(row["id"])
		scheduleIDs = append(scheduleIDs, id)
		return id
	}
	addShift := func(schedule, employee, start, end string) (map[string]any, error) {
		return shifts.Create(scoped, map[string]any{
			"schedule_id": schedule, "employee_id": employee, "shift_start": start, "shift_end": end, "role": "cashier",
		})
	}
	wantStatus := func(err error, status int, op string) {
		t.Helper()
		if err == nil {
			t.Fatalf("%s: expected HTTP %d, got success", op, status)
		}
		if got := apperr.HTTPStatus(apperr.Wrap(op, err)); got != status {
			t.Fatalf("%s: HTTP %d, want %d: %v", op, got, status, err)
		}
	}

	week := newSchedule("Week 10")
	first, err := addShift(week, empA, "2031-03-04T09:00:00Z", "2031-03-04T17:00:00Z")
	if err != nil {
		t.Fatalf("first shift: %v", err)
	}
	if first["status"] != "draft" {
		t.Fatalf("shift in a draft schedule: status = %v", first["status"])
	}
	_, err = addShift(week, empA, "2031-03-04T16:00:00Z", "2031-03-04T20:00:00Z")
	wantStatus(err, http.StatusConflict, "overlapping shift")
	if _, err := addShift(week, empA, "2031-03-04T17:00:00Z", "2031-03-04T21:00:00Z"); err != nil {
		t.Fatalf("back-to-back shift: %v", err)
	}

	// Two schedules lock different rows, so only the exclusion constraint
	// stands between two concurrent overlapping shifts of one employee.
	other := newSchedule("Week 10 (store B)")
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, schedule := range []string{week, other} {
		wg.Add(1)
		go func(i int, schedule string) {
			defer wg.Done()
			_, errs[i] = addShift(schedule, empB, "2031-03-05T09:00:00Z", "2031-03-05T17:00:00Z")
		}(i, schedule)
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("concurrent overlapping shifts: exactly one must succeed, got %v / %v", errs[0], errs[1])
	}
	for _, err := range errs {
		if err != nil {
			wantStatus(err, http.StatusConflict, "concurrent overlapping shift")
		}
	}

	published := decodeFunctionData(t, doFunctionPostIT(t, handler, "/publishSchedule",
		map[string]any{"id": week}), "publishSchedule")
	if published["status"] != "published" || published["published_at"] == nil {
		t.Fatalf("publishSchedule: %v", published)
	}
	again := decodeFunctionData(t, doFunctionPostIT(t, handler, "/publishSchedule",
		map[string]any{"id": week}), "publishSchedule (retry)")
	if again["published_at"] != published["published_at"] {
		t.Fatalf("a retried publish changed published_at: %v -> %v", published["published_at"], again["published_at"])
	}
	stored, err := shifts.Get(scoped, conv.AsString(first["id"]))
	if err != nil || stored["status"] != "published" {
		t.Fatalf("shift after publish: %v %v", stored, err)
	}

	asEmployee := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "00000000-0000-4000-8000-000000000501", EmployeeID: empA})
	mine, err := svc.MyShifts(asEmployee, schedservice.MyShiftsRequest{From: "2031-03-03", To: "2031-03-10"})
	if err != nil || len(mine) != 2 {
		t.Fatalf("employee A's published shifts: %v %v", mine, err)
	}
	outside, err := svc.MyShifts(asEmployee, schedservice.MyShiftsRequest{From: "2031-03-05", To: "2031-03-10"})
	if err != nil || len(outside) != 0 {
		t.Fatalf("shifts outside the requested range: %v %v", outside, err)
	}

	// Published shifts are cancelled, not deleted; cancelling frees the slot,
	// and a shift added to a published schedule is published at once.
	wantStatus(shifts.Delete(scoped, conv.AsString(first["id"])), http.StatusConflict, "delete published shift")
	cancelled := decodeFunctionData(t, doFunctionPostIT(t, handler, "/cancelShift",
		map[string]any{"id": first["id"]}), "cancelShift")
	if cancelled["status"] != "cancelled" {
		t.Fatalf("cancelShift: %v", cancelled)
	}
	replacement, err := addShift(week, empA, "2031-03-04T10:00:00Z", "2031-03-04T16:00:00Z")
	if err != nil || replacement["status"] != "published" {
		t.Fatalf("shift added to a published schedule: %v %v", replacement, err)
	}
	_, err = schedules.Update(scoped, week, map[string]any{"status": "draft"})
	wantStatus(err, http.StatusUnprocessableEntity, "client status change")

	// Deleting a draft schedule takes its shifts with it.
	var draftShiftID string
	rows, _, err := shifts.List(scoped, map[string]any{"schedule_id": other}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) == 1 {
		draftShiftID = conv.AsString(rows[0]["id"])
	}
	if err := schedules.Delete(scoped, other); err != nil {
		t.Fatalf("delete draft schedule: %v", err)
	}
	if draftShiftID != "" {
		if _, err := shifts.Get(scoped, draftShiftID); !apperr.IsNotFound(err) {
			t.Fatalf("shift of a deleted schedule survived: %v", err)
		}
	}
	wantStatus(schedules.Delete(scoped, week), http.StatusConflict, "delete published schedule")

	cancelledSchedule := decodeFunctionData(t, doFunctionPostIT(t, handler, "/cancelSchedule",
		map[string]any{"id": week}), "cancelSchedule")
	if cancelledSchedule["status"] != "cancelled" {
		t.Fatalf("cancelSchedule: %v", cancelledSchedule)
	}
	if left, err := svc.MyShifts(asEmployee, schedservice.MyShiftsRequest{From: "2031-03-03", To: "2031-03-10"}); err != nil || len(left) != 0 {
		t.Fatalf("a cancelled schedule still shows shifts: %v %v", left, err)
	}
}

// A schedule is held against the labor rules and a shift is offered to whoever
// can take it: a late shift followed by an early one breaches the rest rule,
// a shift on approved leave is flagged, and the cover ranking puts the free,
// rested employee ahead of the one on leave.
func TestRosterCheckHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	entityRepo := repository.NewPostgresEntityRepository(db)
	deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db)})
	svc := schedservice.New(deps)
	scheduleCfg := crud.EntityConfigFor("Schedule", "scheduling")
	svc.ConfigureSchedule(&scheduleCfg)
	schedules := crud.RegisterConfiguredEntity(scheduleCfg, deps)
	shiftCfg := crud.EntityConfigFor("Shift", "scheduling")
	svc.ConfigureShift(&shiftCfg)
	shifts := crud.RegisterConfiguredEntity(shiftCfg, deps)
	handler := residualFunctionHandler(t, tenantID, companyID, "scheduling", entityRepo, func(reg *functions.Registry) {
		schedservice.RegisterFunctions(reg, svc)
	})
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-roster"})

	run := uuid.NewString()[:8]
	tired, rested, away := "emp-tired-"+run, "emp-rested-"+run, "emp-away-"+run
	leaveTypeID, leaveID := "lt-"+run, "lr-"+run
	var scheduleID string
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = db.Exec(bg, `DELETE FROM shifts WHERE employee_id = ANY($1)`, []string{tired, rested, away})
		_, _ = db.Exec(bg, `DELETE FROM schedules WHERE id = $1`, scheduleID)
		_, _ = db.Exec(bg, `DELETE FROM leave_requests WHERE id = $1`, leaveID)
		_, _ = db.Exec(bg, `DELETE FROM leave_types WHERE id = $1`, leaveTypeID)
		_, _ = db.Exec(bg, `DELETE FROM employees WHERE id = ANY($1)`, []string{tired, rested, away})
	})
	for id, name := range map[string]string{tired: "Tired", rested: "Rested", away: "Away"} {
		if _, err := db.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, first_name, last_name, full_name, job_title, employment_status)
			VALUES ($1, $2, $3, $4, $5, $6, 'Cashier', 'active')`, id, tenantID, companyID, name, run, name+" "+run); err != nil {
			t.Fatalf("seed employee: %v", err)
		}
	}
	if _, err := db.Exec(ctx, `INSERT INTO leave_types (id, tenant_id, company_id, name) VALUES ($1, $2, $3, $4)`,
		leaveTypeID, tenantID, companyID, "Annual "+run); err != nil {
		t.Fatalf("seed leave type: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO leave_requests (id, tenant_id, company_id, employee_id, leave_type_id, start_date, end_date, status, days)
		VALUES ($1, $2, $3, $4, $5, '2032-05-05', '2032-05-06', 'approved', 2)`,
		leaveID, tenantID, companyID, away, leaveTypeID); err != nil {
		t.Fatalf("seed leave: %v", err)
	}

	// 3 to 9 May 2032, Monday to Sunday.
	row, err := schedules.Create(scoped, map[string]any{
		"name": "Roster " + run, "start_date": "2032-05-03", "end_date": "2032-05-09", "timezone": "UTC",
	})
	if err != nil {
		t.Fatalf("create schedule: %v", err)
	}
	scheduleID = conv.AsString(row["id"])
	add := func(employee, start, end string) string {
		t.Helper()
		shift, err := shifts.Create(scoped, map[string]any{
			"schedule_id": scheduleID, "employee_id": employee, "shift_start": start, "shift_end": end, "role": "cashier",
		})
		if err != nil {
			t.Fatalf("add shift for %s: %v", employee, err)
		}
		return conv.AsString(shift["id"])
	}
	late := add(tired, "2032-05-04T14:00:00Z", "2032-05-04T23:00:00Z")
	early := add(tired, "2032-05-05T06:00:00Z", "2032-05-05T14:00:00Z")
	onLeave := add(away, "2032-05-06T09:00:00Z", "2032-05-06T17:00:00Z")
	add(rested, "2032-05-03T09:00:00Z", "2032-05-03T17:00:00Z")

	check := decodeFunctionData(t, doFunctionPostIT(t, handler, "/checkSchedule", map[string]any{"id": scheduleID}), "checkSchedule")
	if conv.ToFloat64(check["shifts"]) != 4 || conv.ToFloat64(check["hours"]) != 33 {
		t.Fatalf("check totals = %v shifts, %v hours", check["shifts"], check["hours"])
	}
	violations, _ := check["violations"].([]any)
	found := map[string]map[string]any{}
	for _, raw := range violations {
		v, _ := raw.(map[string]any)
		found[conv.AsString(v["rule"])+":"+conv.AsString(v["employee_id"])] = v
	}
	if len(violations) != 2 {
		t.Fatalf("violations = %#v, want the rest breach and the leave clash", violations)
	}
	rest := found["rest:"+tired]
	if rest == nil || conv.ToFloat64(rest["measured"]) != 7 || conv.ToFloat64(rest["limit"]) != 11 || rest["day"] != "2032-05-05" {
		t.Fatalf("rest breach = %#v", rest)
	}
	if ids, _ := rest["shift_ids"].([]any); len(ids) != 2 || ids[0] != late || ids[1] != early {
		t.Fatalf("rest breach shifts = %#v, want the late then the early one", rest["shift_ids"])
	}
	if clash := found["leave:"+away]; clash == nil || clash["day"] != "2032-05-06" {
		t.Fatalf("leave clash = %#v", clash)
	}
	people, _ := check["employees"].([]any)
	if len(people) != 3 {
		t.Fatalf("employees = %#v", people)
	}

	// A 7-hour rest rule clears the rest breach; the leave clash stays.
	loose := decodeFunctionData(t, doFunctionPostIT(t, handler, "/checkSchedule",
		map[string]any{"id": scheduleID, "rules": map[string]any{"min_rest_hours": 7}}), "checkSchedule(7h rest)")
	if left, _ := loose["violations"].([]any); len(left) != 1 {
		t.Fatalf("with 7 hours of rest = %#v, want only the leave clash", loose["violations"])
	}

	// Who can take the shift the employee on leave was given? The fixtures'
	// company may hold other employees: read ours.
	cover := decodeFunctionData(t, doFunctionPostIT(t, handler, "/findShiftCover",
		map[string]any{"shift_id": onLeave, "limit": 100}), "findShiftCover")
	if cover["shift_start"] != "2032-05-06T09:00:00Z" || cover["role"] != "cashier" {
		t.Fatalf("cover slot = %#v", cover)
	}
	position := map[string]int{}
	byID := map[string]map[string]any{}
	candidates, _ := cover["candidates"].([]any)
	for i, raw := range candidates {
		c, _ := raw.(map[string]any)
		position[conv.AsString(c["employee_id"])] = i
		byID[conv.AsString(c["employee_id"])] = c
	}
	if _, listed := byID[away]; listed {
		t.Fatal("the shift's holder must not be offered their own shift")
	}
	restedC, tiredC := byID[rested], byID[tired]
	if restedC == nil || restedC["eligible"] != true || restedC["name"] != "Rested "+run || restedC["job_title"] != "Cashier" ||
		conv.ToFloat64(restedC["week_hours_before"]) != 8 || conv.ToFloat64(restedC["week_hours_after"]) != 16 {
		t.Fatalf("rested candidate = %#v", restedC)
	}
	// 17 hours on the Tuesday and Wednesday, 25 with this shift, and 19 hours
	// of rest after Wednesday 14:00: within every rule, but more loaded.
	if tiredC == nil || tiredC["eligible"] != true || conv.ToFloat64(tiredC["week_hours_after"]) != 25 ||
		conv.ToFloat64(tiredC["rest_before_hours"]) != 19 {
		t.Fatalf("tired candidate = %#v", tiredC)
	}
	if position[rested] > position[tired] {
		t.Fatalf("the less loaded employee must rank first: rested at %d, tired at %d", position[rested], position[tired])
	}

	// A new shift during the leave: the employee on leave cannot take it.
	fresh := decodeFunctionData(t, doFunctionPostIT(t, handler, "/findShiftCover", map[string]any{
		"schedule_id": scheduleID, "shift_start": "2032-05-05T09:00:00Z", "shift_end": "2032-05-05T17:00:00Z", "limit": 100,
	}), "findShiftCover(new)")
	freshCandidates, _ := fresh["candidates"].([]any)
	for _, raw := range freshCandidates {
		c, _ := raw.(map[string]any)
		switch conv.AsString(c["employee_id"]) {
		case away:
			if c["on_leave"] != true || c["eligible"] != false {
				t.Fatalf("the employee on leave = %#v", c)
			}
		case tired:
			if c["busy"] != true || c["eligible"] != false {
				t.Fatalf("the employee already on shift = %#v", c)
			}
		case rested:
			if c["eligible"] != true {
				t.Fatalf("the free employee = %#v", c)
			}
		}
	}

	assertFlowHTTPFailure(t, doFunctionPostIT(t, handler, "/checkSchedule", map[string]any{"id": "missing-" + run}), "checkSchedule(missing)")
	other := residualFunctionHandler(t, tenantID, testutil.FlowTestCompanyID2, "scheduling", entityRepo, func(reg *functions.Registry) {
		schedservice.RegisterFunctions(reg, svc)
	})
	if rec := doFunctionPostIT(t, other, "/checkSchedule", map[string]any{"id": scheduleID}); rec.Code != http.StatusNotFound {
		t.Fatalf("other company check: expected 404, got %d %s", rec.Code, rec.Body.String())
	}
}
