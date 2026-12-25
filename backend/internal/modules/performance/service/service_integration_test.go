//go:build integration

package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	performanceservice "github.com/LinearBits/linear-erp/internal/modules/performance/service"
	performancetypes "github.com/LinearBits/linear-erp/internal/modules/performance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func init() {
	entitywire.ManifestEntities([]pluginkit.Manifest{
		entityplugin.BuildPromotedManifest(performancetypes.PluginSpec()),
		pluginkit.New("performance_it").Title("Performance IT").
			EntityWithListPolicy("employee", "employees", pluginkit.FlagStandardIsolation, []string{"user_id"}, nil).
			Build(),
	})
}

// approverAuth grants performance_review:approve only to the listed users.
type approverAuth struct {
	authztest.DenyAll
	approvers map[string]bool
}

func (a approverAuth) IsConcrete() bool { return true }

func (a approverAuth) CheckPermission(ctx context.Context, _, action string) error {
	if action == plugincaps.ActionApprove && !a.approvers[tenant.FromContext(ctx).UserID] {
		return apperr.Forbidden("no approve permission")
	}
	return nil
}

type fixture struct {
	ctx       context.Context
	db        *pgxpool.Pool
	svc       *performanceservice.Service
	port      plugincaps.CRUDPort
	txMgr     db.TxManager
	tenantID  string
	companyID string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	if testing.Short() {
		t.Skip("integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	db := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := testutil.FlowTestTenantUUID, "it-performance-"+uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Flow Integration Tenant", "Performance IT")
	port := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	reg := pluginkit.NewServiceRegistry()
	const (
		perfHRUserID       = "00000000-0000-4000-8000-000000000401"
		perfApproverUserID = "00000000-0000-4000-8000-000000000402"
	)
	reg.Register(plugincaps.CapAuthorization, approverAuth{approvers: map[string]bool{perfHRUserID: true, perfApproverUserID: true}})
	txMgr := typedrepo.NewTxManager(db)
	return &fixture{
		ctx: ctx, db: db, port: port, txMgr: txMgr, tenantID: tenantID, companyID: companyID,
		svc: performanceservice.New(depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: reg, TxMgr: txMgr, DB: db})),
	}
}

// as returns a context signed in as userID, linked to employeeID (may be "").
func (f *fixture) as(userID, employeeID string) context.Context {
	return tenant.WithScope(f.ctx, tenant.Scope{
		TenantID: f.tenantID, CompanyID: f.companyID, UserID: userID, EmployeeID: employeeID, Role: "manager",
	})
}

func (f *fixture) employee(t *testing.T) string {
	t.Helper()
	id := uuid.NewString()
	if _, err := f.db.Exec(f.ctx, `INSERT INTO employees (id, tenant_id, company_id, first_name, last_name)
		VALUES ($1, $2, $3, 'Test', 'Employee')`, id, f.tenantID, f.companyID); err != nil {
		t.Fatalf("seed employee: %v", err)
	}
	return id
}

func (f *fixture) create(ctx context.Context, entity string, normalize func(context.Context, map[string]any) error, data map[string]any) (map[string]any, error) {
	var out map[string]any
	err := f.txMgr.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		if err := normalize(ctx, data); err != nil {
			return err
		}
		var err error
		out, err = f.port.Create(ctx, entity, data)
		return err
	})
	return out, err
}

func (f *fixture) update(ctx context.Context, entity, id string, normalize func(context.Context, string, map[string]any) error, data map[string]any) (map[string]any, error) {
	var out map[string]any
	err := f.txMgr.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		if err := normalize(ctx, id, data); err != nil {
			return err
		}
		var err error
		out, err = f.port.Update(ctx, entity, id, data)
		return err
	})
	return out, err
}

func status(t *testing.T, out any) string {
	t.Helper()
	row, ok := out.(map[string]any)
	if !ok {
		t.Fatalf("expected a row, got %#v", out)
	}
	s, _ := row["status"].(string)
	return s
}

