package credentials

import (
	"context"
	"net/http"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// An account switched off through is_active (a generic User save can do it)
// is refused at password sign-in; its employee's PIN must not outlive it.
func TestVerifyEmployeeAccess_RefusesADeactivatedLinkedAccount(t *testing.T) {
	off := false
	users := &fakeUsers{
		usersByID: map[string]*types.User{
			"u-off": {ID: "u-off", Status: "active", IsActive: &off},
			"u-on":  {ID: "u-on", Status: "active"},
		},
		rolesByUserID: map[string]string{
			"u-on": "cashier",
		},
	}
	svc := newTestService(t, Deps{Users: users})
	employee := func(userID string) map[string]any {
		return map[string]any{
			"id": "e1", "company_id": "c1", "employment_status": "active", "pos_role": "cashier", "user_id": userID,
		}
	}

	if _, err := svc.verifyEmployeeAccess(context.Background(), employee("u-off"), "c1", ""); err == nil {
		t.Fatal("the PIN of an employee whose account is deactivated was accepted")
	}
	if _, err := svc.verifyEmployeeAccess(context.Background(), employee("u-on"), "c1", ""); err != nil {
		t.Fatalf("an active linked account was refused: %v", err)
	}
}

func TestCredentialFailureLimitsCountOnlyFailures(t *testing.T) {
	rl := resilience.NewInMemoryRateLimiter()
	defer rl.Stop()
	svc := newTestService(t, Deps{RateLimiter: rl})
	ctx := context.Background()
	limit := posTargetLimit("pos-pin:employee:e1")

	// Successful checks never record anything, however many there are.
	for i := 0; i < 3*posCredAttemptLimit; i++ {
		if err := svc.checkCredentialFailureLimits(ctx, posCredAttemptWindow, limit); err != nil {
			t.Fatalf("check %d after successes: %v", i, err)
		}
	}
	for i := 0; i < posCredAttemptLimit; i++ {
		svc.recordCredentialFailure(ctx, posCredAttemptWindow, limit)
	}
	if err := svc.checkCredentialFailureLimits(ctx, posCredAttemptWindow, limit); err == nil {
		t.Fatal("expected throttling after the failure limit")
	}
}

func TestEmployeePINMatches_OnlyPOSPinHash(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("4242"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if !employeePINMatches(map[string]any{"pos_pin_hash": string(hash)}, "4242") {
		t.Fatal("pos_pin_hash must verify")
	}
	if employeePINMatches(map[string]any{"pin_hash": string(hash)}, "4242") {
		t.Fatal("employees.pin_hash is not a POS credential")
	}
}

// secretlessHR lists employees the way the HR module does: without the
// stored secrets.
type secretlessHR struct{ plugincaps.HRLookupPort }

func (h secretlessHR) ListEmployees(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	rows, total, err := h.HRLookupPort.ListEmployees(ctx, filters, limit, offset)
	return entitypolicy.StripSecretFieldsList(rows), total, err
}

func TestVerifyEmployeePIN_ChecksTheStoredHashTheLookupDoesNotCarry(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("4242"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{
		"id": "e1", "tenant_id": "t1", "company_id": "c1", "employment_status": "active",
		"pos_role": "cashier", "pos_pin_hash": string(hash),
	})
	port := crud.NewCRUDPort(repo)
	svc := newTestService(t, Deps{CRUD: port, HR: secretlessHR{plugincaps.NewCRUDHRLookup(port)}})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "till"})

	res, err := svc.VerifyEmployeePIN(ctx, types.VerifyEmployeePINRequest{EmployeeID: "e1", PIN: "4242"})
	if err != nil || !res.Success {
		t.Fatalf("the employee's own PIN was refused: %+v, %v", res, err)
	}
	if _, err := svc.VerifyEmployeePIN(ctx, types.VerifyEmployeePINRequest{EmployeeID: "e1", PIN: "0000"}); !apperr.IsForbidden(err) {
		t.Fatalf("a wrong PIN: err = %v, want forbidden", err)
	}
}

