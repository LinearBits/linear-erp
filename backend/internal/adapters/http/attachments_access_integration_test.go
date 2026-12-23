//go:build integration

package http_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// seedCustomRole adds a role of the tenant's own, built on the employee role,
// with grants ("resource:action") on top and fields hidden, and returns its id.
func seedCustomRole(ctx context.Context, t *testing.T, pool *pgxpool.Pool, tenantID, fields string, grants ...string) string {
	t.Helper()
	policies, custom := platformauth.GetRolePolicyLoaderForInvalidation(), platformauth.GetCustomRoleLoaderForInvalidation()
	platformauth.SetRolePolicyLoader(platformauth.NewRolePolicyLoader(platformauth.NewPoolDBTX(pool)))
	platformauth.SetCustomRoleLoader(platformauth.NewCustomRoleLoader(platformauth.NewPoolDBTX(pool)))
	t.Cleanup(func() {
		platformauth.SetRolePolicyLoader(policies)
		platformauth.SetCustomRoleLoader(custom)
	})
	id := uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO roles (id, tenant_id, name, base_role_type, is_system_role, data_scope, field_permissions)
		VALUES ($1, $2, $1, 'employee', false, '{"type":"company"}', $3)`, id, tenantID, fields); err != nil {
		t.Fatal(err)
	}
	for _, grant := range grants {
		resource, action, _ := strings.Cut(grant, ":")
		if _, err := pool.Exec(ctx, `INSERT INTO role_permissions (id, tenant_id, role_id, resource, action, granted) VALUES ($1, $2, $3, $4, $5, true)`,
			uuid.NewString(), tenantID, id, resource, action); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

// customRole is a caller who holds a role of the tenant's own.
func (f *attachmentsFixture) customRole(ctx context.Context, user, fields string, grants ...string) fileCaller {
	f.t.Helper()
	return fileCaller{
		tenantID: f.tenantID, company: f.company, user: user, role: "employee",
		roleID: seedCustomRole(ctx, f.t, testutil.OpenIntegrationPool(f.t, ctx), f.tenantID, fields, grants...),
	}
}

// The rules on a record's files hold however its type is spelled.
func TestAttachments_RulesHoldForEverySpelling(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	f := newAttachmentsFixture(t, ctx)
	pool := testutil.OpenIntegrationPool(t, ctx)
	employee := uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Mona Ali')`,
		employee, f.tenantID, f.company); err != nil {
		t.Fatal(err)
	}
	for _, spelling := range []string{"employee", "EMPLOYEE", "employees", "Employees", "em_ployee", "employee_", "Employee%20", "hr.employee"} {
		if rec := f.upload(f.as("tenant_admin"), spelling, employee, "id.pdf", pdfBytes, ""); rec.Code < 400 || rec.Code >= 500 {
			t.Errorf("a personal document went on the staff directory record as %q: %d %s", spelling, rec.Code, rec.Body.String())
		}
	}
	order := uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO purchase_orders (id, tenant_id, company_id, status) VALUES ($1, $2, $3, 'draft')`,
		order, f.tenantID, f.company); err != nil {
		t.Fatal(err)
	}
	f.id(f.upload(f.as("tenant_admin"), "PurchaseOrder", order, "quote.pdf", pdfBytes, ""))
	grants := []string{"purchaseorder:view", "purchaseorder:edit", "product:view"}
	if out, err := f.call(f.customRole(ctx, "it-buyer", `{}`, grants...), "listAttachments", map[string]any{"entity_type": "PurchaseOrder", "entity_id": order}); err != nil || len(out["items"].([]any)) != 1 {
		t.Fatalf("a buyer lists %v, %v", out, err)
	}
	buyer := f.customRole(ctx, "it-buyer", `{"product":{"cost_price":false}}`, grants...)
	for _, spelling := range []string{"PurchaseOrder", "purchase_order", "purchaseorders", "purchase_orders", "PurchaseOrders", "po", "purchase-order"} {
		out, err := f.call(buyer, "listAttachments", map[string]any{"entity_type": spelling, "entity_id": order})
		if items, _ := out["items"].([]any); err == nil && len(items) > 0 {
			t.Errorf("a role without product cost lists a supplier's quote as %q: %v", spelling, out)
		}
		if rec := f.upload(buyer, spelling, order, "x.pdf", pdfBytes, ""); rec.Code == http.StatusOK {
			t.Errorf("a role without product cost added a file as %q", spelling)
		}
	}
}

// A contract says what a person is paid: its scan is for them and for whoever
// may see pay. The scan of a checked identity paper is not for its owner to
// change, whatever else their role lets them do with other people's papers.
func TestAttachments_StaffPapers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	f := newAttachmentsFixture(t, ctx)
	pool := testutil.OpenIntegrationPool(t, ctx)
	clerk := f.customRole(ctx, "it-clerk", `{}`, "employee:view", "employeedocument:view", "employeedocument:edit", "employeedocument:approve", "employmentcontract:view", "employmentcontract:edit")
	clerk.employee = uuid.NewString()
	colleague, contract, ownContract, passport, theirs := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO employees (id, tenant_id, company_id, full_name, user_id) VALUES ($1, $2, $3, 'Clerk', NULL)`, []any{clerk.employee}},
		{`INSERT INTO employees (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Mona Ali')`, []any{colleague}},
		{`INSERT INTO employment_contracts (id, tenant_id, company_id, employee_id, contract_type, starts_on) VALUES ($1, $2, $3, $4, 'permanent', '2026-01-01')`, []any{contract, colleague}},
		{`INSERT INTO employment_contracts (id, tenant_id, company_id, employee_id, contract_type, starts_on) VALUES ($1, $2, $3, $4, 'permanent', '2026-01-01')`, []any{ownContract, clerk.employee}},
		{`INSERT INTO employee_documents (id, tenant_id, company_id, employee_id, doc_type, status, verified_by_id, verified_at) VALUES ($1, $2, $3, $4, 'passport', 'verified', 'it-hr', now())`, []any{passport, clerk.employee}},
		{`INSERT INTO employee_documents (id, tenant_id, company_id, employee_id, doc_type, status, verified_by_id, verified_at) VALUES ($1, $2, $3, $4, 'passport', 'verified', 'it-hr', now())`, []any{theirs, colleague}},
	} {
		args := append([]any{stmt.args[0], f.tenantID, f.company}, stmt.args[1:]...)
		if _, err := pool.Exec(ctx, stmt.sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	admin := f.as("tenant_admin")
	scan := f.id(f.upload(admin, "EmploymentContract", contract, "contract.pdf", pdfBytes, ""))
	own := f.id(f.upload(admin, "EmploymentContract", ownContract, "contract.pdf", pdfBytes, ""))
	f.id(f.upload(admin, "EmployeeDocument", passport, "passport.pdf", pdfBytes, ""))
	if rec := f.do(clerk, http.MethodGet, "/attachments/"+scan+"/file", nil, ""); rec.Code != http.StatusNotFound {
		t.Errorf("a role that may not see pay downloads a colleague's contract: %d", rec.Code)
	}
	if rec := f.do(clerk, http.MethodGet, "/attachments/"+own+"/file", nil, ""); rec.Code != http.StatusOK {
		t.Errorf("their own contract: %d %s", rec.Code, rec.Body.String())
	}
	if rec := f.upload(clerk, "EmployeeDocument", passport, "other.pdf", pdfBytes, ""); rec.Code != http.StatusForbidden {
		t.Errorf("the owner of a checked passport changes its scan: %d", rec.Code)
	}
	if rec := f.upload(clerk, "EmployeeDocument", theirs, "back.pdf", pdfBytes, ""); rec.Code != http.StatusOK {
		t.Errorf("whoever checks papers adds to a colleague's: %d %s", rec.Code, rec.Body.String())
	}
}

// A field of the company's own that a role hides counts as hidden: what is
// made from the whole record stays closed to the role.
func TestAttachments_AHiddenCustomFieldHidesTheFiles(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	f := newAttachmentsFixture(t, ctx)
	pool := testutil.OpenIntegrationPool(t, ctx)
	customer := uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO customers (id, tenant_id, company_id, full_name, custom_fields) VALUES ($1, $2, $3, 'Amal', '{"risk":"late payer","area":"North"}')`,
		customer, f.tenantID, f.company); err != nil {
		t.Fatal(err)
	}
	f.id(f.upload(f.as("tenant_admin"), "Customer", customer, "credit-check.pdf", pdfBytes, ""))
	rep := f.customRole(ctx, "it-rep", `{"customer":{"custom_fields.risk":false}}`, "customer:view", "customer:edit")
	out, err := f.call(rep, "listAttachments", map[string]any{"entity_type": "Customer", "entity_id": customer})
	if items, _ := out["items"].([]any); err != nil || len(items) != 0 || out["refused"] == nil {
		t.Errorf("a role that hides a field lists the files: %v, %v", out, err)
	}
}
