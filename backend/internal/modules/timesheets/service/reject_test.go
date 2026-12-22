package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type lockSpyCRUD struct {
	plugincaps.CRUDPort
	locked []string
}

func (p *lockSpyCRUD) ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if id, ok := filters["id"].(string); ok {
		p.locked = append(p.locked, entity+":"+id)
	}
	return p.CRUDPort.ListForUpdate(ctx, entity, filters, limit, offset)
}

type flagTx struct{ calls *int }

func (m flagTx) WithTx(ctx context.Context, fn db.TxFunc) error {
	*m.calls++
	return fn(ctx, nil)
}

func (m flagTx) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return m.WithTx(ctx, fn)
}

type timesheetFixture struct {
	repo  *testutil.MockEntityRepository
	fnReg *functions.Registry
	spy   *lockSpyCRUD
	txs   *int
	reg   pluginkit.ServiceRegistry
}

func newTimesheetFixture(t *testing.T, status string) timesheetFixture {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Timesheet", map[string]any{
		"id": "ts-1", "tenant_id": "t1", "company_id": "c1", "name": "Week 24",
		"employee_id": "e-owner", "status": status,
	})
	spy := &lockSpyCRUD{CRUDPort: crud.NewCRUDPort(repo)}
	reg := pluginkit.NewServiceRegistry()
	prev := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(nil)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(prev) })
	crud.Register("Timesheet", crud.NewEntityService("Timesheet", "timesheets", depstest.Complete(pluginkit.ServiceDeps{CRUD: spy, Registry: reg})))

	txs := 0
	fnReg := functions.NewRegistry()
	RegisterFunctions(fnReg, New(depstest.Complete(pluginkit.ServiceDeps{CRUD: spy, Registry: reg, TxMgr: flagTx{calls: &txs}})))
	return timesheetFixture{repo: repo, fnReg: fnReg, spy: spy, txs: &txs, reg: reg}
}

func scopeFor(employeeID, userID string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: userID, EmployeeID: employeeID, Role: "manager"})
}

func TestRejectTimesheet(t *testing.T) {
	longReason := strings.Repeat("x", 2001)
	cases := []struct {
		name       string
		status     string
		employee   string
		payload    map[string]any
		wantErr    func(error) bool
		wantStatus string
	}{
		{name: "happy path", status: "submitted", employee: "e-mgr",
			payload: map[string]any{"id": "ts-1", "reason": "  Missing Friday hours  "}, wantStatus: "rejected"},
		{name: "draft cannot be rejected", status: "draft", employee: "e-mgr",
			payload: map[string]any{"id": "ts-1", "reason": "x"}, wantErr: apperr.IsBadRequest, wantStatus: "draft"},
		{name: "approved cannot be rejected", status: "approved", employee: "e-mgr",
			payload: map[string]any{"id": "ts-1", "reason": "x"}, wantErr: apperr.IsBadRequest, wantStatus: "approved"},
		{name: "reason required", status: "submitted", employee: "e-mgr",
			payload: map[string]any{"id": "ts-1", "reason": "   "}, wantErr: apperr.IsBadRequest, wantStatus: "submitted"},
		{name: "reason too long", status: "submitted", employee: "e-mgr",
			payload: map[string]any{"id": "ts-1", "reason": longReason}, wantErr: apperr.IsBadRequest, wantStatus: "submitted"},
		{name: "id required", status: "submitted", employee: "e-mgr",
			payload: map[string]any{"reason": "x"}, wantErr: apperr.IsBadRequest, wantStatus: "submitted"},
		{name: "self rejection", status: "submitted", employee: "e-owner",
			payload: map[string]any{"id": "ts-1", "reason": "x"}, wantErr: apperr.IsForbidden, wantStatus: "submitted"},
		{name: "entity fields are refused", status: "submitted", employee: "e-owner",
			payload: map[string]any{"id": "ts-1", "reason": "x", "employee_id": "e-other"},
			wantErr: apperr.IsBadRequest, wantStatus: "submitted"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fx := newTimesheetFixture(t, tc.status)
			ctx := scopeFor(tc.employee, "u-"+tc.employee)
			raw, _ := json.Marshal(tc.payload)
			_, err := fx.fnReg.Dispatch(ctx, "rejectTimesheet", raw)
			if tc.wantErr != nil {
				if err == nil || !tc.wantErr(err) {
					t.Fatalf("err = %v", err)
				}
			} else if err != nil {
				t.Fatalf("Dispatch: %v", err)
			}
			row, _ := fx.repo.Get(ctx, "Timesheet", "ts-1")
			if row["status"] != tc.wantStatus {
				t.Fatalf("status = %v, want %s", row["status"], tc.wantStatus)
			}
			if tc.wantErr == nil {
				if row["rejection_reason"] == nil || strings.TrimSpace(row["rejection_reason"].(string)) != row["rejection_reason"] {
					t.Fatalf("rejection_reason = %#v", row["rejection_reason"])
				}
				if len(fx.spy.locked) != 1 || fx.spy.locked[0] != "Timesheet:ts-1" || *fx.txs == 0 {
					t.Fatalf("row not locked in a tx: locked=%v txs=%d", fx.spy.locked, *fx.txs)
				}
			} else if row["rejection_reason"] != nil {
				t.Fatalf("rejection_reason written on failure: %v", row["rejection_reason"])
			}
		})
	}
}

func TestRejectTimesheet_RequiresApprovePermission(t *testing.T) {
	fnReg := functions.NewRegistry()
	RegisterFunctions(fnReg, New(depstest.Complete(pluginkit.ServiceDeps{})))
	for _, name := range []string{"approveTimesheet", "rejectTimesheet", "reopenTimesheet"} {
		perm, ok := fnReg.GetPermission(name)
		if !ok || perm.Resource != "timesheet" || perm.Action != plugincaps.ActionApprove {
			t.Fatalf("%s gated by %+v", name, perm)
		}
	}
}

