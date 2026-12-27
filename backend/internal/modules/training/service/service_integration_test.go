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
	trainingservice "github.com/LinearBits/linear-erp/internal/modules/training/service"
	trainingtypes "github.com/LinearBits/linear-erp/internal/modules/training/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func init() {
	entitywire.ManifestEntities([]pluginkit.Manifest{
		entityplugin.BuildPromotedManifest(trainingtypes.PluginSpec()),
		pluginkit.New("training_it").Title("Training IT").
			EntityWithListPolicy("employee", "employees", pluginkit.FlagStandardIsolation, []string{"user_id"}, nil).
			Build(),
	})
}

type fixedClock struct{ now time.Time }

func (c fixedClock) Now(context.Context) time.Time { return c.now }

type fixture struct {
	ctx       context.Context
	db        *pgxpool.Pool
	svc       *trainingservice.Service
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
	tenantID, companyID := testutil.FlowTestTenantUUID, "it-training-"+uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Flow Integration Tenant", "Training IT")
	port := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	reg := pluginkit.NewServiceRegistry()
	txMgr := typedrepo.NewTxManager(db)
	svc := trainingservice.New(depstest.Complete(pluginkit.ServiceDeps{CRUD: port,
		Registry: reg, TxMgr: txMgr, DB: db,
		Clock: fixedClock{now: time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)},
	}))
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-training-user", Role: "manager"})
	return &fixture{ctx: scoped, db: db, svc: svc, port: port, txMgr: txMgr, tenantID: tenantID, companyID: companyID}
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

func (f *fixture) create(entity string, normalize func(context.Context, map[string]any) error, data map[string]any) (map[string]any, error) {
	var out map[string]any
	err := f.txMgr.WithTx(f.ctx, func(ctx context.Context, _ db.Tx) error {
		if err := normalize(ctx, data); err != nil {
			return err
		}
		var err error
		out, err = f.port.Create(ctx, entity, data)
		return err
	})
	return out, err
}

func (f *fixture) update(entity, id string, normalize func(context.Context, string, map[string]any) error, data map[string]any) (map[string]any, error) {
	var out map[string]any
	err := f.txMgr.WithTx(f.ctx, func(ctx context.Context, _ db.Tx) error {
		if err := normalize(ctx, id, data); err != nil {
			return err
		}
		var err error
		out, err = f.port.Update(ctx, entity, id, data)
		return err
	})
	return out, err
}

func (f *fixture) course(t *testing.T, code, status string, renewal any) string {
	t.Helper()
	course, err := f.create("TrainingCourse", f.svc.NormalizeCourseCreate, map[string]any{
		"course_code": code, "name": "Course " + code, "course_type": "Safety",
		"duration_hours": 1.5, "renewal_months": renewal, "status": status,
	})
	if err != nil {
		t.Fatalf("create course: %v", err)
	}
	return course["id"].(string)
}

// must fails the test on err and returns the row.
func must(t *testing.T) func(out any, err error) map[string]any {
	return func(out any, err error) map[string]any {
		t.Helper()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return out.(map[string]any)
	}
}