// A PIN change that carries the current PIN (the till's own dialog) is refused
// unless it is the stored one, and wrong ones are limited like a PIN sign-in.
// Without one it is a reset by someone allowed to set this employee's PIN.
func TestChangeEmployeePIN_ChecksTheCurrentPINWhenOneIsSent(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("1111"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{
		"id": "e1", "tenant_id": "t1", "company_id": "c1", "user_id": "u1", "employment_status": "active",
		"pos_role": "cashier", "pos_pin_hash": string(hash),
	})
	port := crud.NewCRUDPort(repo)
	svc := newTestService(t, Deps{CRUD: port, HR: secretlessHR{plugincaps.NewCRUDHRLookup(port)}})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "manager"})
	storedPIN := func(pin string) bool {
		row, getErr := port.Get(ctx, "Employee", "e1")
		if getErr != nil {
			t.Fatal(getErr)
		}
		return employeePINMatches(row, pin)
	}

	if err := svc.ChangeEmployeePIN(ctx, "e1", "0000", "2222"); !apperr.IsForbidden(err) {
		t.Fatalf("a wrong current PIN: err = %v, want forbidden", err)
	}
	if !storedPIN("1111") {
		t.Fatal("the PIN changed although the current PIN was wrong")
	}
	if err := svc.ChangeEmployeePIN(ctx, "e1", "1111", "2222"); err != nil || !storedPIN("2222") {
		t.Fatalf("the right current PIN: err = %v, new PIN stored = %v", err, storedPIN("2222"))
	}
	if err := svc.ChangeEmployeePINDirect(ctx, "e1", "", "3333"); err != nil || !storedPIN("3333") {
		t.Fatalf("a reset without the current PIN: err = %v, new PIN stored = %v", err, storedPIN("3333"))
	}

	// The mistake made with the PIN before the reset no longer counts.
	for i := 0; i < posCredAttemptLimit; i++ {
		if err := svc.ChangeEmployeePIN(ctx, "e1", "0000", "4444"); !apperr.IsForbidden(err) {
			t.Fatalf("wrong current PIN %d: err = %v, want forbidden", i+1, err)
		}
	}
	if err := svc.ChangeEmployeePIN(ctx, "e1", "3333", "4444"); apperr.HTTPStatus(err) != http.StatusTooManyRequests {
		t.Fatalf("after %d wrong current PINs: err = %v, want rate limited", posCredAttemptLimit, err)
	}
	if !storedPIN("3333") {
		t.Fatal("the PIN changed while guesses were limited")
	}
}

func TestValidateApproverAuthority(t *testing.T) {
	svc := newTestService(t, Deps{Users: &fakeUsers{rolesByUserID: map[string]string{"mgr": "manager", "cash": "cashier"}}})
	ctx := context.Background()

	if err := svc.validateApproverAuthority(ctx, "mgr", "", "approver"); err != nil {
		t.Fatalf("manager should satisfy approver filter: %v", err)
	}
	if err := svc.validateApproverAuthority(ctx, "cash", "", "approver"); err == nil {
		t.Fatal("cashier should not satisfy approver filter")
	}
	// Somebody with several jobs approves when one of them may, and only then.
	svc.userRepo = &fakeUsers{rolesByUserID: map[string]string{
		"books-and-floor": "accountant,supervisor", "books-and-till": "accountant,cashier",
	}}
	if err := svc.validateApproverAuthority(ctx, "books-and-floor", "", "approver"); err != nil {
		t.Fatalf("a supervisor who also keeps the books should approve: %v", err)
	}
	if err := svc.validateApproverAuthority(ctx, "books-and-floor", "", "manager_only"); err == nil {
		t.Fatal("a supervisor should not approve what only a manager may")
	}
	if err := svc.validateApproverAuthority(ctx, "books-and-till", "", "approver"); err == nil {
		t.Fatal("neither an accountant nor a cashier approves, so holding both should not")
	}
}

type registers map[string]string

func (r registers) RegisterWarehouse(_ context.Context, _, _, registerID string) (string, bool, error) {
	warehouseID, ok := r[registerID]
	return warehouseID, ok, nil
}

func (r registers) RegistersIn(context.Context, string, string, []string) ([]string, error) {
	return nil, nil
}

