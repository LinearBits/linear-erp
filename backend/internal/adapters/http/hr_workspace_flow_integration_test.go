//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestHRWorkspaceDateAndEmployeeFiltersHTTPFlow(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID := testutil.FlowTestTenantUUID
	const (
		companyID      = "5c1e7a20-3b4f-4d11-9e0a-2f6b8c4d3101"
		otherCompanyID = "5c1e7a20-3b4f-4d11-9e0a-2f6b8c4d3102"
	)
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Flow Integration Tenant", "HR Workspace")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, otherCompanyID, "Flow Integration Tenant", "HR Other Company")
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, table := range []string{"timesheets", "attendance", "leave_requests", "leave_types", "employees"} {
			if _, err := db.Exec(cleanup, "DELETE FROM "+table+" WHERE company_id IN ($1, $2)", companyID, otherCompanyID); err != nil {
				t.Errorf("clean up %s: %v", table, err)
			}
		}
	})
	mustInsert := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}

	employee, coworker, external := uuid.NewString(), uuid.NewString(), uuid.NewString()
	mustInsert(`INSERT INTO employees (id, tenant_id, company_id, full_name, employment_status)
		VALUES ($1, $4, $5, 'Alex', 'active'), ($2, $4, $5, 'Dana', 'active'), ($3, $4, $6, 'Sam', 'active')`,
		employee, coworker, external, tenantID, companyID, otherCompanyID)

	const day = "2026-11-27"
	todayAttendance, oldAttendance, otherAttendance := uuid.NewString(), uuid.NewString(), uuid.NewString()
	mustInsert(`INSERT INTO attendance (id, tenant_id, company_id, employee_id, work_date)
		VALUES ($1, $4, $5, $7, $9::date), ($2, $4, $5, $7, $9::date - 1), ($3, $4, $6, $8, $9::date)`,
		todayAttendance, oldAttendance, otherAttendance, tenantID, companyID, otherCompanyID, employee, external, day)

	leaveType, coveringLeave, futureLeave, pendingLeave := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	mustInsert(`INSERT INTO leave_types (id, tenant_id, company_id, name, days_per_year, is_paid)
		VALUES ($1, $2, $3, 'Annual', 21, true)`, leaveType, tenantID, companyID)
	mustInsert(`INSERT INTO leave_requests (id, tenant_id, company_id, employee_id, leave_type_id, start_date, end_date, status)
		VALUES ($1, $4, $5, $6, $8, $9::date - 9, $9::date, 'approved'),
			   ($2, $4, $5, $6, $8, $9::date + 1, $9::date + 2, 'approved'),
			   ($3, $4, $5, $7, $8, $9::date, $9::date, 'pending')`,
		coveringLeave, futureLeave, pendingLeave, tenantID, companyID, employee, coworker, leaveType, day)

	mine, theirs := uuid.NewString(), uuid.NewString()
	mustInsert(`INSERT INTO timesheets (id, tenant_id, company_id, employee_id, name, period_start, period_end, status)
		VALUES ($1, $3, $4, $5, 'My week', $7::date - 5, $7::date, 'draft'),
			   ($2, $3, $4, $6, 'Team week', $7::date - 5, $7::date, 'submitted')`,
		mine, theirs, tenantID, companyID, employee, coworker, day)

	crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	handler := testutil.NewIntegrationScopeMiddleware(tenantID, companyID, "it-people-user", "tenant_admin")(
		adaptershttp.NewEntityHandler(crudPort, typedrepo.NewTxManager(db), nil, testutil.BusOutbox{}, testPlatformAuthPort{}).Routes(),
	)
	for _, tc := range []struct {
		entity  string
		filters map[string]any
		want    []string
	}{
		{"Attendance", map[string]any{"work_date": day}, []string{todayAttendance}},
		{"LeaveRequest", map[string]any{"start_date": map[string]string{"$lte": day}, "end_date": map[string]string{"$gte": day}, "status": "approved"}, []string{coveringLeave}},
		{"Timesheet", map[string]any{"employee_id": employee}, []string{mine}},
		{"Timesheet", map[string]any{"status": "submitted"}, []string{theirs}},
	} {
		raw, err := json.Marshal(map[string]any{"filters": tc.filters, "response_mode": "paginated", "count_mode": "exact"})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/"+tc.entity+"/filter", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		var response struct {
			Data struct {
				Items []struct {
					ID string `json:"id"`
				} `json:"items"`
			} `json:"data"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &response) != nil {
			t.Fatalf("%s filters %v: %d %s", tc.entity, tc.filters, rec.Code, rec.Body.String())
		}
		var got []string
		for _, row := range response.Data.Items {
			got = append(got, row.ID)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s filters %v: ids %v, want %v", tc.entity, tc.filters, got, tc.want)
		}
	}
}
