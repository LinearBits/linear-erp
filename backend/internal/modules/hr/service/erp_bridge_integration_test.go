//go:build integration

package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Somebody who closes their account leaves the staff records of every shop
// they worked in, and the workflows of each shop hear of its own record.
func TestReleaseClosedEmployeesTellsEachShop(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	accounts, shops := []string{uuid.NewString(), uuid.NewString()}, map[string]string{}
	for _, userID := range accounts {
		tenantID, companyID, employeeID := uuid.NewString(), uuid.NewString(), uuid.NewString()
		testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "HR Tenant", "HR Shop")
		t.Cleanup(func() {
			for _, sql := range []string{
				`DELETE FROM employees WHERE tenant_id = $1`, `DELETE FROM workspace_members WHERE tenant_id = $1`, `DELETE FROM tax_zones WHERE tenant_id = $1`,
				`DELETE FROM companies WHERE tenant_id = $1`, `DELETE FROM tenants WHERE id = $1`,
			} {
				_, _ = pool.Exec(context.Background(), sql, tenantID)
			}
		})
		exec(`INSERT INTO workspace_members (id, tenant_id, email, password_hash) VALUES ($1, $2, $3, 'x')`, userID, tenantID, userID+"@example.test")
		exec(`INSERT INTO employees (id, tenant_id, company_id, user_id, full_name, pos_pin_hash, badge_id, employment_status)
			VALUES ($1, $2, $3, $4, 'Gail Gone', 'pin-hash', $1, 'active')`, employeeID, tenantID, companyID, userID)
		shops[employeeID] = companyID
	}

	told := recordAnnouncements(t)
	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return ReleaseClosedEmployees(ctx, tx, accounts, time.Now())
	}); err != nil {
		t.Fatal(err)
	}
	told.want(t, "Employee", "updated", "updated")
	for _, event := range told.Events() {
		if event.CompanyID == "" || event.CompanyID != shops[event.EntityID] || event.Payload["user_id"] != nil || event.Payload["full_name"] != "Gail Gone" || event.Payload["pos_pin_hash"] != nil {
			t.Fatalf("announced %+v", event)
		}
	}
}

// What somebody earns in Linear Learn is told to the workflows of their shop
// when it is new and when it changes. A sync that finds it as it was tells
// nothing.
func TestUpsertEmployeeCertificationTellsWhatIsNew(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, employeeID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "HR Tenant", "HR Shop")
	t.Cleanup(func() {
		for _, sql := range []string{
			`DELETE FROM employees WHERE tenant_id = $1`, `DELETE FROM tax_zones WHERE tenant_id = $1`,
			`DELETE FROM companies WHERE tenant_id = $1`, `DELETE FROM tenants WHERE id = $1`,
		} {
			_, _ = pool.Exec(context.Background(), sql, tenantID)
		}
	})
	if _, err := pool.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Lea Learner')`, employeeID, tenantID, companyID); err != nil {
		t.Fatal(err)
	}

	told := recordAnnouncements(t)
	earned := EmployeeCertificationUpsertParams{
		TenantID: tenantID, CompanyID: companyID, EmployeeID: employeeID, ProfileID: uuid.NewString(),
		Slug: "food-safety", Title: "Food safety", Issuer: "LinearBits Learn", VerificationCode: "FS-1", Status: "active",
		IssuedAt: time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC), Metadata: []byte(`{"score": 92}`),
	}
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	sync := func(status string) {
		t.Helper()
		earned.Status = status
		if err := UpsertEmployeeCertification(scoped, pool, earned); err != nil {
			t.Fatal(err)
		}
	}
	sync("active")
	if row := told.want(t, entityEmployeeCertification, "created active"); row["employee_id"] != employeeID || row["title"] != "Food safety" || row["company_id"] != companyID {
		t.Fatalf("announced %v", row)
	}
	sync("active")
	told.want(t, entityEmployeeCertification, "created active")
	sync("revoked")
	told.want(t, entityEmployeeCertification, "created active", "updated revoked")
}
