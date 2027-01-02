//go:build integration

package identity

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestEmployeeAccountsPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, otherCompany := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "HR Tenant", "HR Shop")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, otherCompany, "HR Tenant", "Other Shop")
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `UPDATE workspace_members SET employee_id = NULL WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(bg, `DELETE FROM employees WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(bg, `DELETE FROM workspace_members WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(bg, `DELETE FROM tax_zones WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(bg, `DELETE FROM companies WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seed: %v\n%s", err, sql)
		}
	}
	cashier, leaver, owner := uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, u := range []string{cashier, leaver, owner} {
		exec(`INSERT INTO workspace_members (id, tenant_id, email, password_hash) VALUES ($1, $2, $3, 'x')`, u, tenantID, u+"@example.test")
	}
	cashierEmployee, leaverEmployee := uuid.NewString(), uuid.NewString()
	employee := `INSERT INTO employees (id, tenant_id, company_id, user_id, full_name, email, pos_role, pos_pin_hash, badge_id, employment_status, created_by_id)
		VALUES ($1, $2, $3, $4, $5, $6, 'cashier', 'pin-hash', $7, $8, 'creator')`
	exec(employee, cashierEmployee, tenantID, companyID, cashier, "Cara Cashier", "cara@example.test", "B-1", "active")
	exec(employee, leaverEmployee, tenantID, companyID, leaver, "Lee Leaver", "lee@example.test", "B-2", "terminated")

	p := New(pool)
	recorder := testutil.NewEventRecorder()
	registry, previous := crud.NewServiceRegistry(), crud.DefaultRegistry()
	registry.SetOutbox(testutil.BusOutbox{Bus: recorder.Bus})
	crud.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	// told is the one change of an employee that was announced since the last
	// call, in the employee's company and without what they sign in with.
	told := func(what, employeeID, change string) map[string]any {
		t.Helper()
		heard := recorder.Events()
		recorder.Reset()
		if len(heard) != 1 || heard[0].EntityID != employeeID || heard[0].TenantID != tenantID || heard[0].CompanyID == "" || heard[0].CompanyID != heard[0].Payload["company_id"] {
			t.Fatalf("%s: announced %+v", what, heard)
		}
		if got, _ := events.RecordChangeOf(heard[0]); got != change || heard[0].Payload["pos_pin_hash"] != nil || heard[0].Payload["pos_pin_fingerprint"] != nil {
			t.Fatalf("%s: announced %v", what, heard[0].Payload)
		}
		return heard[0].Payload
	}

	ids, err := p.EmployeeIdentities(ctx, plugincaps.EmployeeIdentityQuery{
		TenantID: tenantID, CompanyID: companyID, OwnerIDs: []string{cashier, leaverEmployee, "unknown"},
	})
	if err != nil || len(ids) != 2 {
		t.Fatalf("identities = %+v, %v; want the cashier (by account) and the leaver (by record)", ids, err)
	}
	scoped, err := p.EmployeeIdentities(ctx, plugincaps.EmployeeIdentityQuery{
		TenantID: tenantID, CompanyID: companyID, OwnerIDs: []string{cashier}, CreatedBy: "someone-else",
	})
	if err != nil || len(scoped) != 0 {
		t.Fatalf("data-scoped identities = %+v, %v; want none", scoped, err)
	}

	staff, err := p.TillStaff(ctx, plugincaps.TillStaffQuery{TenantID: tenantID, CompanyID: companyID})
	if err != nil || len(staff) != 1 || staff[0].UserID != cashier || staff[0].PINHash != "pin-hash" || staff[0].BadgeID != "B-1" {
		t.Fatalf("till staff = %+v, %v; want only the active cashier", staff, err)
	}
	if staff[0].LastPOSLoginAt != nil {
		t.Fatalf("last till sign-in = %v before any", staff[0].LastPOSLoginAt)
	}
	edited := func() (at time.Time) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT updated_at FROM employees WHERE id = $1`, cashierEmployee).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	before := edited()
	if err := p.RecordTillSignIn(ctx, tenantID, cashierEmployee); err != nil {
		t.Fatal(err)
	}
	// Signing in is no edit: somebody with the record open can still save it.
	if after := edited(); !after.Equal(before) {
		t.Fatalf("a till sign-in moved updated_at from %v to %v", before, after)
	}
	staff, err = p.TillStaff(ctx, plugincaps.TillStaffQuery{TenantID: tenantID, CompanyID: companyID, UserID: cashier})
	if err != nil || len(staff) != 1 || staff[0].LastPOSLoginAt == nil {
		t.Fatalf("after a till sign-in = %+v, %v", staff, err)
	}
	if other, err := p.TillStaff(ctx, plugincaps.TillStaffQuery{TenantID: tenantID, CompanyID: otherCompany}); err != nil || len(other) != 0 {
		t.Fatalf("another company's till staff = %+v, %v", other, err)
	}
	if userID, err := p.UserIDByBadge(ctx, tenantID, companyID, "B-1"); err != nil || userID != cashier {
		t.Fatalf("badge B-1 = %q, %v", userID, err)
	}
	if userID, err := p.UserIDByBadge(ctx, tenantID, otherCompany, "B-1"); err != nil || userID != "" {
		t.Fatalf("badge B-1 in another company = %q, %v", userID, err)
	}
	// The leaver's badge is still on their record but signs no one in.
	if userID, err := p.UserIDByBadge(ctx, tenantID, companyID, "B-2"); err != nil || userID != "" {
		t.Fatalf("a terminated employee's badge B-2 = %q, %v; want none", userID, err)
	}

	counts, err := p.ActiveEmployeeCounts(ctx)
	if err != nil || counts[tenantID] != 1 {
		t.Fatalf("active employees = %d, %v; want 1", counts[tenantID], err)
	}

	// A deleted account's PIN and badge go; the leaver's record keeps its own.
	if err := p.ClearAccountCredentials(ctx, tenantID, cashier, ""); err != nil {
		t.Fatal(err)
	}
	var pin, badge *string
	if err := pool.QueryRow(ctx, `SELECT pos_pin_hash, badge_id FROM employees WHERE id = $1`, cashierEmployee).Scan(&pin, &badge); err != nil || pin != nil || badge != nil {
		t.Fatalf("cleared credentials = %v, %v, %v", pin, badge, err)
	}
	if err := pool.QueryRow(ctx, `SELECT pos_pin_hash FROM employees WHERE id = $1`, leaverEmployee).Scan(&pin); err != nil || pin == nil {
		t.Fatalf("another account's PIN was cleared: %v", err)
	}
	if row := told("cleared credentials", cashierEmployee, events.RecordUpdated); row["full_name"] != "Cara Cashier" || row["badge_id"] != nil {
		t.Fatalf("the workflows read %v", row)
	}
	// There is nothing left to clear, and nothing to tell.
	if err := p.ClearAccountCredentials(ctx, tenantID, cashier, ""); err != nil || len(recorder.Events()) != 0 {
		t.Fatalf("cleared twice: %v, announced %+v", err, recorder.Events())
	}

	// The owner gets a record once; a second call sets the PIN only if unset.
	ownerEmployee, created, err := p.EnsureOwnerEmployee(ctx, plugincaps.OwnerEmployee{
		TenantID: tenantID, CompanyID: companyID, UserID: owner, Email: " Owner@Example.test ", FullName: "Olga Owner",
	})
	if err != nil || !created || ownerEmployee == "" {
		t.Fatalf("owner employee = %q, created %v, %v", ownerEmployee, created, err)
	}
	if row := told("the owner's record", ownerEmployee, events.RecordCreated); row["full_name"] != "Olga Owner" || row["employment_status"] != "active" {
		t.Fatalf("the workflows read %v", row)
	}
	again, created, err := p.EnsureOwnerEmployee(ctx, plugincaps.OwnerEmployee{
		TenantID: tenantID, CompanyID: companyID, UserID: owner, PINHash: "owner-pin",
	})
	if err != nil || created || again != ownerEmployee {
		t.Fatalf("second ensure = %q, created %v, %v; want the same record", again, created, err)
	}
	if heard := recorder.Events(); len(heard) != 0 {
		t.Fatalf("a till PIN was announced: %+v", heard)
	}
	var email, role, ownerPin string
	if err := pool.QueryRow(ctx, `SELECT email, pos_role, pos_pin_hash FROM employees WHERE id = $1`, ownerEmployee).Scan(&email, &role, &ownerPin); err != nil ||
		email != "owner@example.test" || role != "tenant_admin" || ownerPin != "owner-pin" {
		t.Fatalf("owner record = %q %q %q, %v", email, role, ownerPin, err)
	}
	// Linked to an employee in another company: a record of their own here,
	// since an employee belongs to one company.
	otherRecord, created, err := p.EnsureOwnerEmployee(ctx, plugincaps.OwnerEmployee{
		TenantID: tenantID, CompanyID: otherCompany, UserID: owner, Email: "owner@example.test", LinkedEmployeeID: ownerEmployee,
	})
	if err != nil || !created || otherRecord == "" || otherRecord == ownerEmployee {
		t.Fatalf("owner linked elsewhere = %q, created %v, %v; want a new record", otherRecord, created, err)
	}
	var otherCompanyOf, otherUser string
	if err := pool.QueryRow(ctx, `SELECT company_id, user_id FROM employees WHERE id = $1`, otherRecord).Scan(&otherCompanyOf, &otherUser); err != nil ||
		otherCompanyOf != otherCompany || otherUser != owner {
		t.Fatalf("second company record = %q %q, %v", otherCompanyOf, otherUser, err)
	}

	// An unlinked employee with the owner's email in the company is linked in
	// place rather than colliding with idx_employees_company_email_unique.
	unlinkedOwner := uuid.NewString()
	unlinkedEmpID := uuid.NewString()
	unlinkedEmail := "preexisting-owner@example.test"
	if _, err := pool.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, full_name, status) VALUES ($1, $2, $3, 'Pre Owner', 'active')`,
		unlinkedOwner, tenantID, unlinkedEmail); err != nil {
		t.Fatalf("seed unlinked owner account: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, email, full_name, employment_status) VALUES ($1, $2, $3, $4, 'Pre Owner', 'active')`,
		unlinkedEmpID, tenantID, companyID, unlinkedEmail); err != nil {
		t.Fatalf("seed unlinked employee: %v", err)
	}
	linkedID, created, err := p.EnsureOwnerEmployee(ctx, plugincaps.OwnerEmployee{
		TenantID: tenantID, CompanyID: companyID, UserID: unlinkedOwner, Email: "  PREEXISTING-OWNER@example.test ", FullName: "Pre Owner",
	})
	if err != nil || created || linkedID != unlinkedEmpID {
		t.Fatalf("link preexisting email employee = %q, created=%v, err=%v; want %q, false, nil", linkedID, created, err, unlinkedEmpID)
	}
	var linkedUserID string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(user_id::text, '') FROM employees WHERE id = $1`, unlinkedEmpID).Scan(&linkedUserID); err != nil || linkedUserID != unlinkedOwner {
		t.Fatalf("linked employee user_id = %q, err=%v; want %q", linkedUserID, err, unlinkedOwner)
	}
}
