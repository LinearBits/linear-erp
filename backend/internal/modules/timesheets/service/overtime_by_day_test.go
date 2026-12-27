package service

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// overtimeRule answers the two rules a timesheet asks: the overtime rule, of
// the company's own unless builtIn, and the company's approval rule when it
// names timesheets.
type overtimeRule struct {
	builtIn  bool
	overtime func(input map[string]any) map[string]any
	route    map[string]any
	asked    []map[string]any
}

func (r *overtimeRule) Execute(_ context.Context, key string, input map[string]any, _ string) (*runner.Result, error) {
	source := map[string]any{"source": "company", "revision": 1}
	switch key {
	case timesheetsOvertimePolicyLogicKey:
		r.asked = append(r.asked, input)
		if r.builtIn {
			source["source"] = "platform"
		}
		return &runner.Result{Output: r.overtime(input), Trace: source}, nil
	case route.ApprovalRouteLogicKey:
		return &runner.Result{Output: r.route, Trace: source}, nil
	}
	return &runner.Result{}, nil
}
func (*overtimeRule) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*overtimeRule) IsPublished(context.Context, string) (bool, error) { return true, nil }
func (r *overtimeRule) Own(_ context.Context, key string) (bool, error) {
	return key == timesheetsOvertimePolicyLogicKey && !r.builtIn, nil
}
func (r *overtimeRule) OwnTexts(_ context.Context, key string) ([]string, error) {
	if key != route.ApprovalRouteLogicKey || r.route == nil {
		return nil, nil
	}
	return []string{approvalchain.RecordTimesheet}, nil
}

type shopCalendar struct{ plugincaps.HRCalendarPort }

// Friday and Saturday off, and Wednesday 17 June 2026 a public holiday.
func (shopCalendar) CompanyWorkCalendar(context.Context, string, string, time.Time, time.Time) (plugincaps.WorkCalendar, error) {
	return plugincaps.WorkCalendar{
		Weekend:  map[time.Weekday]bool{time.Friday: true, time.Saturday: true},
		Holidays: map[time.Time]bool{time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC): true},
	}, nil
}

type shopRoles struct{ plugincaps.UserLookupPort }

func (shopRoles) GetRolesForCompany(_ context.Context, userID, _ string) ([]plugincaps.CompanyRole, error) {
	if userID == "worker-user" {
		return []plugincaps.CompanyRole{{RoleType: "warehouse_staff"}}, nil
	}
	return nil, nil
}

func listFilter(_ string, filters map[string]any, items []map[string]any) []map[string]any {
	return slices.DeleteFunc(items, func(item map[string]any) bool {
		for key, want := range filters {
			if strings.HasPrefix(key, "__") {
				continue
			}
			got := conv.AsString(item[key])
			switch want := want.(type) {
			case map[string]any:
				if in, ok := want["$in"].([]any); ok && !slices.Contains(in, any(got)) {
					return true
				}
				if low, ok := want["$gte"].(string); ok && got < low {
					return true
				}
				if high, ok := want["$lte"].(string); ok && got > high {
					return true
				}
			case string:
				if got != want {
					return true
				}
			}
		}
		return false
	})
}

// sentTimesheet is a draft timesheet of 15 to 21 June 2026 (Monday to Sunday)
// next to one of the week before; the company's week starts on Sunday.
func sentTimesheet(t *testing.T, rule *overtimeRule) (*Service, *testutil.MockEntityRepository, context.Context, map[string]any) {
	t.Helper()
	runner.Register(rule)
	approvalchain.SetRule(route.CompanyRule{})
	t.Cleanup(func() { runner.Register(nil) })
	repo := testutil.NewMockEntityRepository()
	repo.ListFilterFunc = listFilter
	owned := func(row map[string]any) map[string]any {
		row["tenant_id"], row["company_id"] = "t1", "c1"
		return row
	}
	repo.Seed("Employee", owned(map[string]any{"id": "emp", "full_name": "Basil Nour", "user_id": "worker-user", "pos_role": "cashier"}))
	repo.Seed("Timesheet",
		owned(map[string]any{"id": "before", "employee_id": "emp", "status": "approved", "period_start": "2026-06-08", "period_end": "2026-06-14"}),
		owned(map[string]any{"id": "wrong", "employee_id": "emp", "status": "draft", "archived": true, "period_start": "2026-06-15", "period_end": "2026-06-21"}))
	entry := func(sheet, day string, hours float64, source string) {
		repo.Seed("TimesheetEntry", owned(map[string]any{
			"id": sheet + day + source, "timesheet_id": sheet, "employee_id": "emp", "work_date": day, "hours": hours, "source": source,
		}))
	}
	entry("before", "2026-06-13", 9, "manual")
	entry("before", "2026-06-14", 8, "manual")
	entry("wrong", "2026-06-15", 12, "manual")
	entry("ts", "2026-06-15", 10, "manual")
	entry("ts", "2026-06-15", 7, "attendance") // superseded by the manual entry
	entry("ts", "2026-06-17", 5, "attendance")
	entry("ts", "2026-06-19", 4, "manual")
	entry("ts", "2026-06-21", 6, "manual")
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapHRCalendar, shopCalendar{})
	registry.Register(plugincaps.CapUserLookup, shopRoles{})
	registry.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	ctx := testutil.ScopedContext(t, "t1", "c1", "hr-user", "company_admin")
	return New(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: registry}), repo, ctx,
		owned(map[string]any{"id": "ts", "name": "Week 25", "employee_id": "emp", "status": "draft", "period_start": "2026-06-15", "period_end": "2026-06-21"})
}

