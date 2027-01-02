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
	benefitsservice "github.com/LinearBits/linear-erp/internal/modules/benefits/service"
	benefitstypes "github.com/LinearBits/linear-erp/internal/modules/benefits/types"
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
	// The entities this module touches: its own and the HR employee.
	entitywire.ManifestEntities([]pluginkit.Manifest{
		entityplugin.BuildPromotedManifest(benefitstypes.PluginSpec()),
		pluginkit.New("benefits_it").Title("Benefits IT").
			EntityWithListPolicy("employee", "employees", pluginkit.FlagStandardIsolation, []string{"user_id"}, nil).
			Build(),
	})
}

type fixture struct {
	ctx       context.Context
	db        *pgxpool.Pool
	svc       *benefitsservice.Service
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
	tenantID, companyID := testutil.FlowTestTenantUUID, "it-benefits-"+uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Flow Integration Tenant", "Benefits IT")
	port := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	reg := pluginkit.NewServiceRegistry()
	txMgr := typedrepo.NewTxManager(db)
	svc := benefitsservice.New(depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: reg, TxMgr: txMgr, DB: db}))
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-benefits-user", Role: "tenant_admin"})
	return &fixture{ctx: scoped, db: db, svc: svc, port: port, txMgr: txMgr, tenantID: tenantID, companyID: companyID}
}

func (f *fixture) employee(t *testing.T, status string) string {
	t.Helper()
	id := uuid.NewString()
	if _, err := f.db.Exec(f.ctx, `INSERT INTO employees (id, tenant_id, company_id, first_name, last_name, employment_status)
		VALUES ($1, $2, $3, 'Test', 'Employee', $4)`, id, f.tenantID, f.companyID, status); err != nil {
		t.Fatalf("seed employee: %v", err)
	}
	return id
}

// create runs the generic entity create the way the CRUD service does:
// normalize, then insert, in one transaction.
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

func (f *fixture) plan(t *testing.T, code, status string) map[string]any {
	t.Helper()
	plan, err := f.create("BenefitPlan", f.svc.NormalizePlanCreate, map[string]any{
		"plan_code": code, "name": "Plan " + code, "plan_type": "Dental",
		"employee_cost": 25.555, "employer_cost": "100.005", "status": status,
	})
	if err != nil {
		t.Fatalf("create plan: %v", err)
	}
	return plan
}

