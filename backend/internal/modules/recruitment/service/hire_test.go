package service

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/recruitment/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type memoryCRUD struct {
	plugincaps.CRUDPort
	rows   map[string]map[string]any
	locked []string
}

func (p *memoryCRUD) Get(_ context.Context, entity, id string) (map[string]any, error) {
	if row, ok := p.rows[entity+"/"+id]; ok {
		return row, nil
	}
	return nil, apperr.NotFound(entity, id)
}

func (p *memoryCRUD) ListForUpdate(_ context.Context, entity string, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	id, _ := filters["id"].(string)
	p.locked = append(p.locked, entity+"/"+id)
	if row, ok := p.rows[entity+"/"+id]; ok {
		return []map[string]any{row}, 1, nil
	}
	return nil, 0, nil
}

// List matches equality filters; list hints (__…, include_archived) and
// archived rows are what the real port handles, so they are not modelled.
func (p *memoryCRUD) List(_ context.Context, entity string, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	var out []map[string]any
	for key, row := range p.rows {
		if !strings.HasPrefix(key, entity+"/") {
			continue
		}
		match := true
		for k, v := range filters {
			if strings.HasPrefix(k, "__") || k == "include_archived" || k == "tenant_id" || k == "company_id" {
				continue
			}
			if ops, ok := v.(map[string]any); ok {
				if want, ok := ops["$ne"]; ok && row[k] == want {
					match = false
				}
				if want, ok := ops["$ieq"].(string); ok {
					got, _ := row[k].(string)
					match = match && strings.EqualFold(strings.TrimSpace(got), strings.TrimSpace(want))
				}
			} else if row[k] != v {
				match = false
			}
		}
		if match {
			out = append(out, row)
		}
	}
	return out, int64(len(out)), nil
}

func (p *memoryCRUD) Update(_ context.Context, entity, id string, patch map[string]any) (map[string]any, error) {
	row := p.rows[entity+"/"+id]
	for k, v := range patch {
		row[k] = v
	}
	return row, nil
}

type memoryEmployees struct {
	crud.Service
	created []map[string]any
	fail    error
}

func (s *memoryEmployees) Create(_ context.Context, data map[string]any) (map[string]any, error) {
	if s.fail != nil {
		return nil, s.fail
	}
	row := map[string]any{"id": "emp-" + string(rune('0'+len(s.created)+1))}
	for k, v := range data {
		row[k] = v
	}
	s.created = append(s.created, row)
	return row, nil
}

func (s *memoryEmployees) Get(_ context.Context, id string) (map[string]any, error) {
	for _, row := range s.created {
		if row["id"] == id {
			return row, nil
		}
	}
	return nil, apperr.NotFound("Employee", id)
}

type rollbackTx struct{ calls int }

func (m *rollbackTx) WithTx(ctx context.Context, fn db.TxFunc) error {
	m.calls++
	return fn(ctx, nil)
}

func (m *rollbackTx) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return m.WithTx(ctx, fn)
}

type permissionSet struct {
	authztest.DenyAll
	denied map[string]bool
}

func (a permissionSet) CheckPermission(_ context.Context, resource, action string) error {
	if a.denied[resource+":"+action] {
		return apperr.Forbidden("denied " + resource + ":" + action)
	}
	return nil
}

func (a permissionSet) PassesDataScope(_ context.Context, entity string, _ map[string]any) bool {
	return !a.denied[entity+":scope"]
}

func (a permissionSet) StripReadRestrictedFields(_ context.Context, entity string, row map[string]any) map[string]any {
	if entity != "Employee" || !a.denied["employeecompensation:view"] {
		return row
	}
	out := maps.Clone(row)
	for _, f := range entitypolicy.EmployeeCompensationFields {
		delete(out, f)
	}
	return out
}

type hireFixture struct {
	svc       *Service
	port      *memoryCRUD
	employees *memoryEmployees
	tx        *rollbackTx
}