func TestRejectedTimesheetCanBeResubmitted(t *testing.T) {
	fx := newTimesheetFixture(t, "submitted")
	mgr := scopeFor("e-mgr", "u-mgr")
	raw, _ := json.Marshal(map[string]any{"id": "ts-1", "reason": "Missing Friday"})
	if _, err := fx.fnReg.Dispatch(mgr, "rejectTimesheet", raw); err != nil {
		t.Fatalf("reject: %v", err)
	}
	owner := scopeFor("e-owner", "u-owner")
	raw, _ = json.Marshal(map[string]any{"id": "ts-1"})
	if _, err := fx.fnReg.Dispatch(owner, "submitTimesheet", raw); err != nil {
		t.Fatalf("resubmit: %v", err)
	}
	row, _ := fx.repo.Get(owner, "Timesheet", "ts-1")
	if row["status"] != "submitted" || row["rejection_reason"] != nil || row["submitted_at"] == nil {
		t.Fatalf("after resubmit: %v", row)
	}
}

func TestApproveTimesheet_LocksRow(t *testing.T) {
	fx := newTimesheetFixture(t, "submitted")
	raw, _ := json.Marshal(map[string]any{"id": "ts-1"})
	if _, err := fx.fnReg.Dispatch(scopeFor("e-mgr", "u-mgr"), "approveTimesheet", raw); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if len(fx.spy.locked) != 1 || *fx.txs != 1 {
		t.Fatalf("approve did not lock the row: locked=%v txs=%d", fx.spy.locked, *fx.txs)
	}
	// Once approved, a competing rejection re-reads the row and fails.
	raw, _ = json.Marshal(map[string]any{"id": "ts-1", "reason": "late"})
	if _, err := fx.fnReg.Dispatch(scopeFor("e-mgr2", "u-mgr2"), "rejectTimesheet", raw); err == nil {
		t.Fatal("rejected an approved timesheet")
	}
}

// The employee's linked user may not review the timesheet even when the
// session does not carry the employee (linked after sign-in).
func TestTimesheetReview_RefusesTheEmployeesLinkedUser(t *testing.T) {
	for fn, payload := range map[string]map[string]any{
		"approveTimesheet": {"id": "ts-1"},
		"rejectTimesheet":  {"id": "ts-1", "reason": "x"},
	} {
		t.Run(fn, func(t *testing.T) {
			fx := newTimesheetFixture(t, "submitted")
			fx.repo.Seed("Employee", map[string]any{"id": "e-owner", "tenant_id": "t1", "company_id": "c1", "user_id": "u-owner-linked"})
			raw, _ := json.Marshal(payload)
			_, err := fx.fnReg.Dispatch(scopeFor("", "u-owner-linked"), fn, raw)
			if err == nil || !apperr.IsForbidden(err) {
				t.Fatalf("err = %v, want forbidden", err)
			}
			if _, err := fx.fnReg.Dispatch(scopeFor("", "u-someone-else"), fn, raw); err != nil {
				t.Fatalf("another reviewer: %v", err)
			}
		})
	}
}

type attendanceSpy struct{ synced *[]string }

func (a attendanceSpy) SyncTimesheetAttendance(_ context.Context, id string) error {
	*a.synced = append(*a.synced, id)
	return nil
}

func TestReopenTimesheet(t *testing.T) {
	cases := []struct {
		name, status, caller, paidBy string
		reason                       string
		wantErr                      func(error) bool
	}{
		{name: "approved", status: "approved", caller: "e-mgr", reason: "Friday is missing"},
		{name: "without a reason", status: "approved", caller: "e-mgr", reason: " ", wantErr: apperr.IsBadRequest},
		{name: "own timesheet", status: "approved", caller: "e-owner", reason: "x", wantErr: apperr.IsForbidden},
		{name: "not approved", status: "submitted", caller: "e-mgr", reason: "x", wantErr: apperr.IsBadRequest},
		{name: "paid by a run", status: "approved", caller: "e-mgr", reason: "x", paidBy: "run-1", wantErr: apperr.IsConflict},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fx := newTimesheetFixture(t, tc.status)
			var synced []string
			fx.reg.Register(plugincaps.CapHRAttendance, attendanceSpy{&synced})
			fx.repo.Seed("TimesheetEntry", map[string]any{"id": "en-1", "timesheet_id": "ts-1", "hours": 8, "paid_in_run_id": tc.paidBy})
			ctx := scopeFor(tc.caller, "u-"+tc.caller)
			raw, _ := json.Marshal(map[string]any{"id": "ts-1", "reason": tc.reason})
			_, err := fx.fnReg.Dispatch(ctx, "reopenTimesheet", raw)
			row, _ := fx.repo.Get(ctx, "Timesheet", "ts-1")
			if tc.wantErr != nil {
				if err == nil || !tc.wantErr(err) {
					t.Fatalf("err = %v", err)
				}
				if row["status"] != tc.status || row["reopen_reason"] != nil || len(synced) != 0 {
					t.Fatalf("refused reopen changed the timesheet: %v, synced %v", row, synced)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if row["status"] != "draft" || row["reopen_reason"] != tc.reason || row["reopened_by_id"] != "u-"+tc.caller || row["reopened_at"] == nil {
				t.Fatalf("reopened timesheet = %v", row)
			}
			if len(synced) != 1 || synced[0] != "ts-1" {
				t.Fatalf("attendance was not brought in: %v", synced)
			}
		})
	}
}
