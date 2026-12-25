//go:build integration

package http_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	exportservice "github.com/LinearBits/linear-erp/internal/modules/export/service"
	hrservice "github.com/LinearBits/linear-erp/internal/modules/hr/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type importWorld struct {
	*commsWorld
	imports *exportservice.ImportService
}

func newImportWorld(t *testing.T) *importWorld {
	w := &importWorld{commsWorld: newCommsWorld(t)}
	crud.Register("Employee", hrservice.NewService(w.deps).Employees())
	w.imports = exportservice.NewImportService(w.deps, w.deps.DB)
	return w
}

// colleague is somebody of the company who holds a role of its own.
func (w *importWorld) colleague(fields string, grants ...string) string {
	w.t.Helper()
	user := w.member("employee")
	role := seedCustomRole(w.ctx, w.t, w.db, w.tenantID, fields, grants...)
	w.exec(`UPDATE user_roles SET role_id = $2 WHERE member_id = $1`, user, role)
	return user
}

// as is ctx with the rights user has now.
func (w *importWorld) as(user string) context.Context {
	w.t.Helper()
	ctx, err := plugincaps.ContextForUser(w.scope(user), pluginkit.AuthorizationFromRegistry(w.deps.Registry),
		plugincaps.AuthorizeRequest{UserID: user, TenantID: w.tenantID, CompanyID: w.companyID})
	if err != nil {
		w.t.Fatal(err)
	}
	return ctx
}

func (w *importWorld) checked(ctx context.Context, in exportservice.NewImport, rows ...map[string]any) (exportservice.ImportRun, error) {
	w.t.Helper()
	in.TotalRows, in.RequestKey, in.FileName = len(rows), uuid.NewString(), "staff.csv"
	run, err := w.imports.Create(ctx, in)
	if err != nil {
		return run, err
	}
	lines := make([]exportservice.ImportRowInput, len(rows))
	for i, row := range rows {
		lines[i] = exportservice.ImportRowInput{Line: i + 2, Data: row}
	}
	if _, err := w.imports.AddRows(ctx, run.ID, lines); err != nil {
		w.t.Fatal(err)
	}
	run, err = w.imports.Check(ctx, run.ID)
	if err != nil {
		w.t.Fatal(err)
	}
	return run, nil
}

// What a file says about a line does not tell a value the reader may not see:
// neither by calling a guess unchanged, nor by finding a record by it.
func TestAnImportDoesNotGuessHiddenValues(t *testing.T) {
	w := newImportWorld(t)
	w.exec(`INSERT INTO employees (id, tenant_id, company_id, full_name, employee_number, employment_status, salary) VALUES ($1, $2, $3, 'Mona Ali', 'E-7', 'active', 5000)`,
		uuid.NewString(), w.tenantID, w.companyID)
	w.exec(`INSERT INTO customers (id, tenant_id, company_id, full_name, email) VALUES ($1, $2, $3, 'Amal', 'amal@example.com')`,
		uuid.NewString(), w.tenantID, w.companyID)
	clerk := w.as(w.colleague(`{"customer":{"email":false}}`, "employee:view", "employee:create", "employee:edit", "customer:view", "customer:create", "customer:edit"))

	byNumber := exportservice.NewImport{Entity: "Employee", OnMatch: "update", MatchField: "employee_number"}
	run, err := w.checked(clerk, byNumber,
		map[string]any{"employee_number": "E-7", "salary": 4000.0}, map[string]any{"employee_number": "E-7", "salary": 5000.0}, map[string]any{"employee_number": "E-7", "salary": 6000.0})
	if err != nil {
		t.Fatal(err)
	}
	said := map[string]int{}
	for _, note := range run.Notes {
		said[note.Status+": "+note.Message]++
	}
	if len(run.Notes) != 3 || len(said) != 1 {
		t.Errorf("the check tells the right salary from a wrong one: %v", said)
	}

	if run, err := w.checked(clerk, exportservice.NewImport{Entity: "Customer", OnMatch: "skip", MatchField: "email"},
		map[string]any{"full_name": "X", "email": "amal@example.com"}, map[string]any{"full_name": "Y", "email": "nobody@example.com"}); err == nil {
		t.Errorf("the check tells which address is a customer's: %+v %v", run.Counts, run.Notes)
	}
}

// An import runs with the rights of the person who started it, as they are at
// that moment.
func TestAnImportStopsWithTheRightsOfItsOwner(t *testing.T) {
	for name, withdraw := range map[string]string{
		"their role was taken away":   `UPDATE user_roles SET is_active = false WHERE member_id = $1`,
		"their account was suspended": `UPDATE workspace_members SET status = 'suspended' WHERE id = $1`,
		"their account was closed":    `UPDATE workspace_members SET is_active = false WHERE id = $1`,
		"their account was deleted":   `UPDATE workspace_members SET deleted_at = now() WHERE id = $1`,
		"their workspace was deleted": `UPDATE tenants SET deleted_at = now(), is_active = false WHERE id = (SELECT tenant_id FROM workspace_members WHERE id = $1)`,
	} {
		t.Run(name, func(t *testing.T) {
			w := newImportWorld(t)
			user := w.colleague(`{}`, "customer:view", "customer:create")
			run, err := w.checked(w.as(user), exportservice.NewImport{Entity: "Customer", OnMatch: "add"}, map[string]any{"full_name": "Late Arrival"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.imports.Start(w.as(user), run.ID); err != nil {
				t.Fatal(err)
			}
			w.exec(withdraw, user)
			w.imports.RunDue(w.ctx)
			if got := w.text(`SELECT count(*)::text FROM customers WHERE tenant_id = $1 AND full_name = 'Late Arrival'`, w.tenantID); got != "0" {
				t.Errorf("%s customers came in: %s", got, w.text(`SELECT status || ' ' || metadata::text FROM import_histories WHERE id = $1`, run.ID))
			}
		})
	}
}

// Archived records with the same name do not hide the one in use, which the
// import would then add again.
func TestAnImportFindsTheRecordAmongArchivedOnes(t *testing.T) {
	w := newImportWorld(t)
	keep := "zz-in-use-" + uuid.NewString()
	oldPrefix := "old-" + uuid.NewString() + "-"
	w.exec(`INSERT INTO departments (id, tenant_id, company_id, name, description) VALUES ($1, $2, $3, 'Sales', 'Shop')`, keep, w.tenantID, w.companyID)
	w.exec(`INSERT INTO departments (id, tenant_id, company_id, name, archived) SELECT $3 || n, $1, $2, 'Sales', true FROM generate_series(1, 120) n`, w.tenantID, w.companyID, oldPrefix)
	user := w.colleague(`{}`, "department:view", "department:create", "department:edit")
	run, err := w.checked(w.as(user), exportservice.NewImport{Entity: "Department", OnMatch: "update", MatchField: "name"}, map[string]any{"name": "sales", "description": "Online"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.imports.Start(w.as(user), run.ID); err != nil {
		t.Fatal(err)
	}
	w.imports.RunDue(w.ctx)
	if got := w.text(`SELECT string_agg(id || ' ' || description, ',') FROM departments WHERE tenant_id = $1 AND NOT archived`, w.tenantID); got != keep+" Online" {
		t.Errorf("in use: %s", got)
	}
}