func newHireFixture(t *testing.T, status string, denied ...string) hireFixture {
	t.Helper()
	port := &memoryCRUD{rows: map[string]map[string]any{
		"JobPosting/post-1": {"id": "post-1", "name": "Store Manager", "employment_type": "full_time", "status": "active"},
		"JobApplication/app-1": {
			"id": "app-1", "status": status, "job_posting_id": "post-1",
			"candidate_name": "Mona Adel Hassan", "candidate_email": "mona@example.com",
		},
	}}
	deny := map[string]bool{}
	for _, d := range denied {
		deny[d] = true
	}
	reg := pluginkit.NewServiceRegistry()
	pluginkit.RegisterCapability(reg, pluginkit.AuthorizationCapability, plugincaps.AuthorizationPort(permissionSet{denied: deny}))

	employees := &memoryEmployees{}
	previous := crud.DefaultRegistry()
	crudReg := crud.NewServiceRegistry()
	crudReg.Register("Employee", employees)
	crud.SetDefaultRegistryForTest(crudReg)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })

	tx := &rollbackTx{}
	clock := pluginkit.FixedClock{Fixed: time.Date(2026, 9, 25, 14, 30, 0, 0, time.UTC)}
	return hireFixture{
		svc:       New(depstest.Complete(pluginkit.ServiceDeps{CRUD: plugincaps.CRUDPort(port), Registry: reg, TxMgr: tx, Clock: clock})),
		port:      port,
		employees: employees,
		tx:        tx,
	}
}

func hire(f hireFixture, hireDate string) (*HireApplicantResult, error) {
	return f.svc.HireApplicant(context.Background(), HireApplicantRequest{
		ID: "app-1", HireDate: hireDate,
	})
}

func TestHireApplicantDoesNotWriteOutsideRecordScope(t *testing.T) {
	f := newHireFixture(t, types.ApplicationOffer, "JobApplication:scope")
	if _, err := hire(f, "2026-11-01"); !apperr.IsNotFound(err) {
		t.Fatalf("out-of-scope application: want not found, got %v", err)
	}
	if len(f.employees.created) != 0 || f.port.rows["JobApplication/app-1"]["status"] != types.ApplicationOffer {
		t.Fatal("an out-of-scope hire changed an employee or application")
	}
}

func TestHireApplicantCreatesEmployeeAndLinksApplication(t *testing.T) {
	f := newHireFixture(t, types.ApplicationOffer)
	out, err := hire(f, "")
	if err != nil {
		t.Fatalf("hire: %v", err)
	}
	if f.tx.calls != 1 || len(f.port.locked) != 2 || f.port.locked[0] != "JobApplication/app-1" || f.port.locked[1] != "JobPosting/post-1" {
		t.Fatalf("hire must lock the application and its posting in one transaction: tx=%d locked=%v", f.tx.calls, f.port.locked)
	}
	if len(f.employees.created) != 1 {
		t.Fatalf("expected one employee, got %d", len(f.employees.created))
	}
	emp := f.employees.created[0]
	for field, want := range map[string]any{
		"full_name": "Mona Adel Hassan", "first_name": "Mona", "last_name": "Adel Hassan",
		"email": "mona@example.com", "job_title": "Store Manager",
		"employment_type": "full_time", "employment_status": "active",
	} {
		if emp[field] != want {
			t.Errorf("employee %s = %v, want %v", field, emp[field], want)
		}
	}
	for _, dropped := range []string{"position", "status"} {
		if _, ok := emp[dropped]; ok {
			t.Errorf("employee carries dropped column %s", dropped)
		}
	}
	if _, exists := emp["hire_date"]; exists {
		t.Errorf("an omitted hire date should use the employee service's company date")
	}
	app := out.Application
	if app["status"] != types.ApplicationHired || app["employee_id"] != emp["id"] || app["hired_at"] == nil {
		t.Fatalf("application not linked to its employee: %v", app)
	}
	if out.Employee["id"] != emp["id"] {
		t.Fatalf("result employee mismatch: %v", out.Employee)
	}
}

// A candidate already on the staff is hired as that employee; a former
// employee's email is refused until their record is reactivated.
func TestHireApplicantReusesTheEmployeeWithTheEmail(t *testing.T) {
	f := newHireFixture(t, types.ApplicationOffer)
	f.port.rows["Employee/emp-9"] = map[string]any{"id": "emp-9", "email": " Mona@Example.com ", "full_name": "Mona", "employment_status": "active"}
	out, err := hire(f, "")
	if err != nil {
		t.Fatalf("hire: %v", err)
	}
	if len(f.employees.created) != 0 || out.Application["employee_id"] != "emp-9" {
		t.Fatalf("created=%d application=%v, want linked to emp-9", len(f.employees.created), out.Application)
	}

	f = newHireFixture(t, types.ApplicationOffer)
	f.port.rows["Employee/emp-9"] = map[string]any{"id": "emp-9", "email": " Mona@Example.com ", "full_name": "Mona", "employment_status": "terminated"}
	if _, err := hire(f, ""); err == nil || !apperr.IsConflict(err) || len(f.employees.created) != 0 {
		t.Fatalf("former employee: err=%v created=%d", err, len(f.employees.created))
	}
}