// A manager of one branch does not approve at another's till, nor where the
// till is not known, and does not sign in there either.
func TestABranchManagerApprovesInTheirBranchOnly(t *testing.T) {
	platformauth.SetBranchRegisters(func(context.Context) (plugincaps.POSRegistersPort, error) {
		return registers{"till-a": "branch-a", "till-b": "branch-b"}, nil
	})
	t.Cleanup(func() { platformauth.SetBranchRegisters(nil) })
	svc := newTestService(t, Deps{Users: &fakeUsers{
		rolesByUserID:    map[string]string{"mgr-a": "manager", "mgr": "manager"},
		branchesByUserID: map[string][]string{"mgr-a": {"branch-a"}},
		usersByID:        map[string]*types.User{"mgr-a": {ID: "mgr-a", Status: "active"}},
	}})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "cashier"})
	for _, tc := range []struct {
		user, register string
		want           bool
	}{
		{"mgr-a", "till-a", true},
		{"mgr-a", "till-b", false},
		{"mgr-a", "till-unknown", false},
		{"mgr-a", "", false},
		{"mgr", "till-b", true},
		{"mgr", "", true},
	} {
		if err := svc.validateApproverAuthority(ctx, tc.user, tc.register, "approver"); (err == nil) != tc.want {
			t.Errorf("%s at %q: err = %v, want allowed %v", tc.user, tc.register, err, tc.want)
		}
	}
	atTillB := tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "cashier", TillRegisterID: "till-b"})
	if err := svc.validateApproverAuthority(atTillB, "mgr-a", "till-a", "approver"); err == nil {
		t.Error("naming another till's register in the request let a manager approve at this one")
	}
	if err := svc.checkPOSRoleAccess(ctx, "mgr-a", "till-b"); err == nil {
		t.Error("a role limited to another branch opened this till")
	}
	employee := map[string]any{"employment_status": "active", "company_id": "c1", "user_id": "mgr-a", "pos_role": "cashier"}
	if _, err := svc.verifyEmployeeAccess(ctx, employee, "c1", "till-b"); err == nil {
		t.Error("the staff record's till role let in somebody whose account role covers another branch")
	}
	if _, err := svc.verifyEmployeeAccess(ctx, employee, "c1", "till-a"); err != nil {
		t.Errorf("their own branch's till refused them: %v", err)
	}
}

func TestEmployeeAllowedHelpers(t *testing.T) {
	t.Parallel()
	if !employeeMatchesRequestCompany(map[string]any{"company_id": "c1"}, "c1") {
		t.Fatal("expected company match")
	}
	if employeeMatchesRequestCompany(map[string]any{"company_id": "c1"}, "c2") {
		t.Fatal("expected company mismatch")
	}
	if !employeeStandalonePOSEligible(map[string]any{"pos_role": "cashier"}) {
		t.Fatal("cashier pos_role should be eligible")
	}
}

func TestLinkedEmployee_FailsClosedOnRevokedRoleAndEmptyPermissions(t *testing.T) {
	users := &fakeUsers{
		usersByID:     map[string]*types.User{"u-revoked": {ID: "u-revoked", Status: "active"}},
		rolesByUserID: map[string]string{"u-revoked": "viewer"},
	}
	svc := newTestService(t, Deps{Users: users})
	emp := map[string]any{
		"id": "e-revoked", "company_id": "c1", "employment_status": "active",
		"pos_role": "cashier", "user_id": "u-revoked",
	}
	if _, err := svc.verifyEmployeeAccess(context.Background(), emp, "c1", ""); err == nil {
		t.Fatal("linked employee with revoked POS role must not fall back to pos_role")
	}
	perms := svc.resolveEmployeeEffectivePermissions(context.Background(), emp, "t1", "c1")
	if len(perms) != 0 {
		t.Fatalf("expected fail-closed empty permissions for linked employee, got %+v", perms)
	}
}

func TestAssertCanSetEmployeePIN_GuardsInventoryManager(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{
		"id": "e-inv", "tenant_id": "t1", "company_id": "c1", "user_id": "u-inv", "employment_status": "active",
	})
	port := crud.NewCRUDPort(repo)
	svc := newTestService(t, Deps{
		CRUD:  port,
		HR:    plugincaps.NewCRUDHRLookup(port),
		Users: &fakeUsers{rolesByUserID: map[string]string{"u-inv": "inventory_manager"}},
	})
	// Caller is inventory_manager (same rank as target) — must be refused.
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u-editor", Role: "inventory_manager",
	})
	if err := svc.assertCanSetEmployeePIN(ctx, "e-inv"); !apperr.IsForbidden(err) {
		t.Fatalf("expected forbidden when setting inventory_manager PIN, got %v", err)
	}
}