func TestMyReviewsPicksPublishedHistoryBeforeLimiting(t *testing.T) {
	f := newFixture(t)
	employee, reviewer := f.employee(t), f.employee(t)
	_, err := f.db.Exec(f.ctx, `INSERT INTO performance_reviews
		(id, tenant_id, company_id, name, employee_id, reviewer_id, review_period_start, review_period_end, status)
		SELECT gen_random_uuid(), $1, $2, 'Unpublished', $3, $4, '2030-01-01'::date + n, '2030-01-01'::date + n, 'draft'
		FROM generate_series(1,110) n`, f.tenantID, f.companyID, employee, reviewer)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.Exec(f.ctx, `INSERT INTO performance_reviews
		(id, tenant_id, company_id, name, employee_id, reviewer_id, review_period_start, review_period_end, status, overall_score)
		VALUES (gen_random_uuid(),$1,$2,'Earlier settled review',$3,$4,'2026-01-01','2026-03-31','acknowledged',4),
		       (gen_random_uuid(),$1,$2,'Latest published review',$3,$4,'2026-04-01','2026-06-30','approved',4.5)`,
		f.tenantID, f.companyID, employee, reviewer)
	if err != nil {
		t.Fatal(err)
	}
	out, err := f.svc.GetMyReviews(f.as("00000000-0000-4000-8000-000000000403", employee), nil)
	if err != nil {
		t.Fatal(err)
	}
	reviews := out.(map[string]any)["reviews"].([]performanceservice.MyReview)
	if len(reviews) != 2 || reviews[0].Name != "Latest published review" || reviews[1].Name != "Earlier settled review" {
		t.Fatalf("expected both published reviews, latest first, got %+v", reviews)
	}
}

