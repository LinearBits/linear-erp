//go:build integration

package http_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	benefitsservice "github.com/LinearBits/linear-erp/internal/modules/benefits/service"
	performanceservice "github.com/LinearBits/linear-erp/internal/modules/performance/service"
	trainingservice "github.com/LinearBits/linear-erp/internal/modules/training/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// talentFlow wires one module's functions over the integration DB with a
// transaction manager (their lifecycle actions lock the row they move).
type talentFlow struct {
	ctx       context.Context
	db        *pgxpool.Pool
	tenantID  string
	companyID string
	deps      pluginkit.ServiceDeps
	repo      repository.EntityRepository
}

func newTalentFlow(t *testing.T) *talentFlow {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	t.Cleanup(cancel)
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	repo := repository.NewPostgresEntityRepository(db)
	deps := httpTestDepsWith(crud.NewCRUDPort(repo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db)})
	return &talentFlow{ctx: ctx, db: db, tenantID: tenantID, companyID: companyID, deps: deps, repo: repo}
}

func (f *talentFlow) handler(t *testing.T, suffix string, register func(*functions.Registry)) http.Handler {
	t.Helper()
	return residualFunctionHandler(t, f.tenantID, f.companyID, suffix, f.repo, register)
}

func (f *talentFlow) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.db.Exec(f.ctx, sql, args...); err != nil {
		t.Fatalf("seed: %v", err)
	}
}

func (f *talentFlow) employee(t *testing.T) string {
	t.Helper()
	id := uuid.NewString()
	f.exec(t, `INSERT INTO employees (id, tenant_id, company_id, first_name, last_name) VALUES ($1, $2, $3, 'Flow', 'Employee')`,
		id, f.tenantID, f.companyID)
	return id
}

func TestBenefitsHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	t.Run("create and list BenefitPlan", func(t *testing.T) {
		runResidualEntityCreateList(t, "BenefitPlan", map[string]any{
			"id": "c1000020-0020-4020-8020-000000000006", "plan_code": "FLOW-HEALTH-PPO",
			"name": "Health PPO", "plan_type": "medical", "status": "active",
		})
	})
	t.Run("rejects invalid entity and invalid body", func(t *testing.T) {
		runResidualEntityRejects(t, "BenefitPlan")
	})
	t.Run("terminate an active enrollment once", func(t *testing.T) {
		f := newTalentFlow(t)
		planID, enrollmentID := uuid.NewString(), uuid.NewString()
		f.exec(t, `INSERT INTO benefit_plans (id, tenant_id, company_id, plan_code, name, plan_type, status)
			VALUES ($1, $2, $3, $4, 'Flow plan', 'dental', 'active')`, planID, f.tenantID, f.companyID, "FLOW-"+planID[:8])
		f.exec(t, `INSERT INTO benefit_enrollments (id, tenant_id, company_id, employee_id, benefit_plan_id, enrollment_date, status)
			VALUES ($1, $2, $3, $4, $5, '2026-01-01', 'active')`, enrollmentID, f.tenantID, f.companyID, f.employee(t), planID)
		handler := f.handler(t, "benefits", func(reg *functions.Registry) {
			benefitsservice.RegisterFunctions(reg, benefitsservice.New(f.deps))
		})
		terminated := decodeFunctionData(t, doFunctionPostIT(t, handler, "/terminateBenefitEnrollment", map[string]any{
			"id": enrollmentID, "end_date": "2026-06-30", "reason": "left",
		}), "terminateBenefitEnrollment")
		if terminated["status"] != "terminated" || terminated["end_date"] != "2026-06-30" {
			t.Fatalf("terminated: %#v", terminated)
		}
		assertFlowHTTPFailure(t, doFunctionPostIT(t, handler, "/terminateBenefitEnrollment", map[string]any{
			"id": enrollmentID, "end_date": "2026-07-01",
		}), "terminateBenefitEnrollment twice")
	})
}

func TestTrainingHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	t.Run("create and list TrainingCourse", func(t *testing.T) {
		runResidualEntityCreateList(t, "TrainingCourse", map[string]any{
			"id": "c1000020-0020-4020-8020-000000000011", "course_code": "FLOW-SAFETY-101",
			"name": "Safety 101", "course_type": "safety", "status": "active",
		})
	})
	t.Run("rejects invalid entity and invalid body", func(t *testing.T) {
		runResidualEntityRejects(t, "TrainingCourse")
	})
	t.Run("start then complete an enrollment", func(t *testing.T) {
		f := newTalentFlow(t)
		courseID, enrollmentID := uuid.NewString(), uuid.NewString()
		f.exec(t, `INSERT INTO training_courses (id, tenant_id, company_id, course_code, name, course_type, renewal_months, status)
			VALUES ($1, $2, $3, $4, 'Flow course', 'safety', 6, 'active')`, courseID, f.tenantID, f.companyID, "FLOW-"+courseID[:8])
		f.exec(t, `INSERT INTO training_enrollments (id, tenant_id, company_id, employee_id, course_id, enrolled_at, status)
			VALUES ($1, $2, $3, $4, $5, '2026-01-10', 'assigned')`, enrollmentID, f.tenantID, f.companyID, f.employee(t), courseID)
		handler := f.handler(t, "training", func(reg *functions.Registry) {
			trainingservice.RegisterFunctions(reg, trainingservice.New(f.deps))
		})
		started := decodeFunctionData(t, doFunctionPostIT(t, handler, "/startTrainingEnrollment", map[string]any{
			"id": enrollmentID,
		}), "startTrainingEnrollment")
		if started["status"] != "in_progress" {
			t.Fatalf("started: %#v", started)
		}
		completed := decodeFunctionData(t, doFunctionPostIT(t, handler, "/completeTrainingEnrollment", map[string]any{
			"id": enrollmentID, "completed_at": "2026-02-01", "score": 90,
		}), "completeTrainingEnrollment")
		if completed["status"] != "completed" || completed["expires_at"] != "2026-08-01" {
			t.Fatalf("completed: %#v", completed)
		}
		assertFlowHTTPFailure(t, doFunctionPostIT(t, handler, "/cancelTrainingEnrollment", map[string]any{
			"id": enrollmentID,
		}), "cancel a completed enrollment")
	})
}

func TestPerformanceHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	t.Run("submit, approve and refuse a non-reviewee acknowledgement", func(t *testing.T) {
		f := newTalentFlow(t)
		reviewID := uuid.NewString()
		f.exec(t, `INSERT INTO performance_reviews
			(id, tenant_id, company_id, name, employee_id, reviewer_id, review_period_start, review_period_end, overall_score, status)
			VALUES ($1, $2, $3, 'Q2 Review', $4, $5, '2026-04-01', '2026-06-30', 4, 'draft')`,
			reviewID, f.tenantID, f.companyID, f.employee(t), f.employee(t))
		handler := f.handler(t, "performance", func(reg *functions.Registry) {
			performanceservice.RegisterFunctions(reg, performanceservice.New(f.deps))
		})
		submitted := decodeFunctionData(t, doFunctionPostIT(t, handler, "/submitPerformanceReview", map[string]any{
			"id": reviewID,
		}), "submitPerformanceReview")
		if submitted["status"] != "submitted" {
			t.Fatalf("submitted: %#v", submitted)
		}
		approved := decodeFunctionData(t, doFunctionPostIT(t, handler, "/approvePerformanceReview", map[string]any{
			"id": reviewID,
		}), "approvePerformanceReview")
		if approved["status"] != "approved" {
			t.Fatalf("approved: %#v", approved)
		}
		assertFlowHTTPFailure(t, doFunctionPostIT(t, handler, "/acknowledgePerformanceReview", map[string]any{
			"id": reviewID,
		}), "acknowledge by someone other than the reviewee")
	})
}
