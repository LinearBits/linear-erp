package service

import (
	"context"
	"math"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestDepartmentSaveNamesTheDepartment(t *testing.T) {
	data := map[string]any{"name": " Sales ", "manager_id": "e1", "budget": "12000", "is_active": true}
	if err := normalizeDepartment(data, true); err != nil {
		t.Fatal(err)
	}
	if data["name"] != "Sales" || data["manager_id"] != "e1" || data["budget"] != 12000.0 || data["is_active"] != true {
		t.Fatalf("department = %v", data)
	}
	if err := normalizeDepartment(map[string]any{"name": "Sales", "status": "active"}, true); err == nil {
		t.Fatal("a payroll status must be refused")
	}
	if err := normalizeDepartment(map[string]any{"name": "Sales", "is_system": true}, true); err == nil {
		t.Fatal("a save must not make a department a system one")
	}
	if err := normalizeDepartment(map[string]any{"name": "  "}, true); err == nil {
		t.Fatal("a department needs a name")
	}
	if err := normalizeDepartment(map[string]any{"description": "Retail"}, false); err != nil {
		t.Fatalf("description: %v", err)
	}
}

func TestDepartmentBudget_ValidatesNumericValues(t *testing.T) {
	for _, create := range []bool{true, false} {
		for _, raw := range []any{-1, -1.5, "-1", math.NaN(), math.Inf(1), true} {
			if err := normalizeDepartment(map[string]any{"name": "Sales", "budget": raw}, create); err == nil {
				t.Fatalf("accepted department budget %#v (create=%v)", raw, create)
			}
		}
		data := map[string]any{"name": "Sales", "budget": 1200}
		if err := normalizeDepartment(data, create); err != nil || data["budget"] != 1200.0 {
			t.Fatalf("valid budget normalization: %#v, %v", data, err)
		}
	}
}

func TestDepartmentUpdate_DoesNotTreatStoredSystemFieldsAsWrites(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Department", map[string]any{
		"id": "d1", "name": "Sales", "is_active": true, "is_system": false,
	})
	svc := employeeWriteTestService(repo)
	if _, err := svc.Departments().Update(context.Background(), "d1", map[string]any{"name": "Retail"}); err != nil {
		t.Fatalf("ordinary department edit rejected stored fields: %v", err)
	}
	stored, err := repo.Get(context.Background(), "Department", "d1")
	if err != nil || stored["name"] != "Retail" || stored["is_system"] != false {
		t.Fatalf("stored department = %#v, err = %v", stored, err)
	}
	// The edit form sends the whole record back; a changed server field in it
	// is dropped, not written.
	form := map[string]any{"id": "d1", "name": "Stores", "is_active": true, "is_system": true}
	if _, err := svc.Departments().Update(context.Background(), "d1", form); err != nil {
		t.Fatalf("an edit that echoes the stored record: %v", err)
	}
	stored, err = repo.Get(context.Background(), "Department", "d1")
	if err != nil || stored["name"] != "Stores" || stored["is_system"] != false {
		t.Fatalf("stored department after the form save = %#v, err = %v", stored, err)
	}
}

func TestRefuseReportingCycle(t *testing.T) {
	parents := map[string]string{"sales": "ops", "ops": "hq", "hq": ""}
	get := func(_ context.Context, id string) (map[string]any, error) {
		parent, ok := parents[id]
		if !ok {
			return nil, apperr.NotFound("Department", id)
		}
		return map[string]any{"parent_department_id": parent}, nil
	}
	for _, tc := range []struct {
		id, parent string
		refused    bool
	}{
		{"hq", "hq", true},       // itself
		{"hq", "sales", true},    // a department below it
		{"sales", "hq", false},   // moving up the tree
		{"new", "sales", false},  // a new branch
		{"hq", "", false},        // no parent
		{"hq", "missing", false}, // left to the foreign key
	} {
		err := refuseReportingCycle(context.Background(), get, tc.id, tc.parent, "parent_department_id", "cycle")
		if (err != nil) != tc.refused {
			t.Errorf("%s under %q: err = %v, refused want %v", tc.id, tc.parent, err, tc.refused)
		}
	}
}

func TestDeletingStaffedDepartmentIsExplained(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedTestCompanies(repo)
	scope := map[string]any{"tenant_id": "tenant-test", "company_id": "company-test"}
	with := func(fields map[string]any) map[string]any {
		for k, v := range scope {
			fields[k] = v
		}
		return fields
	}
	repo.Seed("Department", with(map[string]any{"id": "d-sales", "name": "Sales"}))
	repo.Seed("Department", with(map[string]any{"id": "d-floor", "name": "Floor", "parent_department_id": "d-sales"}))
	repo.Seed("Department", with(map[string]any{"id": "d-empty", "name": "Empty"}))
	repo.Seed("Employee", with(map[string]any{"id": "e1", "full_name": "Mai", "department_id": "d-floor"}))
	svc := newLeaveTestService(repo).(*DefaultService)
	ctx := testutil.AdminContext(t)
	if err := svc.refuseDeletingStaffedDepartment(ctx, "d-floor"); !apperr.IsConflict(err) {
		t.Fatalf("staffed department: %v", err)
	}
	if err := svc.refuseDeletingStaffedDepartment(ctx, "d-sales"); !apperr.IsConflict(err) {
		t.Fatalf("department with a sub-department: %v", err)
	}
	if err := svc.refuseDeletingStaffedDepartment(ctx, "d-empty"); err != nil {
		t.Fatalf("empty department: %v", err)
	}

	// Lists leave archived rows out unless asked; an archived employee still
	// holds the department (the database refuses the delete over them).
	repo.Seed("Department", with(map[string]any{"id": "d-closed", "name": "Closed"}))
	repo.Seed("Employee", with(map[string]any{"id": "e-left", "full_name": "Old", "department_id": "d-closed", "archived": true}))
	repo.ListFilterFunc = func(_ string, filters map[string]any, items []map[string]any) []map[string]any {
		var out []map[string]any
		for _, it := range items {
			archivedHidden := it["archived"] == true && filters["include_archived"] != true
			if !archivedHidden && it["department_id"] == filters["department_id"] && it["parent_department_id"] == filters["parent_department_id"] {
				out = append(out, it)
			}
		}
		return out
	}
	if err := svc.refuseDeletingStaffedDepartment(ctx, "d-closed"); !apperr.IsConflict(err) {
		t.Fatalf("department held by an archived employee: %v", err)
	}
}
