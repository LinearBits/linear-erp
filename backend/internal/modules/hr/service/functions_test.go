package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestRegisterFunctions_createLeaveRequest(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	repo.Seed("LeaveType", map[string]any{"id": "lt1", "tenant_id": "t1", "company_id": "c1", "name": "Annual", "days_per_year": 21.0, "is_paid": true})
	repo.ListFilterFunc = func(entity string, filters map[string]any, items []map[string]any) []map[string]any {
		return items
	}
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
		return r
	}(), TxMgr: testTxManager{}}))
	// createLeaveRequest now validates the employee is in scope.
	repo.Seed("Employee", map[string]any{
		"id": "e1", "tenant_id": "t1", "company_id": "c1",
	})
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin",
	})
	start := time.Date(2024, 7, 10, 12, 0, 0, 0, time.UTC)
	payload, err := json.Marshal(map[string]any{
		"employee_id":   "e1",
		"leave_type_id": "lt1",
		"start_date":    start,
		"end_date":      start.AddDate(0, 0, 2),
		"reason":        "fn-test",
	})
	if err != nil {
		t.Fatal(err)
	}
	out, err := reg.Dispatch(ctx, "createLeaveRequest", json.RawMessage(payload))
	if err != nil {
		t.Fatal(err)
	}
	res := out.(*types.LeaveRequestResponse)
	if res.EmployeeID != "e1" {
		t.Fatalf("%#v", res)
	}
}

func TestRegisterFunctions_createLeaveRequest_InvalidJSON(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		r.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
		return r
	}(), TxMgr: testTxManager{}}))
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc)
	ctx := testutil.AdminContext(t)
	_, err := reg.Dispatch(ctx, "createLeaveRequest", json.RawMessage(`not-json`))
	if err == nil {
		t.Fatal("expected error")
	}
}