func TestHireApplicantIsIdempotent(t *testing.T) {
	f := newHireFixture(t, types.ApplicationOffer)
	first, err := hire(f, "2026-10-01")
	if err != nil {
		t.Fatalf("first hire: %v", err)
	}
	second, err := hire(f, "2026-10-05")
	if err != nil {
		t.Fatalf("second hire: %v", err)
	}
	if len(f.employees.created) != 1 {
		t.Fatalf("a repeated hire created %d employees", len(f.employees.created))
	}
	if second.Employee["id"] != first.Employee["id"] || second.Application["employee_id"] != first.Employee["id"] {
		t.Fatalf("repeated hire did not return the original employee: %v vs %v", second.Employee, first.Employee)
	}
	if got := first.Employee["hire_date"]; got != "2026-10-01" {
		t.Fatalf("explicit hire_date ignored: %v", got)
	}
}

func TestHireApplicantRejects(t *testing.T) {
	cases := []struct {
		name     string
		status   string
		denied   []string
		hireDate string
		want     string
	}{
		{"applied", types.ApplicationApplied, nil, "", "offer stage"},
		{"interview", types.ApplicationInterview, nil, "", "offer stage"},
		{"rejected", types.ApplicationRejected, nil, "", "offer stage"},
		{"no employee:create", types.ApplicationOffer, []string{"employee:create"}, "", "denied employee:create"},
		{"bad hire date", types.ApplicationOffer, nil, "01/10/2026", "hire_date"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newHireFixture(t, tc.status, tc.denied...)
			_, err := hire(f, tc.hireDate)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
			if len(f.employees.created) != 0 {
				t.Fatal("a refused hire created an employee")
			}
			if f.port.rows["JobApplication/app-1"]["status"] != tc.status {
				t.Fatal("a refused hire changed the application")
			}
		})
	}
}

func TestHireApplicantEmployeeFailureLeavesApplication(t *testing.T) {
	f := newHireFixture(t, types.ApplicationOffer)
	f.employees.fail = errors.New("email is required")
	if _, err := hire(f, ""); err == nil {
		t.Fatal("expected employee creation failure to fail the hire")
	}
	if f.port.rows["JobApplication/app-1"]["status"] != types.ApplicationOffer {
		t.Fatal("application moved to hired without an employee")
	}
}

func TestHireApplicantMissingApplication(t *testing.T) {
	f := newHireFixture(t, types.ApplicationOffer)
	_, err := f.svc.HireApplicant(context.Background(), HireApplicantRequest{ID: "nope"})
	if !apperr.IsNotFound(err) {
		t.Fatalf("expected not found, got %v", err)
	}
	if _, err := f.svc.HireApplicant(context.Background(), HireApplicantRequest{}); err == nil {
		t.Fatal("expected an id to be required")
	}
}

func TestHireApplicantRegisteredWithStrictPayload(t *testing.T) {
	f := newHireFixture(t, types.ApplicationOffer)
	reg := functions.NewRegistry()
	RegisterFunctions(reg, f.svc)
	for _, fn := range types.PluginSpec().Functions {
		if !reg.Has(fn) {
			t.Fatalf("function %q declared in PluginSpec but not registered", fn)
		}
	}
	raw, _ := json.Marshal(map[string]any{"id": "app-1", "status": "hired"})
	if _, err := reg.Dispatch(context.Background(), types.FunctionHireApplicant, raw); err == nil {
		t.Fatal("client-sent status must be rejected by the strict payload")
	}
	raw, _ = json.Marshal(map[string]any{"id": "app-1"})
	if _, err := reg.Dispatch(context.Background(), types.FunctionHireApplicant, raw); err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if len(f.employees.created) != 1 {
		t.Fatal("dispatch did not hire")
	}
}