func TestTrainingEnrollmentLifecycle(t *testing.T) {
	f := newFixture(t)
	row := must(t)
	courseID := f.course(t, "SAFE-1", "active", 12)
	emp := f.employee(t)

	enrollment, err := f.create("TrainingEnrollment", f.svc.NormalizeEnrollmentCreate, map[string]any{
		"employee_id": emp, "course_id": courseID, "due_date": "2026-10-31", "status": "completed", "score": 100,
	})
	if err != nil {
		t.Fatalf("enrol: %v", err)
	}
	if enrollment["status"] != "assigned" || enrollment["score"] != nil || enrollment["enrolled_at"] != "2026-09-25" {
		t.Fatalf("enrollment must start assigned today: %#v", enrollment)
	}
	id := enrollment["id"].(string)

	if _, err := f.create("TrainingEnrollment", f.svc.NormalizeEnrollmentCreate, map[string]any{"employee_id": emp, "course_id": courseID}); !apperr.IsConflict(err) {
		t.Fatalf("second open enrolment: want conflict, got %v", err)
	}
	if _, err := f.update("TrainingEnrollment", id, f.svc.NormalizeEnrollmentUpdate, map[string]any{"due_date": "2026-09-01"}); err == nil {
		t.Fatal("due date before enrollment must be rejected")
	}

	started := row(f.svc.StartEnrollment(f.ctx, map[string]any{"id": id}))
	if started["status"] != "in_progress" || started["started_at"] != "2026-09-25" {
		t.Fatalf("start: %#v", started)
	}
	if _, err := f.svc.StartEnrollment(f.ctx, map[string]any{"id": id}); err == nil {
		t.Fatal("starting twice must fail")
	}
	if _, err := f.svc.CompleteEnrollment(f.ctx, map[string]any{"id": id, "completed_at": "2026-09-27"}); err == nil {
		t.Fatal("completion in the future must fail")
	}
	if _, err := f.svc.CompleteEnrollment(f.ctx, map[string]any{"id": id, "score": 101}); err == nil {
		t.Fatal("score above 100 must fail")
	}
	done := row(f.svc.CompleteEnrollment(f.ctx, map[string]any{"id": id, "score": "87.456"}))
	if done["status"] != "completed" || done["completed_at"] != "2026-09-25" || done["expires_at"] != "2027-09-25" || done["score"] != 87.46 {
		t.Fatalf("complete: %#v", done)
	}
	if _, err := f.svc.CancelEnrollment(f.ctx, map[string]any{"id": id}); err == nil {
		t.Fatal("a completed enrollment cannot be cancelled")
	}
	if _, err := f.update("TrainingEnrollment", id, f.svc.NormalizeEnrollmentUpdate, map[string]any{"due_date": "2026-12-31"}); err == nil {
		t.Fatal("a completed enrollment is final")
	}

	again := row(f.create("TrainingEnrollment", f.svc.NormalizeEnrollmentCreate, map[string]any{"employee_id": emp, "course_id": courseID, "enrolled_at": "2026-09-01"}))
	cancelled := row(f.svc.CancelEnrollment(f.ctx, map[string]any{"id": again["id"]}))
	if cancelled["status"] != "cancelled" {
		t.Fatalf("cancel: %#v", cancelled)
	}

	noRenewal := f.course(t, "SKILL-1", "active", nil)
	quick := row(f.create("TrainingEnrollment", f.svc.NormalizeEnrollmentCreate, map[string]any{"employee_id": emp, "course_id": noRenewal, "enrolled_at": "2026-09-01"}))
	finished := row(f.svc.CompleteEnrollment(f.ctx, map[string]any{"id": quick["id"], "completed_at": "2026-09-10"}))
	if finished["expires_at"] != nil || finished["started_at"] != "2026-09-10" {
		t.Fatalf("a course without renewal never expires: %#v", finished)
	}
}