func approvalRequests(t *testing.T, repo *testutil.MockEntityRepository) []map[string]any {
	t.Helper()
	rows, err := crud.NewCRUDPort(repo).ListData(tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1"}), approvalchain.RequestEntity, nil, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// A rule of the company's own is told what is true of each day: its hours, the
// hours of its week on either timesheet, the days off, and whose hours they are
// beside who sends them. Each day keeps the limit it was given.
func TestTheCompanysOvertimeRuleIsAskedAboutEachDay(t *testing.T) {
	rule := &overtimeRule{overtime: func(in map[string]any) map[string]any {
		switch {
		case in["is_holiday"] == true:
			return map[string]any{"allowed": true, "overtime_threshold_hours": 0.0, "overtime_multiplier": 2.0}
		case in["is_weekend"] == true:
			return map[string]any{"allowed": true, "overtime_threshold_hours": 0.0, "overtime_multiplier": 1.5}
		}
		return map[string]any{"allowed": true, "overtime_threshold_hours": 8.0, "overtime_multiplier": 1.25}
	}}
	svc, repo, ctx, sheet := sentTimesheet(t, rule)
	if err := svc.SubmitTimesheet(ctx, sheet); err != nil {
		t.Fatal(err)
	}
	day := func(hours, week float64, weekend, holiday bool) map[string]any {
		return map[string]any{
			"daily_hours": hours, "weekly_hours": 25.0, "hours_in_week": week, "is_weekend": weekend, "is_holiday": holiday,
			"employee_role": "company_admin", "worker_role": "warehouse_staff",
		}
	}
	want := []map[string]any{day(10, 27, false, false), day(5, 27, false, true), day(4, 27, true, false), day(6, 6, false, false)}
	if !reflect.DeepEqual(rule.asked, want) {
		t.Fatalf("asked %v\nwant  %v", rule.asked, want)
	}
	payload, _ := sheet["raw_payload"].(map[string]any)
	limit := func(after, times float64) map[string]any {
		return map[string]any{"overtime_threshold_hours": after, "overtime_multiplier": times}
	}
	if got, want := payload["overtime_policy"], (map[string]any{"requires_approval": false, "days": map[string]any{
		"2026-06-15": limit(8, 1.25), "2026-06-17": limit(0, 2), "2026-06-19": limit(0, 1.5), "2026-06-21": limit(8, 1.25),
	}}); !reflect.DeepEqual(got, want) {
		t.Fatalf("kept %v\nwant %v", got, want)
	}
	if sheet["status"] != "submitted" || len(approvalRequests(t, repo)) != 0 {
		t.Fatalf("status %v, requests %v: hours that need no approval wait for a reviewer", sheet["status"], approvalRequests(t, repo))
	}
}

// A timesheet that comes back and is sent again keeps what is decided then, and
// nothing once the company has no rule of its own any more.
func TestATimesheetSentAgainIsDecidedAnew(t *testing.T) {
	for name, tc := range map[string]struct {
		builtIn bool
		want    any
	}{
		"by the rule":            {false, map[string]any{"requires_approval": false, "days": map[string]any{"2026-06-15": map[string]any{"overtime_threshold_hours": 8.0}}}},
		"after it is turned off": {true, nil},
	} {
		t.Run(name, func(t *testing.T) {
			rule := &overtimeRule{builtIn: tc.builtIn, overtime: func(in map[string]any) map[string]any {
				if in["daily_hours"] != 10.0 {
					return nil
				}
				return map[string]any{"allowed": true, "overtime_threshold_hours": 8.0} // no rate
			}}
			svc, _, ctx, sheet := sentTimesheet(t, rule)
			stored := map[string]any{"note": "kept", "overtime_policy": map[string]any{"days": map[string]any{"2026-06-16": "from last time"}}}
			sheet["status"], sheet["raw_payload"] = "rejected", stored
			if err := svc.SubmitTimesheet(ctx, sheet); err != nil {
				t.Fatal(err)
			}
			payload, _ := sheet["raw_payload"].(map[string]any)
			if got := payload["overtime_policy"]; payload["note"] != "kept" || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("kept %v, want %v", payload, tc.want)
			}
			if days, _ := stored["overtime_policy"].(map[string]any)["days"].(map[string]any); days["2026-06-16"] == nil {
				t.Fatalf("the stored row was changed in place, so the change is not saved: %v", stored)
			}
		})
	}
}

func TestHoursTheCompanysOvertimeRuleDoesNotAllow(t *testing.T) {
	rule := &overtimeRule{overtime: func(in map[string]any) map[string]any {
		return map[string]any{"allowed": in["daily_hours"].(float64) < 10, "reason": "too_long_a_day"}
	}}
	svc, _, ctx, sheet := sentTimesheet(t, rule)
	err := svc.SubmitTimesheet(ctx, sheet)
	if err == nil || !strings.Contains(err.Error(), "the hours of 2026-06-15 (too long a day)") {
		t.Fatalf("err = %v, want the long day named", err)
	}
}

// Hours the company's rule wants approved wait in the Approvals inbox even when
// no chain covers them, and nobody approves them around it.
func TestHoursThatNeedApprovalGoToTheApprovers(t *testing.T) {
	needsApproval := func(in map[string]any) map[string]any {
		return map[string]any{"allowed": true, "requires_approval": in["is_holiday"], "reason": "holiday_work"}
	}
	for name, tc := range map[string]struct {
		rule  overtimeRule
		chain string
	}{
		"no chain and no rule for approvals": {overtimeRule{overtime: needsApproval}, "default:timesheet"},
		"a rule that names an approver":      {overtimeRule{overtime: needsApproval, route: map[string]any{"primary_approver_role": "manager"}}, approvalchain.RuleRouteID},
		"a rule that asks nobody":            {overtimeRule{overtime: needsApproval, route: map[string]any{"auto_approve": true}}, "default:timesheet"},
		"the built-in rule": {overtimeRule{builtIn: true, overtime: func(map[string]any) map[string]any {
			return map[string]any{"allowed": true, "requires_approval": true, "overtime_threshold_hours": 40.0, "overtime_multiplier": 1.5}
		}}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			rule := tc.rule
			svc, repo, ctx, sheet := sentTimesheet(t, &rule)
			if err := svc.SubmitTimesheet(ctx, sheet); err != nil {
				t.Fatal(err)
			}
			requests := approvalRequests(t, repo)
			if sheet["status"] != "submitted" {
				t.Fatalf("status = %v", sheet["status"])
			}
			if tc.chain == "" {
				if len(requests) != 0 || len(rule.asked) != 1 || rule.asked[0]["daily_hours"] != 5.0 || rule.asked[0]["is_holiday"] != false || sheet["raw_payload"] != nil {
					t.Fatalf("requests %v, asked %v, kept %v", requests, rule.asked, sheet["raw_payload"])
				}
				return
			}
			if len(requests) != 1 || approvalchain.SnapshotOf(requests[0]).ID != tc.chain {
				t.Fatalf("requests = %v, want %s", requests, tc.chain)
			}
			// The rule says nothing of pay, so the settings of HR still do.
			if payload, _ := sheet["raw_payload"].(map[string]any); payload["overtime_policy"] != nil {
				t.Fatalf("payroll is told %v", payload["overtime_policy"])
			}
			if payload, _ := requests[0]["raw_payload"].(map[string]any); payload["reference"] != "Basil Nour, Week 25 (holiday work)" {
				t.Fatalf("the approver reads %v", payload["reference"])
			}
			if err := svc.ApproveTimesheet(testutil.ScopedContext(t, "t1", "c1", "sup", "supervisor"), sheet); !apperr.IsConflict(err) {
				t.Fatalf("approving around the request: err = %v", err)
			}
		})
	}
}

// The company's approval rule decides the timesheets no chain covers.
func TestTheApprovalRuleOfTheCompanyDecidesTimesheets(t *testing.T) {
	regular := func(map[string]any) map[string]any { return map[string]any{"allowed": true} }
	for name, tc := range map[string]struct {
		route    map[string]any
		status   string
		requests int
	}{
		"names an approver":            {map[string]any{"primary_approver_role": "manager"}, "submitted", 1},
		"asks nobody":                  {map[string]any{"auto_approve": true}, "approved", 0},
		"does not speak of timesheets": {nil, "submitted", 0},
	} {
		t.Run(name, func(t *testing.T) {
			svc, repo, ctx, sheet := sentTimesheet(t, &overtimeRule{overtime: regular, route: tc.route})
			if err := svc.SubmitTimesheet(ctx, sheet); err != nil {
				t.Fatal(err)
			}
			if got := approvalRequests(t, repo); sheet["status"] != tc.status || len(got) != tc.requests {
				t.Fatalf("status %v, requests %v, want %s and %d", sheet["status"], got, tc.status, tc.requests)
			}
		})
	}
}