func TestPerformanceReviewLifecycle(t *testing.T) {
	f := newFixture(t)
	reviewee, reviewer, other := f.employee(t), f.employee(t), f.employee(t)
	asReviewee := f.as("00000000-0000-4000-8000-000000000403", reviewee)
	asReviewer := f.as("00000000-0000-4000-8000-000000000404", reviewer)
	asOther := f.as("00000000-0000-4000-8000-000000000405", other)
	asHR := f.as("00000000-0000-4000-8000-000000000401", "")

	if _, err := f.create(asReviewee, "PerformanceReview", f.svc.NormalizeReviewCreate, map[string]any{
		"employee_id": reviewee, "reviewer_id": reviewer, "review_period_start": "2026-01-01", "review_period_end": "2026-06-30",
	}); !apperr.IsForbidden(err) {
		t.Fatalf("reviewee writing their own review: want forbidden, got %v", err)
	}

	review, err := f.create(asReviewer, "PerformanceReview", f.svc.NormalizeReviewCreate, map[string]any{
		"employee_id": reviewee, "reviewer_id": reviewer,
		"review_period_start": "2026-01-01", "review_period_end": "2026-06-30",
		"status": "approved", "approved_by_id": "someone",
	})
	if err != nil {
		t.Fatalf("create review: %v", err)
	}
	if review["status"] != "draft" || review["approved_by_id"] != nil || review["name"] != "Review 2026-01-01 to 2026-06-30" {
		t.Fatalf("review must start as a clean draft: %#v", review)
	}
	id := review["id"].(string)

	if _, err := f.svc.SubmitReview(asReviewer, map[string]any{"id": id}); err == nil {
		t.Fatal("submitting without a score must fail")
	}
	if _, err := f.update(asOther, "PerformanceReview", id, f.svc.NormalizeReviewUpdate, map[string]any{"overall_score": 5}); !apperr.IsForbidden(err) {
		t.Fatalf("unassigned editor changing a draft: want forbidden, got %v", err)
	}
	if _, err := f.update(asReviewer, "PerformanceReview", id, f.svc.NormalizeReviewUpdate, map[string]any{"overall_score": 7}); err == nil {
		t.Fatal("score above 5 must be rejected")
	}
	if _, err := f.update(asReviewee, "PerformanceReview", id, f.svc.NormalizeReviewUpdate, map[string]any{"overall_score": 5}); !apperr.IsForbidden(err) {
		t.Fatalf("reviewee editing their review: want forbidden, got %v", err)
	}
	if _, err := f.update(asReviewer, "PerformanceReview", id, f.svc.NormalizeReviewUpdate, map[string]any{"overall_score": 4.256}); err != nil {
		t.Fatalf("score the review: %v", err)
	}

	if _, err := f.svc.SubmitReview(asReviewee, map[string]any{"id": id}); !apperr.IsForbidden(err) {
		t.Fatalf("reviewee submitting: want forbidden, got %v", err)
	}
	if _, err := f.svc.SubmitReview(asOther, map[string]any{"id": id}); !apperr.IsForbidden(err) {
		t.Fatalf("someone other than the reviewer submitting: want forbidden, got %v", err)
	}
	submitted, err := f.svc.SubmitReview(asReviewer, map[string]any{"id": id})
	if err != nil || status(t, submitted) != "submitted" {
		t.Fatalf("submit: %v %#v", err, submitted)
	}
	if submitted.(map[string]any)["overall_score"] != 4.26 {
		t.Fatalf("score is rounded to 2 decimals: %#v", submitted)
	}
	if _, err := f.update(asReviewer, "PerformanceReview", id, f.svc.NormalizeReviewUpdate, map[string]any{"overall_score": 3}); err == nil {
		t.Fatal("a submitted review cannot be edited")
	}

	if _, err := f.svc.RejectReview(asHR, entityplugin.RejectionRequest{ID: id}); err == nil {
		t.Fatal("reject needs a reason")
	}
	back, err := f.svc.RejectReview(asHR, entityplugin.RejectionRequest{ID: id, Reason: "add examples"})
	if err != nil || status(t, back) != "draft" || back.(map[string]any)["rejection_reason"] != "add examples" {
		t.Fatalf("reject: %v %#v", err, back)
	}
	if _, err := f.update(asOther, "PerformanceReview", id, f.svc.NormalizeReviewUpdate, map[string]any{"employee_id": other}); !apperr.IsForbidden(err) {
		t.Fatalf("re-pointing a review at yourself: want forbidden, got %v", err)
	}
	if _, err := f.svc.SubmitReview(asHR, map[string]any{"id": id}); err != nil {
		t.Fatalf("an approver may submit on the reviewer's behalf: %v", err)
	}
	// The reviewer holds approve too, but a review needs a second person.
	if _, err := f.svc.ApproveReview(f.as("00000000-0000-4000-8000-000000000402", reviewer), map[string]any{"id": id}); !apperr.IsForbidden(err) {
		t.Fatalf("reviewer approving their own review: want forbidden, got %v", err)
	}

	if _, err := f.svc.AcknowledgeReview(asReviewee, map[string]any{"id": id}); err == nil {
		t.Fatal("acknowledging before approval must fail")
	}
	if _, err := f.svc.ApproveReview(asReviewee, map[string]any{"id": id}); !apperr.IsForbidden(err) {
		t.Fatalf("reviewee approving: want forbidden, got %v", err)
	}
	approved, err := f.svc.ApproveReview(asHR, map[string]any{"id": id})
	if err != nil || status(t, approved) != "approved" || approved.(map[string]any)["approved_by_id"] != "00000000-0000-4000-8000-000000000401" {
		t.Fatalf("approve: %v %#v", err, approved)
	}
	if _, err := f.svc.ApproveReview(asHR, map[string]any{"id": id}); err == nil {
		t.Fatal("approving twice must fail")
	}
	if _, err := f.svc.AcknowledgeReview(asReviewer, map[string]any{"id": id}); !apperr.IsForbidden(err) {
		t.Fatalf("only the reviewee acknowledges: got %v", err)
	}
	acked, err := f.svc.AcknowledgeReview(asReviewee, map[string]any{"id": id})
	if err != nil || status(t, acked) != "acknowledged" {
		t.Fatalf("acknowledge: %v %#v", err, acked)
	}
}