func TestBenefitsEnrollmentLifecycle(t *testing.T) {
	f := newFixture(t)
	plan := f.plan(t, "DEN-1", "active")
	if plan["plan_type"] != "dental" || plan["employee_cost"] != 25.56 || plan["employer_cost"] != 100.01 {
		t.Fatalf("plan not normalized: %#v", plan)
	}
	planID := plan["id"].(string)
	emp := f.employee(t, "active")

	enrol := func(data map[string]any) (map[string]any, error) {
		return f.create("BenefitEnrollment", f.svc.NormalizeEnrollmentCreate, data)
	}

	enrollment, err := enrol(map[string]any{
		"employee_id": emp, "benefit_plan_id": planID, "enrollment_date": "2026-01-01",
		"status": "terminated", "end_date": "2026-02-01",
	})
	if err != nil {
		t.Fatalf("enrol: %v", err)
	}
	if enrollment["status"] != "active" || enrollment["end_date"] != nil {
		t.Fatalf("client status/end_date must be ignored: %#v", enrollment)
	}
	if enrollment["employee_cost"] != 25.56 || enrollment["coverage_level"] != "employee" {
		t.Fatalf("costs default to the plan's: %#v", enrollment)
	}
	if _, err := f.update("BenefitPlan", planID, f.svc.NormalizePlanUpdate, map[string]any{"pre_tax": true}); !apperr.IsConflict(err) {
		t.Fatalf("changing the tax treatment of active coverage: want conflict, got %v", err)
	}
	id := enrollment["id"].(string)
	enrollments := crud.NewCRUDServiceFromDeps(crud.EntityConfig{
		EntityName: benefitstypes.EntityBenefitEnrollment, Archivable: true,
		AfterLifecycle: f.svc.ValidateEnrollmentLifecycle,
	}, depstest.Complete(pluginkit.ServiceDeps{CRUD: f.port, TxMgr: f.txMgr, DB: f.db}))
	if _, err := enrollments.Archive(f.ctx, id); !apperr.IsConflict(err) {
		t.Fatalf("archiving active coverage: want conflict, got %v", err)
	}

	if _, err := enrol(map[string]any{"employee_id": emp, "benefit_plan_id": planID, "enrollment_date": "2026-03-01"}); !apperr.IsConflict(err) {
		t.Fatalf("second active enrolment: want conflict, got %v", err)
	}

	if _, err := f.update("BenefitEnrollment", id, f.svc.NormalizeEnrollmentUpdate, map[string]any{"employee_id": f.employee(t, "active")}); err == nil {
		t.Fatal("changing the employee must be rejected")
	}
	updated, err := f.update("BenefitEnrollment", id, f.svc.NormalizeEnrollmentUpdate, map[string]any{"employee_cost": 10.125, "status": "terminated"})
	if err != nil {
		t.Fatalf("edit costs: %v", err)
	}
	if updated["employee_cost"] != 10.13 || updated["status"] != "active" {
		t.Fatalf("edit must round costs and ignore status: %#v", updated)
	}

	if _, err := f.update("BenefitPlan", planID, f.svc.NormalizePlanUpdate, map[string]any{"status": "retired"}); !apperr.IsConflict(err) {
		t.Fatalf("retiring a plan with active enrolments: want conflict, got %v", err)
	}

	if _, err := f.svc.TerminateEnrollment(f.ctx, map[string]any{"id": id, "end_date": "2025-12-31"}); err == nil {
		t.Fatal("end before start must be rejected")
	}
	terminated, err := f.svc.TerminateEnrollment(f.ctx, map[string]any{"id": id, "end_date": "2026-06-30", "reason": "left plan"})
	if err != nil {
		t.Fatalf("terminate: %v", err)
	}
	row := terminated.(map[string]any)
	if row["status"] != "terminated" || row["end_date"] != "2026-06-30" || row["termination_reason"] != "left plan" {
		t.Fatalf("terminated row: %#v", row)
	}
	if _, err := f.svc.TerminateEnrollment(f.ctx, map[string]any{"id": id, "end_date": "2026-07-01"}); err == nil {
		t.Fatal("terminating twice must be rejected")
	}
	if _, err := f.update("BenefitEnrollment", id, f.svc.NormalizeEnrollmentUpdate, map[string]any{"employee_cost": 1}); err == nil {
		t.Fatal("a terminated enrollment cannot be edited")
	}

	if _, err := enrollments.Archive(f.ctx, id); err != nil {
		t.Fatalf("archive coverage with an end date: %v", err)
	}
	if _, err := f.update("BenefitPlan", planID, f.svc.NormalizePlanUpdate, map[string]any{"pre_tax": true}); !apperr.IsConflict(err) {
		t.Fatalf("changing the tax treatment of archived coverage: want conflict, got %v", err)
	}
	if _, err := enrol(map[string]any{"employee_id": emp, "benefit_plan_id": planID, "enrollment_date": "2026-06-30"}); !apperr.IsConflict(err) {
		t.Fatalf("re-enrolling on the archived record's last covered day: want conflict, got %v", err)
	}
	again, err := enrol(map[string]any{"employee_id": emp, "benefit_plan_id": planID, "enrollment_date": "2026-07-01"})
	if err != nil {
		t.Fatalf("re-enrol after termination: %v", err)
	}
	againID := again["id"].(string)
	for _, tc := range []struct {
		start   string
		overlap bool
	}{
		{"2026-06-30", true},
		{"2026-01-15", true},
		{"2026-07-15", false},
	} {
		_, err := f.update("BenefitEnrollment", againID, f.svc.NormalizeEnrollmentUpdate, map[string]any{"enrollment_date": tc.start})
		if tc.overlap && !apperr.IsConflict(err) {
			t.Fatalf("moving the start to %s overlaps the terminated coverage: want conflict, got %v", tc.start, err)
		}
		if !tc.overlap && err != nil {
			t.Fatalf("moving the start to %s: %v", tc.start, err)
		}
	}
}