func TestMyTrainingKeepsEmployeeScopeAndCompletionHistory(t *testing.T) {
	f := newFixture(t)
	row := must(t)
	mine, peer := f.employee(t), f.employee(t)
	userID := uuid.NewString()
	if _, err := f.db.Exec(f.ctx, `INSERT INTO workspace_members (id, tenant_id, email, password_hash) VALUES ($1,$2,$3,'unused')`, userID, f.tenantID, userID+"@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(f.ctx, `UPDATE employees SET user_id=$1 WHERE id=$2`, userID, mine); err != nil {
		t.Fatal(err)
	}
	scope := tenant.WithScope(f.ctx, tenant.Scope{
		TenantID: f.tenantID, CompanyID: f.companyID, UserID: userID, EmployeeID: peer, Role: "viewer",
	})
	courseID := f.course(t, "SAFE-EMP", "active", 1)
	assign := func(employee, date string) string {
		t.Helper()
		return row(f.create("TrainingEnrollment", f.svc.NormalizeEnrollmentCreate, map[string]any{
			"employee_id": employee, "course_id": courseID, "enrolled_at": date,
		}))["id"].(string)
	}
	historical := assign(mine, "2026-01-01")
	completed := row(f.svc.CompleteEnrollment(f.ctx, map[string]any{"id": historical, "completed_at": "2026-01-31", "score": 0}))
	if completed["expires_at"] != "2026-02-28" {
		t.Fatalf("January 31 plus one calendar month must expire on February 28: %#v", completed)
	}
	if _, err := f.port.Archive(f.ctx, "TrainingEnrollment", historical, "retain in training history"); err != nil {
		t.Fatal(err)
	}
	active := assign(mine, "2026-09-01")
	other := assign(peer, "2026-09-01")
	list, err := f.svc.GetMyTraining(scope, trainingservice.MyTrainingRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Enrollments) != 2 || list.Enrollments[0].ID != active || !list.Enrollments[0].CanStart ||
		list.Enrollments[1].ID != historical || !list.Enrollments[1].Archived || list.Enrollments[1].CourseCode != "SAFE-EMP" ||
		list.Enrollments[1].Score == nil || *list.Enrollments[1].Score != 0 {
		t.Fatalf("unexpected training history: %+v", list.Enrollments)
	}
	for _, id := range []string{other, historical} {
		if _, err := f.svc.StartMyEnrollment(scope, trainingservice.StartMyTrainingRequest{ID: id}); !apperr.IsNotFound(err) {
			t.Fatalf("starting unavailable enrollment %s: want not found, got %v", id, err)
		}
	}
	if _, err := f.svc.StartMyEnrollment(scope, trainingservice.StartMyTrainingRequest{ID: active}); err != nil {
		t.Fatal(err)
	}

	current, err := f.svc.GetMyTraining(scope, trainingservice.MyTrainingRequest{})
	if err != nil || len(current.Enrollments) != 2 || current.Enrollments[0].Status != "in_progress" || current.Enrollments[0].CanStart {
		t.Fatalf("unexpected training after self-service start: %+v (%v)", current, err)
	}
	backdated := row(f.svc.CompleteEnrollment(f.ctx, map[string]any{"id": active, "completed_at": "2026-09-10"}))
	if backdated["started_at"] != "2026-09-10" || backdated["expires_at"] != "2026-10-10" {
		t.Fatalf("recording an earlier completion must keep the training dates in order: %#v", backdated)
	}
	if _, err := f.db.Exec(f.ctx, `INSERT INTO training_enrollments
		(id, tenant_id, company_id, employee_id, course_id, enrolled_at, started_at, completed_at, status)
		SELECT gen_random_uuid(), $1, $2, $3, $4, '2023-01-01'::date+n, '2023-01-01'::date+n, '2023-01-01'::date+n, 'completed'
		FROM generate_series(1,40) n`, f.tenantID, f.companyID, mine, courseID); err != nil {
		t.Fatal(err)
	}
	first, err := f.svc.GetMyTraining(scope, trainingservice.MyTrainingRequest{})
	if err != nil || len(first.Enrollments) != 40 || first.NextOffset == nil || *first.NextOffset != 40 {
		t.Fatalf("expected a full first page and next offset: %+v (%v)", first, err)
	}
	next, err := f.svc.GetMyTraining(scope, trainingservice.MyTrainingRequest{Offset: *first.NextOffset})
	if err != nil || len(next.Enrollments) != 2 || next.NextOffset != nil ||
		next.Enrollments[0].EnrolledAt != "2023-01-03" || next.Enrollments[1].EnrolledAt != "2023-01-02" {
		t.Fatalf("unexpected older training records: %+v (%v)", next, err)
	}
}

