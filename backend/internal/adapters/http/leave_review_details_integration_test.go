//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	hrservice "github.com/LinearBits/linear-erp/internal/modules/hr/service"
	hrtypes "github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type leaveReviewGrants struct {
	permissiveIntegrationAuthPort
	workflow, legacy, manager bool
}

func (a leaveReviewGrants) CheckPermission(_ context.Context, resource, action string) error {
	if resource == "leaverequest" && (action == "view" || action == "approve" && a.legacy) ||
		resource == "approvalworkflow" && action == "approve" && a.workflow ||
		resource == "employee" && action == "edit" && a.manager {
		return nil
	}
	return apperr.Forbidden("permission missing")
}

func TestLeaveReviewDetailsHTTPFlow(t *testing.T) {
	database, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID := testutil.FlowTestTenantUUID
	const companyID = "5c1e7a20-3b4f-4d11-9e0a-2f6b8c4d1006"
	const otherCompanyID = "5c1e7a20-3b4f-4d11-9e0a-2f6b8c4d1007"
	for _, company := range []string{companyID, otherCompanyID} {
		testutil.SeedIntegrationTenantAndCompany(ctx, t, database, tenantID, company, "Flow Integration Tenant", "Leave Review "+company)
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		for _, table := range []string{"approval_workflows", "leave_balances", "leave_requests", "leave_types", "company_holidays", "employees"} {
			if _, err := database.Exec(cleanup, "DELETE FROM "+table+" WHERE company_id IN ($1, $2)", companyID, otherCompanyID); err != nil {
				t.Errorf("clean up %s: %v", table, err)
			}
		}
	})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := database.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	employee, external := uuid.NewString(), uuid.NewString()
	leaveType, externalType := uuid.NewString(), uuid.NewString()
	routed, legacy, foreign := uuid.NewString(), uuid.NewString(), uuid.NewString()
	exec(`INSERT INTO employees (id, tenant_id, company_id, full_name, employment_status, hire_date)
		VALUES ($1,$3,$4,'Local Employee','active','2029-01-01'), ($2,$3,$5,'Foreign Employee','active','2029-01-01')`,
		employee, external, tenantID, companyID, otherCompanyID)
	exec(`INSERT INTO leave_types (id, tenant_id, company_id, name, days_per_year, is_paid)
		VALUES ($1,$3,$4,'Annual',21,true), ($2,$3,$5,'Annual',21,true)`, leaveType, externalType, tenantID, companyID, otherCompanyID)
	exec(`INSERT INTO company_holidays (id, tenant_id, company_id, name, holiday_date)
		VALUES ($1,$2,$3,'New Year','2031-01-01')`, uuid.NewString(), tenantID, companyID)
	exec(`INSERT INTO leave_requests (id, tenant_id, company_id, employee_id, leave_type_id, start_date, end_date, status, days)
		VALUES ($1,$4,$5,$7,$9,'2030-12-30','2031-01-02','pending',3),
		       ($2,$4,$5,$7,$9,'2030-12-24','2030-12-24','pending',1),
		       ($3,$4,$6,$8,$10,'2030-12-24','2030-12-24','pending',1)`,
		routed, legacy, foreign, tenantID, companyID, otherCompanyID, employee, external, leaveType, externalType)
	exec(`INSERT INTO leave_balances (id, tenant_id, company_id, employee_id, leave_type_id, year, balance, used_days)
		VALUES ($1,$3,$4,$5,$6,2030,2.5,0), ($2,$3,$4,$5,$6,2031,3,0)`,
		uuid.NewString(), uuid.NewString(), tenantID, companyID, employee, leaveType)

	const assigned = "00000000-0000-4000-8000-000000000901"
	scope := tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: assigned, Role: "manager"}
	repo := repository.NewPostgresEntityRepository(database)
	chain := approvalchain.Chain{ID: "test-leave-chain", Name: "Leave", RecordType: approvalchain.RecordLeaveRequest, Active: true,
		Stages: []approvalchain.Stage{{Name: "Manager", Approver: approvalchain.Approver{Type: approvalchain.ApproverUser, UserID: assigned}, RequiredApprovals: 1}}}
	approval, err := approvalchain.NewRequest(chain, approvalchain.RecordLeaveRequest, routed, []string{"it-leave-requester"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	approval["tenant_id"], approval["company_id"] = tenantID, companyID
	created, err := repo.Create(tenant.WithScope(ctx, scope), approvalchain.RequestEntity, approval)
	if err != nil {
		t.Fatal(err)
	}

	read := func(user string, grants leaveReviewGrants) map[string]hrtypes.LeaveReviewDetails {
		t.Helper()
		deps := httpTestDepsWith(crud.NewCRUDPort(repo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: database, TxMgr: typedrepo.NewTxManager(database)})
		deps.Registry = pluginkit.NewServiceRegistry()
		deps.Registry.Register(plugincaps.CapAuthorization, grants)
		registry := functions.NewRegistry()
		hrservice.RegisterFunctions(registry, hrservice.NewService(deps))
		handler, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{Repo: repo, Registry: registry, Authz: grants})
		if err != nil {
			t.Fatal(err)
		}
		routes := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, user, "manager")(handler.Routes())
		response := doFunctionPostIT(t, routes, "/getLeaveReviewDetails", hrtypes.LeaveReviewDetailsRequest{IDs: []string{routed, legacy, foreign}})
		var decoded struct {
			Data []hrtypes.LeaveReviewDetails `json:"data"`
		}
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &decoded) != nil {
			t.Fatalf("leave review details: HTTP %d %s", response.Code, response.Body.String())
		}
		if len(decoded.Data) != 2 {
			t.Fatalf("expected only the two local records, got %+v", decoded.Data)
		}
		result := make(map[string]hrtypes.LeaveReviewDetails, len(decoded.Data))
		for _, detail := range decoded.Data {
			result[detail.ID] = detail
		}
		return result
	}
	assignedView := read(assigned, leaveReviewGrants{workflow: true, legacy: true})
	detail := assignedView[routed]
	if detail.Decision != "workflow" || detail.ApprovalID != created["id"] || assignedView[legacy].Decision != "" {
		t.Fatalf("assigned reviewer should get only the workflow action: %+v", assignedView)
	}
	if len(detail.Years) != 2 || detail.Years[0].Year != 2030 || detail.Years[0].Days != 2 ||
		detail.Years[0].AvailableDays == nil || *detail.Years[0].AvailableDays != 2.5 ||
		detail.Years[1].Year != 2031 || detail.Years[1].Days != 1 ||
		detail.Years[1].AvailableDays == nil || *detail.Years[1].AvailableDays != 3 {
		t.Fatalf("expected the two years' working days and balances: %+v", detail.Years)
	}

	hrView := read("it-hr-leave-reviewer", leaveReviewGrants{legacy: true, manager: true})
	if hrView[routed].Decision != "" || hrView[routed].ApprovalID != "" || len(hrView[routed].Years) != 0 || hrView[legacy].Decision != "direct" {
		t.Fatalf("HR cannot use a direct decision on a routed request: %+v", hrView)
	}
	var total float64
	if err := database.QueryRow(ctx, `SELECT sum(balance) FROM leave_balances WHERE employee_id = $1`, employee).Scan(&total); err != nil || total != 5.5 {
		t.Fatalf("reviewing the details changed the balance: %v (%v)", total, err)
	}
}
