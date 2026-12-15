//go:build integration

package http_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	hrservice "github.com/LinearBits/linear-erp/internal/modules/hr/service"
	recruitmentservice "github.com/LinearBits/linear-erp/internal/modules/recruitment/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// failingAfterCreate creates the employee for real, then fails, so the test
// can see whether the employee row outlives the failed hire.
type failingAfterCreate struct{ crud.Service }

func (s failingAfterCreate) Create(ctx context.Context, data map[string]any) (map[string]any, error) {
	if _, err := s.Service.Create(ctx, data); err != nil {
		return nil, err
	}
	return nil, errors.New("simulated failure after the employee insert")
}

// TestRecruitmentHireCreatesEmployeeOnce drives hireApplicant against the real
// schema: the employee and the hired application commit together, concurrent
// or repeated hires create one employee, and a failure rolls both back.
func TestRecruitmentHireCreatesEmployeeOnce(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID := testutil.FlowTestTenantUUID
	const (
		companyID      = "5e2a7d10-3c4b-4f8e-a1d2-7b9c0e1f2001"
		otherCompanyID = "5e2a7d10-3c4b-4f8e-a1d2-7b9c0e1f2005"
		startDate      = "2026-12-09"
		postingID      = "5e2a7d10-3c4b-4f8e-a1d2-7b9c0e1f2002"
		offerApp       = "5e2a7d10-3c4b-4f8e-a1d2-7b9c0e1f2003"
		failApp        = "5e2a7d10-3c4b-4f8e-a1d2-7b9c0e1f2004"
	)
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Flow Integration Tenant", "Recruitment Hire Co")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, otherCompanyID, "Flow Integration Tenant", "Other Recruitment Hire Co")
	cleanup := func() {
		c := context.Background()
		for _, q := range []string{
			`DELETE FROM job_applications WHERE company_id = $1`,
			`DELETE FROM job_postings WHERE company_id = $1`,
			`DELETE FROM employees WHERE company_id = $1`,
		} {
			_, _ = db.Exec(c, q, companyID)
		}
	}
	cleanup()
	t.Cleanup(cleanup)
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	mustExec(`INSERT INTO job_postings (id, tenant_id, company_id, name, status, employment_type)
		VALUES ($1, $2, $3, 'Store Manager', 'active', 'full_time')`, postingID, tenantID, companyID)
	for _, id := range []string{offerApp, failApp} {
		mustExec(`INSERT INTO job_applications (id, tenant_id, company_id, job_posting_id, candidate_name, candidate_email, status)
			VALUES ($1, $2, $3, $4, 'Mona Adel', $5, 'offer')`, id, tenantID, companyID, postingID, id+"@example.com")
	}

	entityRepo := repository.NewPostgresEntityRepository(db)
	deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db)})
	hr := hrservice.NewService(deps)
	previous := crud.DefaultRegistry()
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	useEmployees := func(svc crud.Service) {
		reg := crud.NewServiceRegistry()
		reg.Register("Employee", svc)
		crud.SetDefaultRegistryForTest(reg)
	}
	svc := recruitmentservice.New(deps)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-recruiter", Role: "tenant_admin"})
	hire := func(id string) (*recruitmentservice.HireApplicantResult, error) {
		return svc.HireApplicant(scoped, recruitmentservice.HireApplicantRequest{
			ID: id, HireDate: startDate,
		})
	}
	countEmployees := func(email string) int {
		var n int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM employees WHERE company_id = $1 AND email = $2`, companyID, email).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	t.Run("failure rolls back the employee and the status", func(t *testing.T) {
		useEmployees(failingAfterCreate{hr.Employees()})
		if _, err := hire(failApp); err == nil {
			t.Fatal("expected the hire to fail")
		}
		if n := countEmployees(failApp + "@example.com"); n != 0 {
			t.Fatalf("employee survived a failed hire: %d rows", n)
		}
		var status string
		if err := db.QueryRow(ctx, `SELECT status FROM job_applications WHERE id = $1`, failApp).Scan(&status); err != nil || status != "offer" {
			t.Fatalf("application status %q after failed hire: %v", status, err)
		}
	})

	t.Run("a recruiter can hire only in their active company", func(t *testing.T) {
		useEmployees(hr.Employees())
		other := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: otherCompanyID, UserID: "it-recruiter", Role: "tenant_admin"})
		if _, err := svc.HireApplicant(other, recruitmentservice.HireApplicantRequest{ID: offerApp, HireDate: startDate}); !apperr.IsNotFound(err) {
			t.Fatalf("hire outside active company: want not found, got %v", err)
		}
		if countEmployees(offerApp+"@example.com") != 0 {
			t.Fatal("the out-of-company hire created an employee")
		}
	})

	t.Run("concurrent and repeated hires create one linked employee", func(t *testing.T) {
		useEmployees(hr.Employees())
		var wg sync.WaitGroup
		results := make([]*recruitmentservice.HireApplicantResult, 3)
		errs := make([]error, 3)
		for i := range results {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				results[i], errs[i] = hire(offerApp)
			}(i)
		}
		wg.Wait()
		for i, err := range errs {
			if err != nil {
				t.Fatalf("hire %d: %v", i, err)
			}
		}
		if n := countEmployees(offerApp + "@example.com"); n != 1 {
			t.Fatalf("expected exactly one employee, got %d", n)
		}
		var status, employeeID, fullName, jobTitle, hireDate string
		if err := db.QueryRow(ctx, `
			SELECT a.status, a.employee_id, e.full_name, e.job_title, e.hire_date::text
			FROM job_applications a JOIN employees e ON e.id = a.employee_id
			WHERE a.id = $1 AND a.hired_at IS NOT NULL`, offerApp).Scan(&status, &employeeID, &fullName, &jobTitle, &hireDate); err != nil {
			t.Fatalf("hired application not linked: %v", err)
		}
		if status != "hired" || fullName != "Mona Adel" || jobTitle != "Store Manager" || hireDate != startDate {
			t.Fatalf("unexpected hire: status=%s name=%s title=%s start=%s", status, fullName, jobTitle, hireDate)
		}
		for i, r := range results {
			if r.Employee["id"] != employeeID {
				t.Fatalf("hire %d returned employee %v, want %s", i, r.Employee["id"], employeeID)
			}
		}
		if _, err := svc.HireApplicant(scoped, recruitmentservice.HireApplicantRequest{ID: offerApp, HireDate: "2026-12-12"}); err != nil {
			t.Fatalf("repeat hire: %v", err)
		}
		if err := db.QueryRow(ctx, "SELECT hire_date::text FROM employees WHERE id = $1", employeeID).Scan(&hireDate); err != nil || hireDate != startDate {
			t.Fatalf("repeat hire changed the recorded start date: %s (%v)", hireDate, err)
		}
		if n := countEmployees(offerApp + "@example.com"); n != 1 {
			t.Fatalf("repeat hire created another employee: %d", n)
		}
	})

	t.Run("generic writes cannot set or leave hired", func(t *testing.T) {
		handler := flowEntityHandler(tenantID, companyID, entityRepo)
		for _, tc := range []struct{ id, status string }{{failApp, "hired"}, {offerApp, "offer"}} {
			req := httptest.NewRequest(http.MethodPatch, "/JobApplication/"+tc.id, bytes.NewReader([]byte(`{"status":"`+tc.status+`"}`)))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("PATCH %s status=%s: expected 403, got %d %s", tc.id, tc.status, rec.Code, rec.Body.String())
			}
		}
	})
}
