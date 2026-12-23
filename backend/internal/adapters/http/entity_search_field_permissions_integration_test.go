//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	customersservice "github.com/LinearBits/linear-erp/internal/modules/customers/service"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// entityRolesIT is a fresh tenant and company served by the generic entity
// handler over the real authorization rules (authcore's row and field rules,
// the tenant's role rows read by the real RolePolicyLoader), the customers
// module's own service and the Postgres repository.
type entityRolesIT struct {
	db                  *pgxpool.Pool
	tenantID, companyID string
	entities            http.Handler
}

func newEntityRolesIT(ctx context.Context, t *testing.T) *entityRolesIT {
	t.Helper()
	db := testutil.OpenIntegrationPool(t, ctx)
	f := &entityRolesIT{db: db, tenantID: uuid.NewString(), companyID: uuid.NewString()}
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, f.tenantID, f.companyID, "Entity role rules", "Entity role rules")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"sales_orders", "invoices", "expenses", "customers", "roles", "tax_zones"} {
			_, _ = db.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, f.tenantID)
		}
		_, _ = db.Exec(bg, `DELETE FROM companies WHERE id = $1`, f.companyID)
		_, _ = db.Exec(bg, `DELETE FROM tenants WHERE id = $1`, f.tenantID)
	})
	previous := platformauth.GetRolePolicyLoaderForInvalidation()
	platformauth.SetRolePolicyLoader(platformauth.NewRolePolicyLoader(platformauth.NewPoolDBTX(db)))
	t.Cleanup(func() { platformauth.SetRolePolicyLoader(previous) })

	// The customers module's own service: its search fields are full_name,
	// email, phone and id.
	repo := repository.NewPostgresEntityRepository(db)
	repo.SetCreateAccess(platformauth.MayCreateWith) // as the server wires it
	crudPort := crud.NewCRUDPort(repo)
	txMgr := typedrepo.NewTxManager(db)
	registry := crud.NewServiceRegistry()
	registry.Register("Customer", customersservice.NewService(httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), TxMgr: txMgr, DB: db})))
	f.entities = adaptershttp.NewEntityHandler(crudPort, txMgr, nil, outbox.NewPostgresOutbox(db), authztest.RealAuthorizationPort()).WithRegistry(registry).Routes()
	return f
}

// exec runs a fixture statement.
func (f *entityRolesIT) exec(ctx context.Context, t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.db.Exec(ctx, sql, args...); err != nil {
		t.Fatal(err)
	}
}

// systemRole stores the tenant's row of a built-in role: the data scope and
// the field permissions of everyone who holds it.
func (f *entityRolesIT) systemRole(ctx context.Context, t *testing.T, roleType, dataScope, fieldPermissions string) {
	t.Helper()
	f.exec(ctx, t,
		`INSERT INTO roles (id, tenant_id, name, base_role_type, is_system_role, data_scope, field_permissions)
		 VALUES ($1, $2, $3, $3, true, $4, $5)`,
		uuid.NewString(), f.tenantID, roleType, dataScope, fieldPermissions)
}

// post sends body to an entity route as caller, a user of the company.
func (f *entityRolesIT) post(t *testing.T, caller tenant.Scope, path string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	caller.TenantID, caller.CompanyID = f.tenantID, f.companyID
	return doEntityPostIT(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := platformhttp.WithClaimsForTest(tenant.WithScope(r.Context(), caller),
			&platformauth.Claims{UserID: caller.UserID, TenantID: caller.TenantID, Role: caller.Role})
		f.entities.ServeHTTP(w, r.WithContext(c))
	}), path, body)
}

// page posts body to the search or the list endpoint and returns the rows and
// the total of the page it answers with.
func (f *entityRolesIT) page(t *testing.T, caller tenant.Scope, path string, body map[string]any) ([]map[string]any, int) {
	t.Helper()
	resp := f.post(t, caller, path, body)
	if resp.Code != http.StatusOK {
		t.Fatalf("%s as %s: %d %s", path, caller.Role, resp.Code, resp.Body.String())
	}
	var decoded struct {
		Data struct {
			Items []map[string]any `json:"items"`
			Total int              `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded.Data.Items, decoded.Data.Total
}

// A tenant denies its cashiers a customer's email and status: the rows a
// cashier reads come back without them. A search must not find a customer by
// them either, because a match says who holds the searched value. That held
// for the search fields a client names, and not for the ones a search falls
// back to when it names none (global search sends the text alone).
func TestEntitySearchSkipsFieldsTheRoleMayNotReadIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	f := newEntityRolesIT(ctx, t)
	customerID := uuid.NewString()
	f.systemRole(ctx, t, "cashier", `{"type":"company"}`, `{"customer":{"email":false,"status":false}}`)
	f.exec(ctx, t,
		`INSERT INTO customers (id, tenant_id, company_id, full_name, email, phone, status)
		 VALUES ($1, $2, $3, 'Noor Haddad', 'private.address@example.test', '+201000000001', 'inactive')`,
		customerID, f.tenantID, f.companyID)
	// found posts body to the search or the list endpoint and returns the rows.
	found := func(role, path string, body map[string]any) []map[string]any {
		t.Helper()
		rows, _ := f.page(t, tenant.Scope{UserID: "it-user", Role: role}, path, body)
		return rows
	}
	search := func(q string, fields ...string) map[string]any {
		body := map[string]any{"q": q}
		if len(fields) > 0 {
			body["search_fields"] = fields
		}
		return body
	}
	list := func(q string, fields ...string) map[string]any {
		body := search(q, fields...)
		body["filters"] = map[string]any{}
		body["response_mode"], body["count_mode"], body["page"], body["size"] = "paginated", "exact", 1, 10
		return body
	}

	// The cashier still finds the customer by what it may read, without the
	// two fields.
	rows := found("cashier", "/Customer/search", search("noor"))
	if len(rows) != 1 || rows[0]["id"] != customerID {
		t.Fatalf("a cashier searching the name found %d customer(s), want the one", len(rows))
	}
	for _, hidden := range []string{"email", "status"} {
		if _, leaked := rows[0][hidden]; leaked {
			t.Fatalf("the cashier's row carries %s", hidden)
		}
	}
	if rows := found("cashier", "/Customer/search", search("+2010000")); len(rows) != 1 {
		t.Fatalf("a cashier searching the phone found %d customer(s), want the one", len(rows))
	}

	for name, tc := range map[string]struct {
		path string
		body map[string]any
	}{
		"search, no field named":       {"/Customer/search", search("private.address@example.test")},
		"search, only the email named": {"/Customer/search", search("private.address@example.test", "email")},
		"search, email and name named": {"/Customer/search", search("private.address@example.test", "full_name", "email")},
		// A list that names no field searches the customer's own search
		// fields (name, email, phone, id), not the status.
		"list, no field named":            {"/Customer/filter", list("private.address@example.test")},
		"list, only the status named":     {"/Customer/filter", list("inactive", "status")},
		"list, only the email named":      {"/Customer/filter", list("private.address@example.test", "email")},
		"list, status and the name named": {"/Customer/filter", list("inactive", "full_name", "status")},
	} {
		t.Run(name, func(t *testing.T) {
			if rows := found("cashier", tc.path, tc.body); len(rows) != 0 {
				t.Fatalf("a cashier found %d customer(s) by a field its role may not read (%v)", len(rows), rows[0]["full_name"])
			}
			// A role the tenant denied nothing finds it as before.
			rows := found("manager", tc.path, tc.body)
			if len(rows) != 1 || rows[0]["id"] != customerID {
				t.Fatalf("a manager found %d customer(s), want the one", len(rows))
			}
		})
	}
}