func TestBenefitsEnrollmentRejects(t *testing.T) {
	f := newFixture(t)
	draft := f.plan(t, "MED-DRAFT", "")
	if draft["status"] != "draft" {
		t.Fatalf("plans start as draft: %#v", draft)
	}
	active := f.plan(t, "MED-ACTIVE", "active")
	emp := f.employee(t, "active")

	other := newFixture(t)
	foreignEmp := other.employee(t, "active")
	foreignPlan := other.plan(t, "FOREIGN", "active")

	cases := []struct {
		name string
		data map[string]any
	}{
		{"draft plan", map[string]any{"employee_id": emp, "benefit_plan_id": draft["id"], "enrollment_date": "2026-01-01"}},
		{"employee of another company", map[string]any{"employee_id": foreignEmp, "benefit_plan_id": active["id"], "enrollment_date": "2026-01-01"}},
		{"plan of another company", map[string]any{"employee_id": emp, "benefit_plan_id": foreignPlan["id"], "enrollment_date": "2026-01-01"}},
		{"terminated employee", map[string]any{"employee_id": f.employee(t, "terminated"), "benefit_plan_id": active["id"], "enrollment_date": "2026-01-01"}},
		{"resigned employee", map[string]any{"employee_id": f.employee(t, "resigned"), "benefit_plan_id": active["id"], "enrollment_date": "2026-01-01"}},
		{"missing date", map[string]any{"employee_id": emp, "benefit_plan_id": active["id"]}},
		{"bad date", map[string]any{"employee_id": emp, "benefit_plan_id": active["id"], "enrollment_date": "01/02/2026"}},
		{"negative cost", map[string]any{"employee_id": emp, "benefit_plan_id": active["id"], "enrollment_date": "2026-01-01", "employer_cost": -1}},
		{"bad coverage", map[string]any{"employee_id": emp, "benefit_plan_id": active["id"], "enrollment_date": "2026-01-01", "coverage_level": "pets"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := f.create("BenefitEnrollment", f.svc.NormalizeEnrollmentCreate, tc.data); err == nil {
				t.Fatal("expected rejection")
			}
		})
	}

	if _, err := f.create("BenefitPlan", f.svc.NormalizePlanCreate, map[string]any{"plan_code": "MED-ACTIVE", "name": "Dup"}); !apperr.IsConflict(err) {
		t.Fatalf("duplicate plan code: want conflict, got %v", err)
	}
	if _, err := f.create("BenefitPlan", f.svc.NormalizePlanCreate, map[string]any{"plan_code": "med-active", "name": "Dup case"}); !apperr.IsConflict(err) {
		t.Fatalf("case-variant duplicate plan code: want conflict, got %v", err)
	}
	archivedPlan, err := f.create("BenefitPlan", f.svc.NormalizePlanCreate, map[string]any{"plan_code": "MED-ARCH", "name": "Archivable", "status": "active"})
	if err != nil {
		t.Fatalf("create archivable plan: %v", err)
	}
	archivedID := archivedPlan["id"].(string)
	if _, err := repository.NewPostgresEntityRepository(f.db).Archive(f.ctx, "BenefitPlan", archivedID, ""); err != nil {
		t.Fatalf("archive plan: %v", err)
	}
	if _, err := f.create("BenefitPlan", f.svc.NormalizePlanCreate, map[string]any{"plan_code": "med-arch", "name": "Reuse archived code"}); !apperr.IsConflict(err) {
		t.Fatalf("reusing archived plan code: want conflict, got %v", err)
	}
	if _, err := f.create("BenefitEnrollment", f.svc.NormalizeEnrollmentCreate, map[string]any{"employee_id": emp, "benefit_plan_id": archivedID, "enrollment_date": "2026-01-01"}); err == nil {
		t.Fatal("expected enrollment on archived plan to fail")
	}
	if _, err := f.create("BenefitEnrollment", f.svc.NormalizeEnrollmentCreate, map[string]any{"employee_id": emp, "benefit_plan_id": active["id"], "enrollment_date": "2026-01-01"}); err != nil {
		t.Fatalf("enroll active plan: %v", err)
	}
	if err := f.svc.ValidatePlanLifecycle(f.ctx, active["id"].(string), crud.LifecycleArchive, active); !apperr.IsConflict(err) {
		t.Fatalf("archiving plan with active enrollment: want conflict, got %v", err)
	}
	if _, err := f.create("BenefitPlan", f.svc.NormalizePlanCreate, map[string]any{"plan_code": "X", "name": "X", "status": "retired"}); err == nil {
		t.Fatal("a new plan cannot start retired")
	}
	if _, err := f.update("BenefitPlan", draft["id"].(string), f.svc.NormalizePlanUpdate, map[string]any{"status": "retired"}); err == nil {
		t.Fatal("draft -> retired is not a plan transition")
	}
	if _, err := f.update("BenefitPlan", draft["id"].(string), f.svc.NormalizePlanUpdate, map[string]any{"status": "active"}); err != nil {
		t.Fatalf("draft -> active: %v", err)
	}
}