func TestPerformanceReviewRejectsInvalid(t *testing.T) {
	f := newFixture(t)
	emp, reviewer := f.employee(t), f.employee(t)
	foreign := newFixture(t).employee(t)
	ctx := f.as("hr-user", "")
	cases := map[string]map[string]any{
		"self review":         {"employee_id": emp, "reviewer_id": emp, "review_period_start": "2026-01-01", "review_period_end": "2026-01-31"},
		"reversed period":     {"employee_id": emp, "reviewer_id": reviewer, "review_period_start": "2026-02-01", "review_period_end": "2026-01-31"},
		"missing period end":  {"employee_id": emp, "reviewer_id": reviewer, "review_period_start": "2026-02-01"},
		"foreign reviewee":    {"employee_id": foreign, "reviewer_id": reviewer, "review_period_start": "2026-01-01", "review_period_end": "2026-01-31"},
		"score below 1":       {"employee_id": emp, "reviewer_id": reviewer, "review_period_start": "2026-01-01", "review_period_end": "2026-01-31", "overall_score": 0},
		"score not a number":  {"employee_id": emp, "reviewer_id": reviewer, "review_period_start": "2026-01-01", "review_period_end": "2026-01-31", "overall_score": "great"},
		"missing reviewer id": {"employee_id": emp, "review_period_start": "2026-01-01", "review_period_end": "2026-01-31"},
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := f.create(ctx, "PerformanceReview", f.svc.NormalizeReviewCreate, data); err == nil {
				t.Fatal("expected rejection")
			}
		})
	}
}

func TestPerformanceGoalLifecycle(t *testing.T) {
	f := newFixture(t)
	ctx := f.as("hr-user", "")
	emp := f.employee(t)
	goal, err := f.create(ctx, "PerformanceGoal", f.svc.NormalizeGoalCreate, map[string]any{
		"employee_id": emp, "name": " Grow sales ", "target_value": "120.5", "due_date": "2026-12-31",
	})
	if err != nil {
		t.Fatalf("create goal: %v", err)
	}
	if goal["status"] != "draft" || goal["name"] != "Grow sales" || goal["target_value"] != 120.5 {
		t.Fatalf("goal: %#v", goal)
	}
	id := goal["id"].(string)
	if _, err := f.update(ctx, "PerformanceGoal", id, f.svc.NormalizeGoalUpdate, map[string]any{"status": "completed"}); err == nil {
		t.Fatal("draft -> completed must be rejected")
	}
	if _, err := f.update(ctx, "PerformanceGoal", id, f.svc.NormalizeGoalUpdate, map[string]any{"employee_id": f.employee(t)}); err == nil {
		t.Fatal("moving a goal to another employee must be rejected")
	}
	for _, next := range []string{"active", "completed"} {
		if _, err := f.update(ctx, "PerformanceGoal", id, f.svc.NormalizeGoalUpdate, map[string]any{"status": next}); err != nil {
			t.Fatalf("-> %s: %v", next, err)
		}
	}
	if _, err := f.update(ctx, "PerformanceGoal", id, f.svc.NormalizeGoalUpdate, map[string]any{"name": "Changed"}); err == nil {
		t.Fatal("a completed goal is final")
	}
	if _, err := f.create(ctx, "PerformanceGoal", f.svc.NormalizeGoalCreate, map[string]any{"employee_id": emp, "name": "X", "target_value": -1}); err == nil {
		t.Fatal("negative target must be rejected")
	}
	if _, err := f.create(ctx, "PerformanceGoal", f.svc.NormalizeGoalCreate, map[string]any{"employee_id": emp, "name": "X", "status": "completed"}); err == nil {
		t.Fatal("a new goal cannot start completed")
	}
}