func TestTrainingRejects(t *testing.T) {
	f := newFixture(t)
	draft := f.course(t, "DRAFT-1", "", nil)
	active := f.course(t, "ACTIVE-1", "active", nil)
	emp := f.employee(t)
	foreign := newFixture(t)
	foreignEmp := foreign.employee(t)
	foreignCourse := foreign.course(t, "FOREIGN-1", "active", nil)

	cases := map[string]map[string]any{
		"draft course":      {"employee_id": emp, "course_id": draft},
		"foreign employee":  {"employee_id": foreignEmp, "course_id": active},
		"foreign course":    {"employee_id": emp, "course_id": foreignCourse},
		"missing employee":  {"course_id": active},
		"due before enroll": {"employee_id": emp, "course_id": active, "enrolled_at": "2026-09-10", "due_date": "2026-09-01"},
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := f.create("TrainingEnrollment", f.svc.NormalizeEnrollmentCreate, data); err == nil {
				t.Fatal("expected rejection")
			}
		})
	}

	if _, err := f.create("TrainingCourse", f.svc.NormalizeCourseCreate, map[string]any{"course_code": "ACTIVE-1", "name": "Dup"}); !apperr.IsConflict(err) {
		t.Fatalf("duplicate course code: want conflict, got %v", err)
	}
	for name, data := range map[string]map[string]any{
		"bad type":         {"course_code": "X1", "name": "X", "course_type": "cooking"},
		"zero duration":    {"course_code": "X2", "name": "X", "duration_hours": 0},
		"partial renewal":  {"course_code": "X3", "name": "X", "renewal_months": 1.5},
		"starts retired":   {"course_code": "X4", "name": "X", "status": "retired"},
		"foreign owner":    {"course_code": "X5", "name": "X", "owner_employee_id": foreignEmp},
		"missing name":     {"course_code": "X6"},
		"negative renewal": {"course_code": "X7", "name": "X", "renewal_months": -1},
	} {
		if _, err := f.create("TrainingCourse", f.svc.NormalizeCourseCreate, data); err == nil {
			t.Errorf("%s: expected rejection", name)
		}
	}
	if _, err := f.update("TrainingCourse", draft, f.svc.NormalizeCourseUpdate, map[string]any{"status": "retired"}); err == nil {
		t.Fatal("draft -> retired is not a course transition")
	}
	if _, err := f.update("TrainingCourse", active, f.svc.NormalizeCourseUpdate, map[string]any{"status": "retired"}); err != nil {
		t.Fatalf("active -> retired: %v", err)
	}
	if _, err := f.create("TrainingEnrollment", f.svc.NormalizeEnrollmentCreate, map[string]any{"employee_id": emp, "course_id": active}); err == nil {
		t.Fatal("a retired course takes no new enrollments")
	}
}

// An edit waits for a lifecycle action holding the enrolment and then sees
// its result, instead of writing over a row that is no longer open.
func TestTrainingEnrollmentEditWaitsForLifecycle(t *testing.T) {
	f := newFixture(t)
	courseID := f.course(t, "LOCK-1", "active", nil)
	enrollment, err := f.create("TrainingEnrollment", f.svc.NormalizeEnrollmentCreate, map[string]any{
		"employee_id": f.employee(t), "course_id": courseID,
	})
	if err != nil {
		t.Fatalf("enrol: %v", err)
	}
	id := enrollment["id"].(string)

	locked, release := make(chan struct{}), make(chan struct{})
	cancelled := make(chan error, 1)
	go func() {
		cancelled <- f.txMgr.WithTx(f.ctx, func(ctx context.Context, _ db.Tx) error {
			if _, _, err := f.port.ListForUpdate(ctx, trainingtypes.EntityTrainingEnrollment, map[string]any{"id": id}, 1, 0); err != nil {
				return err
			}
			if _, err := f.port.Update(ctx, trainingtypes.EntityTrainingEnrollment, id, map[string]any{"status": "cancelled"}); err != nil {
				return err
			}
			close(locked)
			<-release
			return nil
		})
	}()
	<-locked
	edited := make(chan error, 1)
	go func() {
		_, err := f.update("TrainingEnrollment", id, f.svc.NormalizeEnrollmentUpdate, map[string]any{"due_date": "2026-12-31"})
		edited <- err
	}()
	time.Sleep(200 * time.Millisecond)
	close(release)
	if err := <-cancelled; err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if err := <-edited; !apperr.IsBadRequest(err) {
		t.Fatalf("editing an enrollment cancelled underneath: want validation error, got %v", err)
	}
}
