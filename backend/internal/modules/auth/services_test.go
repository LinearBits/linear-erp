package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/store"

	"strings"
	"sync"
	"testing"
	"time"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/auth/credentials"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestServices_MFAConfirmationRequiresSetup(t *testing.T) {
	user := &types.User{ID: "user-1", TenantID: "tenant-1"}
	repo := &stubUserRepo{usersByID: map[string]*types.User{user.ID: user}}
	svc := NewServices(testDeps(newStubEntityRepo(), repo, nil), repo)

	_, err := svc.MFA.Confirm(context.Background(), user.ID, "123456")
	if apperr.HTTPStatus(err) != http.StatusUnprocessableEntity {
		t.Fatalf("confirm without setup should return a validation error, got %v", err)
	}
}

func TestServices_Login(t *testing.T) {
	ctx := context.Background()
	hash, _ := bcrypt.GenerateFromPassword([]byte("pass123"), bcrypt.DefaultCost)
	user := &types.User{
		ID:           "user-1",
		TenantID:     "tenant-1",
		Email:        "u@example.com",
		PasswordHash: string(hash),
		Status:       "active",
	}
	userRepo := &stubUserRepo{
		usersByID:     map[string]*types.User{"user-1": user},
		usersByEmail:  map[string]*types.User{"u@example.com": user},
		rolesByUserID: map[string]string{"user-1": "manager"},
	}
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(newStubEntityRepo(), userRepo, jwtMgr), userRepo)

	// success when host already scoped the tenant
	result, err := svc.Session.Login(ctx, "u@example.com", "pass123", "", "tenant-1")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if result.AccessToken == "" || result.User == nil || result.User.ID != "user-1" {
		t.Errorf("expected token and user; got %+v", result)
	}

	// invalid password
	_, err = svc.Session.Login(ctx, "u@example.com", "wrong", "", "")
	if !errors.Is(err, types.ErrInvalidCredentials) {
		t.Errorf("expected types.ErrInvalidCredentials; got %v", err)
	}

	// user not found
	_, err = svc.Session.Login(ctx, "nobody@example.com", "any", "", "")
	if !errors.Is(err, types.ErrInvalidCredentials) {
		t.Errorf("expected types.ErrInvalidCredentials; got %v", err)
	}

	// suspended
	user.Status = "suspended"
	_, err = svc.Session.Login(ctx, "u@example.com", "pass123", "", "tenant-1")
	if !errors.Is(err, types.ErrUserSuspended) {
		t.Errorf("expected types.ErrUserSuspended; got %v", err)
	}
	user.Status = "active"
}

func TestServices_LoginAutoResolvesTenantWhenWorkspaceOmitted(t *testing.T) {
	ctx := context.Background()
	hash, _ := bcrypt.GenerateFromPassword([]byte("pass123"), bcrypt.DefaultCost)
	user := &types.User{
		ID:           "user-1",
		TenantID:     "tenant-1",
		Email:        "u@example.com",
		PasswordHash: string(hash),
		Status:       "active",
	}
	userRepo := &stubUserRepo{
		usersByID:     map[string]*types.User{"user-1": user},
		usersByEmail:  map[string]*types.User{"u@example.com": user},
		rolesByUserID: map[string]string{"user-1": "tenant_admin"},
	}
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(newStubEntityRepo(), userRepo, jwtMgr), userRepo)

	result, err := svc.Session.Login(ctx, "u@example.com", "pass123", "", "")
	if err != nil {
		t.Fatalf("expected login to succeed and auto-resolve tenant; got %v", err)
	}
	if result.User.TenantID != "tenant-1" {
		t.Errorf("expected resolved tenant-1; got %q", result.User.TenantID)
	}
}

func TestServices_LoginFailsWhenNoTenantAssigned(t *testing.T) {
	ctx := context.Background()
	hash, _ := bcrypt.GenerateFromPassword([]byte("pass123"), bcrypt.DefaultCost)
	user := &types.User{
		ID:           "user-no-tenant",
		TenantID:     "",
		Email:        "notenant@example.com",
		PasswordHash: string(hash),
		Status:       "active",
	}
	userRepo := &stubUserRepo{
		usersByID:     map[string]*types.User{"user-no-tenant": user},
		usersByEmail:  map[string]*types.User{"notenant@example.com": user},
		rolesByUserID: map[string]string{"user-no-tenant": "cashier"}, // role without tenant
	}
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(newStubEntityRepo(), userRepo, jwtMgr), userRepo)

	_, err := svc.Session.Login(ctx, "notenant@example.com", "pass123", "", "")
	if err == nil {
		t.Fatal("expected login to fail when no tenant can be resolved")
	}
	if !strings.Contains(err.Error(), "no tenant assignment") {
		t.Errorf("expected tenant resolution error; got %v", err)
	}
}

func TestServices_LoginAllowsBootstrapSetupAdminWithoutTenant(t *testing.T) {
	ctx := context.Background()
	hash, _ := bcrypt.GenerateFromPassword([]byte("pass123"), bcrypt.DefaultCost)
	user := &types.User{
		ID:           "user-setup",
		TenantID:     "",
		Email:        "new-admin@example.com",
		PasswordHash: string(hash),
		Status:       "active",
		RoleType:     "setup_admin",
	}
	userRepo := &stubUserRepo{
		usersByID:    map[string]*types.User{"user-setup": user},
		usersByEmail: map[string]*types.User{"new-admin@example.com": user},
		rolesByUserID: map[string]string{
			"user-setup": "setup_admin",
		},
	}
	repo := newStubEntityRepo()
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(repo, userRepo, jwtMgr), userRepo)

	result, err := svc.Session.Login(ctx, "new-admin@example.com", "pass123", "", "")
	if err != nil {
		t.Fatalf("expected setup_admin login without workspace when untenanted; got %v", err)
	}
	if result == nil || result.AccessToken == "" {
		t.Fatal("expected access token")
	}

	// A shop owner before onboarding is not a platform operator: the admin
	// host issues it no session.
	result, err = svc.Session.Login(ctx, "new-admin@example.com", "pass123", "", "", types.LoginOptions{IsAdminSurface: true})
	if apperr.HTTPStatus(err) != http.StatusForbidden || result != nil {
		t.Fatalf("expected a 403 and no session for setup_admin on the admin host; got %v", err)
	}
}

func TestServices_LoginAllowsPlatformAdminWithoutWorkspace(t *testing.T) {
	ctx := context.Background()
	hash, _ := bcrypt.GenerateFromPassword([]byte("pass123"), bcrypt.DefaultCost)
	user := &types.User{
		ID:           "user-1",
		Email:        "platform-admin@example.com",
		PasswordHash: string(hash),
		Status:       "active",
	}
	userRepo := &stubUserRepo{
		usersByID:     map[string]*types.User{"user-1": user},
		usersByEmail:  map[string]*types.User{"platform-admin@example.com": user},
		rolesByUserID: map[string]string{"user-1": "platform_admin"},
	}
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(newStubEntityRepo(), userRepo, jwtMgr), userRepo)

	result, err := svc.Session.Login(ctx, "platform-admin@example.com", "pass123", "", "", types.LoginOptions{
		Channel:        "web",
		IsAdminSurface: true,
	})
	if err != nil {
		t.Fatalf("expected platform admin login without MFA when policy disables it; got %v", err)
	}
	if result == nil || result.AccessToken == "" {
		t.Fatal("expected access token")
	}
}

func TestServices_LoginWithTenantWorkspace(t *testing.T) {
	ctx := context.Background()
	hash, _ := bcrypt.GenerateFromPassword([]byte("pass123"), bcrypt.DefaultCost)
	user := &types.User{
		ID:           "user-1",
		TenantID:     "tenant-1",
		Email:        "u@example.com",
		PasswordHash: string(hash),
		Status:       "active",
	}
	userRepo := &stubUserRepo{
		usersByID:     map[string]*types.User{"user-1": user},
		usersByEmail:  map[string]*types.User{"u@example.com": user},
		rolesByUserID: map[string]string{"user-1": "manager"},
	}
	repo := newStubEntityRepo()
	repo.sys = &workspaceStubSystemRepo{byHost: map[string]*types.Tenant{
		"acme": {BaseModel: store.BaseModel{ID: "tenant-1"}, Host: "acme"},
	}}
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(repo, userRepo, jwtMgr), userRepo)

	result, err := svc.Session.Login(ctx, "u@example.com", "pass123", "acme", "")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if result.AccessToken == "" {
		t.Fatal("expected access token")
	}

	_, err = svc.Session.Login(ctx, "u@example.com", "pass123", "unknown-shop", "")
	if !errors.Is(err, types.ErrWorkspaceNotFound) {
		t.Fatalf("expected types.ErrWorkspaceNotFound for unknown workspace; got %v", err)
	}

	_, err = svc.Session.Login(ctx, "u@example.com", "pass123", "app-dev", "")
	if !errors.Is(err, types.ErrWorkspaceNotFound) {
		t.Fatalf("expected types.ErrWorkspaceNotFound for reserved workspace; got %v", err)
	}
}

func TestServices_LoginRefusesWorkspaceUserOnAdminSurface(t *testing.T) {
	ctx := context.Background()
	hash, _ := bcrypt.GenerateFromPassword([]byte("pass123"), bcrypt.DefaultCost)
	user := &types.User{
		ID:           "user-1",
		TenantID:     "tenant-1",
		Email:        "u@example.com",
		PasswordHash: string(hash),
		Status:       "active",
	}
	userRepo := &stubUserRepo{
		usersByID:     map[string]*types.User{"user-1": user},
		usersByEmail:  map[string]*types.User{"u@example.com": user},
		rolesByUserID: map[string]string{"user-1": "manager"},
	}
	repo := newStubEntityRepo()
	repo.sys = &workspaceStubSystemRepo{byHost: map[string]*types.Tenant{
		"acme": {BaseModel: store.BaseModel{ID: "tenant-1"}, Host: "acme"},
	}}
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(repo, userRepo, jwtMgr), userRepo)

	result, err := svc.Session.Login(ctx, "u@example.com", "pass123", "acme", "", types.LoginOptions{IsAdminSurface: true})
	if apperr.HTTPStatus(err) != http.StatusForbidden || result != nil {
		t.Fatalf("expected a 403 and no session for a workspace user on the admin host; got %v", err)
	}
}

func TestServices_LoginWithExpectedTenant(t *testing.T) {
	ctx := context.Background()
	hash, _ := bcrypt.GenerateFromPassword([]byte("pass123"), bcrypt.DefaultCost)
	user := &types.User{
		ID:           "user-1",
		TenantID:     "tenant-1",
		Email:        "u@example.com",
		PasswordHash: string(hash),
		Status:       "active",
	}
	userRepo := &stubUserRepo{
		usersByID:     map[string]*types.User{"user-1": user},
		usersByEmail:  map[string]*types.User{"u@example.com": user},
		rolesByUserID: map[string]string{"user-1": "manager"},
	}
	repo := newStubEntityRepo()
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(repo, userRepo, jwtMgr), userRepo)

	// Correct tenant succeeds
	_, err := svc.Session.Login(ctx, "u@example.com", "pass123", "", "tenant-1")
	if err != nil {
		t.Fatalf("expected login to succeed on correct tenant; got %v", err)
	}

	// Wrong tenant fails
	_, err = svc.Session.Login(ctx, "u@example.com", "pass123", "", "tenant-2")
	if err == nil {
		t.Fatal("expected error for wrong tenant")
	}

	// Platform admin account must use dedicated platform admin host (not tenant host),
	// even when platform role comes from effective role resolution.
	userRepo.rolesByUserID["user-1"] = "platform_admin"
	_, err = svc.Session.Login(ctx, "u@example.com", "pass123", "", "tenant-2")
	if err == nil {
		t.Fatal("expected platform admin login on tenant host to be rejected")
	}
}

func TestServices_GetCurrentUser(t *testing.T) {
	ctx := context.Background()
	user := &types.User{ID: "u1", TenantID: "t1", Email: "a@b.com"}
	userRepo := &stubUserRepo{
		usersByID:     map[string]*types.User{"u1": user},
		rolesByUserID: map[string]string{"u1": "viewer"},
	}
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(newStubEntityRepo(), userRepo, jwtMgr), userRepo)

	got, err := svc.Users.GetCurrentUser(ctx, "u1")
	if err != nil {
		t.Fatalf("GetCurrentUser: %v", err)
	}
	if got.ID != "u1" || got.Email != "a@b.com" {
		t.Errorf("got %+v", got)
	}

	_, err = svc.Users.GetCurrentUser(ctx, "nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent user")
	}
}

func TestServices_CreateUser(t *testing.T) {
	ctx := context.Background()
	userRepo := &stubUserRepo{
		usersByID:    make(map[string]*types.User),
		usersByEmail: make(map[string]*types.User),
	}
	jwtMgr := platformauth.NewJWTManager("test-secret", 0)
	svc := NewServices(testDeps(newStubEntityRepo(), userRepo, jwtMgr), userRepo)

	// success
	u, err := svc.Users.CreateUser(ctx, types.CreateUserInput{Email: "new@example.com", Password: "Pass1word!2026"})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if u.Email != "new@example.com" || u.PasswordHash == "" {
		t.Errorf("got %+v", u)
	}

	// email taken
	_, err = svc.Users.CreateUser(ctx, types.CreateUserInput{Email: "new@example.com", Password: "Other1pass!26"})
	if !errors.Is(err, types.ErrEmailTaken) {
		t.Errorf("expected types.ErrEmailTaken; got %v", err)
	}

	// validation: empty email
	_, err = svc.Users.CreateUser(ctx, types.CreateUserInput{Email: "", Password: "Pass1word!2026"})
	if err == nil {
		t.Error("expected validation error for empty email")
	}

	// validation: weak password
	_, err = svc.Users.CreateUser(ctx, types.CreateUserInput{Email: "x@y.com", Password: "short"})
	if err == nil {
		t.Error("expected validation error for short password")
	}
}

func TestServices_VerifyEmployeePIN_ReturnsSuccessAndVerified(t *testing.T) {
	ctx := context.Background()
	pinHash, err := bcrypt.GenerateFromPassword([]byte("1234"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash pin: %v", err)
	}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"u1": {ID: "u1", Status: "active"},
		},
		rolesByUserID: map[string]string{"u1": "cashier"},
	}
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"e1": {
			"id":           "e1",
			"user_id":      "u1",
			"tenant_id":    "tenant-1",
			"pos_role":     "cashier",
			"pos_pin_hash": string(pinHash),
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	result, err := svc.Credentials.VerifyEmployeePIN(ctx, types.VerifyEmployeePINRequest{
		PIN:    "1234",
		UserID: "u1",
	})
	if err != nil {
		t.Fatalf("VerifyEmployeePIN: %v", err)
	}
	if result.Data["verified"] != true {
		t.Fatalf("expected verified=true; got %v", result.Data["verified"])
	}
	if result.Success != true {
		t.Fatalf("expected success=true; got %v", result.Success)
	}
}

func TestServices_VerifyEmployeePIN_EmployeePOSPinHash(t *testing.T) {
	ctx := context.Background()
	pinHash, err := bcrypt.GenerateFromPassword([]byte("4242"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash pin: %v", err)
	}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"u-pin": {ID: "u-pin", Status: "active"},
		},
		rolesByUserID: map[string]string{"u-pin": "cashier"},
	}
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"e-pin": {
			"id": "e-pin", "user_id": "u-pin", "tenant_id": "tenant-1",
			"pos_role":     "cashier",
			"pos_pin_hash": string(pinHash),
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	result, err := svc.Credentials.VerifyEmployeePIN(ctx, types.VerifyEmployeePINRequest{
		PIN:    "4242",
		UserID: "u-pin",
	})
	if err != nil {
		t.Fatalf("VerifyEmployeePIN pos_pin_hash: %v", err)
	}
	if result.Data["verified"] != true {
		t.Fatalf("expected verified=true; got %v", result.Data["verified"])
	}
}

func TestServices_VerifyEmployeePIN_InvalidPinReturnsSuccessFalse(t *testing.T) {
	ctx := context.Background()
	pinHash, err := bcrypt.GenerateFromPassword([]byte("1234"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash pin: %v", err)
	}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"u1": {ID: "u1", Status: "active"},
		},
	}
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"e1": {
			"id":           "e1",
			"user_id":      "u1",
			"tenant_id":    "tenant-1",
			"pos_role":     "cashier",
			"pos_pin_hash": string(pinHash),
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	_, err = svc.Credentials.VerifyEmployeePIN(ctx, types.VerifyEmployeePINRequest{
		PIN:    "0000",
		UserID: "u1",
	})
	if err == nil {
		t.Fatal("expected error for invalid pin")
	}
	if !apperr.IsForbidden(err) {
		t.Fatalf("expected Forbidden error; got %v", err)
	}
}

func TestServices_VerifyEmployeePIN_EmployeeIDAsUserID(t *testing.T) {
	pinHash, _ := bcrypt.GenerateFromPassword([]byte("5555"), bcrypt.DefaultCost)
	userRepo := &stubUserRepo{
		usersByID:     map[string]*types.User{"real-user-1": {ID: "real-user-1", Status: "active"}},
		rolesByUserID: map[string]string{"real-user-1": "cashier"},
	}
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"emp-1": {
			"id":           "emp-1",
			"user_id":      "real-user-1",
			"tenant_id":    "t1",
			"company_id":   "c1",
			"pos_role":     "cashier",
			"pos_pin_hash": string(pinHash),
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	result, err := svc.Credentials.VerifyEmployeePIN(ctx, types.VerifyEmployeePINRequest{
		PIN:    "5555",
		UserID: "emp-1", // Frontend sends employee ID in the user_id field
	})
	if err != nil {
		t.Fatalf("VerifyEmployeePIN with employee_id as user_id: %v", err)
	}
	if result.Data["verified"] != true {
		t.Fatalf("expected verified=true; got %v", result.Data["verified"])
	}
	if result.Data["employee"] == nil {
		t.Fatal("expected employee in result")
	}
}

func TestServices_VerifyEmployeePIN_ExplicitEmployeeID(t *testing.T) {
	pinHash, _ := bcrypt.GenerateFromPassword([]byte("7777"), bcrypt.DefaultCost)
	userRepo := &stubUserRepo{
		usersByID:     map[string]*types.User{"user-x": {ID: "user-x", Status: "active"}},
		rolesByUserID: map[string]string{"user-x": "manager"},
	}
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"emp-2": {
			"id":           "emp-2",
			"user_id":      "user-x",
			"tenant_id":    "t1",
			"company_id":   "c1",
			"pos_role":     "manager",
			"pos_pin_hash": string(pinHash),
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	result, err := svc.Credentials.VerifyEmployeePIN(ctx, types.VerifyEmployeePINRequest{
		PIN:        "7777",
		EmployeeID: "emp-2",
	})
	if err != nil {
		t.Fatalf("VerifyEmployeePIN with explicit employee_id: %v", err)
	}
	if result.Data["verified"] != true {
		t.Fatalf("expected verified=true; got %v", result.Data["verified"])
	}
}

func TestServices_VerifyEmployeePIN_CrossCompanyFallback(t *testing.T) {
	pinHash, _ := bcrypt.GenerateFromPassword([]byte("9999"), bcrypt.DefaultCost)
	userRepo := &stubUserRepo{
		usersByID:          map[string]*types.User{"user-cross": {ID: "user-cross", Status: "active"}},
		rolesByUserID:      map[string]string{"user-cross": "cashier"},
		activeCompanyRoles: map[string][]string{"user-cross": {"c1"}},
	}
	repo := newStubEntityRepo()
	// Employee belongs to a different company but same tenant. The lookup
	// must stay in the session company; a tenant-wide retry would let this
	// PIN authenticate against company c1.
	repo.data["Employee"] = map[string]map[string]any{
		"emp-cross": {
			"id":           "emp-cross",
			"user_id":      "user-cross",
			"tenant_id":    "t1",
			"company_id":   "c2",
			"pos_role":     "cashier",
			"pos_pin_hash": string(pinHash),
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	_, err := svc.Credentials.VerifyEmployeePIN(ctx, types.VerifyEmployeePINRequest{
		PIN:    "9999",
		UserID: "emp-cross",
	})
	if err == nil {
		t.Fatal("expected PIN lookup to stay in the session company")
	}
}

func TestServices_VerifyEmployeePIN_LinkedAllowsAuthRoleEvenIfHrPosRoleNotTerminal(t *testing.T) {
	pinHash, err := bcrypt.GenerateFromPassword([]byte("2222"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash pin: %v", err)
	}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"u-acct": {ID: "u-acct", Status: "active"},
		},
		rolesByUserID: map[string]string{"u-acct": "cashier"},
	}
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"e-acct": {
			"id": "e-acct", "user_id": "u-acct", "tenant_id": "t1", "company_id": "c1",
			"pos_role": "accountant", "pos_pin_hash": string(pinHash),
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	res, err := svc.Credentials.VerifyEmployeePIN(ctx, types.VerifyEmployeePINRequest{
		PIN: "2222", UserID: "u-acct", CompanyID: "c1",
	})
	if err != nil {
		t.Fatalf("expected success when auth role is cashier even if HR pos_role is accountant: %v", err)
	}
	if res.Data["verified"] != true {
		t.Error("expected verified true")
	}
}

func TestServices_VerifyEmployeePIN_NoLinkedUser(t *testing.T) {
	userRepo := &stubUserRepo{
		usersByID:     map[string]*types.User{},
		rolesByUserID: map[string]string{},
	}
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"emp-no-user": {"id": "emp-no-user", "user_id": "", "tenant_id": "t1", "company_id": "c1"},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	_, err := svc.Credentials.VerifyEmployeePIN(ctx, types.VerifyEmployeePINRequest{
		PIN:        "1111",
		EmployeeID: "emp-no-user",
	})
	if err == nil {
		t.Fatal("expected error for employee without linked user and missing pin")
	}
	if !apperr.IsForbidden(err) {
		t.Fatalf("expected Forbidden error; got %v", err)
	}
}

func TestServices_VerifyEmployeePIN_StandalonePosRole_AllowsPINWhenNoLinkedUser(t *testing.T) {
	pinHash, err := bcrypt.GenerateFromPassword([]byte("4242"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash pin: %v", err)
	}
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"e-stand": {
			"id": "e-stand", "tenant_id": "t1", "company_id": "c1", "user_id": "", "pos_pin_hash": string(pinHash), "pos_role": "cashier",
		},
	}
	svc := NewServices(testDeps(repo, &stubUserRepo{}, nil), &stubUserRepo{})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	res, err := svc.Credentials.VerifyEmployeePIN(ctx, types.VerifyEmployeePINRequest{PIN: "4242", EmployeeID: "e-stand"})
	if err != nil {
		t.Fatalf("VerifyEmployeePIN standalone: %v", err)
	}
	if res.Data["verified"] != true {
		t.Fatalf("expected verified true, got %+v", res)
	}
}

func TestServices_VerifyEmployeePIN_StandaloneRejectsMissingPosRole(t *testing.T) {
	pinHash, err := bcrypt.GenerateFromPassword([]byte("4242"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash pin: %v", err)
	}
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"e-stand": {"id": "e-stand", "tenant_id": "t1", "user_id": "", "pos_pin_hash": string(pinHash), "pos_role": ""},
	}
	svc := NewServices(testDeps(repo, &stubUserRepo{}, nil), &stubUserRepo{})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if _, err := svc.Credentials.VerifyEmployeePIN(ctx, types.VerifyEmployeePINRequest{PIN: "4242", EmployeeID: "e-stand"}); err == nil {
		t.Fatal("expected error when employee has PIN but no eligible pos_role without linked user")
	}
}

func TestServices_VerifyEmployeePIN_StandaloneRejectsNonEligiblePosRole(t *testing.T) {
	pinHash, err := bcrypt.GenerateFromPassword([]byte("7575"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash pin: %v", err)
	}
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"e-stand": {
			"id":           "e-stand",
			"tenant_id":    "t1",
			"user_id":      "",
			"pos_pin_hash": string(pinHash),
			"pos_role":     "accountant",
		},
	}
	svc := NewServices(testDeps(repo, &stubUserRepo{}, nil), &stubUserRepo{})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if _, err := svc.Credentials.VerifyEmployeePIN(ctx, types.VerifyEmployeePINRequest{PIN: "7575", EmployeeID: "e-stand"}); err == nil {
		t.Fatal("expected error for pos_role outside POS-eligible roles")
	}
}

func TestServices_CreateUser_AutoCreatesEmployeeID(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		UserID:    "u-test",
		TenantID:  "tenant-1",
		CompanyID: "company-1",
		Role:      "platform_admin",
	})
	userRepo := &stubUserRepo{
		usersByID:        make(map[string]*types.User),
		usersByEmail:     make(map[string]*types.User),
		companyTenantIDs: map[string]string{"company-1": "tenant-1"},
	}
	repo := newStubEntityRepo()
	repo.data["Company"] = map[string]map[string]any{
		"company-1": {"id": "company-1", "tenant_id": "tenant-1"},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	u, err := svc.Users.CreateUser(ctx, types.CreateUserInput{
		TenantID: "tenant-1",
		Email:    "auto-employee@example.com",
		Password: "Pass1word!2026",
		FullName: "Auto User",
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if strings.TrimSpace(u.EmployeeID) == "" {
		t.Fatal("expected auto-generated employee_id")
	}
	emp := repo.data["Employee"][u.EmployeeID]
	if emp == nil {
		t.Fatal("expected Employee row to be auto-created")
	}
	if emp["user_id"] != u.ID {
		t.Errorf("expected employee.user_id=%s; got %v", u.ID, emp["user_id"])
	}
	if emp["tenant_id"] != "tenant-1" {
		t.Errorf("expected employee.tenant_id=tenant-1; got %v", emp["tenant_id"])
	}
}

func TestServices_CreateUser_UsesResolvedScopeWhenInputScopeMissing(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		UserID:    "u-test",
		TenantID:  "tenant-ctx",
		CompanyID: "company-ctx",
		Role:      "platform_admin",
	})
	userRepo := &stubUserRepo{
		usersByID:        make(map[string]*types.User),
		usersByEmail:     make(map[string]*types.User),
		companyTenantIDs: map[string]string{"company-ctx": "tenant-ctx"},
	}
	repo := newStubEntityRepo()
	repo.data["Company"] = map[string]map[string]any{
		"company-ctx": {"id": "company-ctx", "tenant_id": "tenant-ctx"},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	u, err := svc.Users.CreateUser(ctx, types.CreateUserInput{
		Email:    "resolved-scope@example.com",
		Password: "Pass1word!2026",
		FullName: "Resolved Scope",
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if u.TenantID != "tenant-ctx" {
		t.Fatalf("expected tenant_id from resolved scope, got %q", u.TenantID)
	}
	if u.DefaultCompanyID != "company-ctx" {
		t.Fatalf("expected company_id from resolved scope, got %q", u.DefaultCompanyID)
	}
	// A default company is stored with its tenant (users_default_company_tenant_chk).
	if u.DefaultTenantID != "tenant-ctx" {
		t.Fatalf("default tenant = %q, want the default company's tenant", u.DefaultTenantID)
	}
	if strings.TrimSpace(u.EmployeeID) == "" {
		t.Fatal("expected auto-generated employee_id when resolved tenant exists")
	}
	emp := repo.data["Employee"][u.EmployeeID]
	if emp == nil {
		t.Fatal("expected auto-created Employee row")
	}
	if emp["tenant_id"] != "tenant-ctx" {
		t.Fatalf("expected employee tenant_id tenant-ctx, got %v", emp["tenant_id"])
	}
	if emp["company_id"] != "company-ctx" {
		t.Fatalf("expected employee company_id company-ctx, got %v", emp["company_id"])
	}
}

func TestServices_CreateUser_RespectsProvidedEmployeeID(t *testing.T) {
	ctx := context.Background()
	userRepo := &stubUserRepo{
		usersByID:    make(map[string]*types.User),
		usersByEmail: make(map[string]*types.User),
	}
	repo := newStubEntityRepo()
	// Repair 180: the employee link is now rejected unless the employee
	// exists and is visible to the caller's company scope, so the fixture
	// must include a real (visible) Employee row for the provided id.
	repo.data["Employee"] = map[string]map[string]any{
		"employee-provided-1": {
			"id":      "employee-provided-1",
			"user_id": "",
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	u, err := svc.Users.CreateUser(ctx, types.CreateUserInput{
		TenantID:   "tenant-1",
		Email:      "provided-employee@example.com",
		Password:   "Pass1word!2026",
		EmployeeID: "employee-provided-1",
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if u.EmployeeID != "employee-provided-1" {
		t.Fatalf("expected provided employee_id to be kept; got %s", u.EmployeeID)
	}
	if got := repo.data["Employee"]["employee-provided-1"]["user_id"]; got != u.ID {
		t.Fatalf("expected employees.user_id to be linked to the created user; got %v", got)
	}
}

// Repair 180: users.employee_id must reference an employee the caller's
// company can see. A nonexistent (or cross-company, which looks identical
// to a company-scoped lookup) employee id must reject the create instead of
// silently keeping the id — the FK only checks employees.id exists anywhere,
// not that it belongs to this company.
func TestServices_CreateUser_RejectsUnknownEmployeeID(t *testing.T) {
	ctx := context.Background()
	userRepo := &stubUserRepo{
		usersByID:    make(map[string]*types.User),
		usersByEmail: make(map[string]*types.User),
	}
	repo := newStubEntityRepo()
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	_, err := svc.Users.CreateUser(ctx, types.CreateUserInput{
		TenantID:   "tenant-1",
		Email:      "unknown-employee@example.com",
		Password:   "Pass1word!2026",
		EmployeeID: "employee-does-not-exist",
	})
	if err == nil {
		t.Fatal("expected CreateUser to reject an employee_id the caller's company cannot see")
	}
}

func TestServices_CreateUser_ProvidedEmployeeIDSynchronizesEmployeeLink(t *testing.T) {
	ctx := context.Background()
	userRepo := &stubUserRepo{
		usersByID:    make(map[string]*types.User),
		usersByEmail: make(map[string]*types.User),
	}
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"employee-provided-2": {
			"id":      "employee-provided-2",
			"user_id": "",
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	u, err := svc.Users.CreateUser(ctx, types.CreateUserInput{
		TenantID:   "tenant-1",
		Email:      "provided-sync@example.com",
		Password:   "Pass1word!2026",
		EmployeeID: "employee-provided-2",
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	emp := repo.data["Employee"]["employee-provided-2"]
	if emp == nil {
		t.Fatal("expected employee row to exist")
	}
	if emp["user_id"] != u.ID {
		t.Fatalf("expected employee.user_id to sync to %s; got %v", u.ID, emp["user_id"])
	}
}

func TestServices_GetUserCompanies_DeniesCrossUserForNonAdmin(t *testing.T) {
	svc := NewServices(testDeps(newStubEntityRepo(), &stubUserRepo{}, nil), &stubUserRepo{})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		UserID:    "u1",
		Role:      "cashier",
		TenantID:  "t-1",
		CompanyID: "c-1",
	})
	if _, err := svc.Users.GetUserCompanies(ctx, "u2"); err == nil {
		t.Fatal("expected cross-user request to be forbidden for non-admin role")
	}
}

func TestServices_GetUserCompanies_AllowsPrivilegedRole(t *testing.T) {
	svc := NewServices(testDeps(newStubEntityRepo(), &stubUserRepo{}, nil), &stubUserRepo{})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		UserID:    "admin-1",
		Role:      "tenant_admin",
		TenantID:  "t-1",
		CompanyID: "c-1",
	})
	if _, err := svc.Users.GetUserCompanies(ctx, "u2"); err != nil {
		t.Fatalf("expected privileged caller to read managed user companies, got %v", err)
	}
}

// stubUserRepo implements repository.UserRepository for tests.
type stubUserRepo struct {
	tenantLifecycle   string
	usersByID         map[string]*types.User
	usersByEmail      map[string]*types.User
	usersByEmployeeID map[string]*types.User
	rolesByUserID     map[string]string
	// activeCompanyRoles lists company IDs (per user) for UserHasActiveRoleForCompany.
	activeCompanyRoles map[string][]string
	// companyRoleTypes maps companyID -> role type returned by GetRoleForCompany.
	// When nil/empty, GetRoleForCompany returns no role (the default).
	companyRoleTypes map[string]string
	companyTenantIDs map[string]string
	createErr        error
}

type stubUserRepoWithCompanyAccess struct {
	stubUserRepo
	access []types.UserCompanyAccess
}

func (s *stubUserRepo) FindByEmail(ctx context.Context, email string) (*types.User, error) {
	if u, ok := s.usersByEmail[email]; ok {
		return u, nil
	}
	return nil, types.ErrUserNotFound
}

func (s *stubUserRepo) FindByOIDCSubject(_ context.Context, _, _ string) (*types.User, error) {
	return nil, types.ErrUserNotFound
}

func (s *stubUserRepo) LinkOIDCIdentity(_ context.Context, _, _, _ string) error {
	return nil
}

func (s *stubUserRepo) FindByID(ctx context.Context, id string) (*types.User, error) {
	if u, ok := s.usersByID[id]; ok {
		return u, nil
	}
	return nil, types.ErrUserNotFound
}

func (s *stubUserRepo) FindByEmployeeID(ctx context.Context, employeeID string) (*types.User, error) {
	if s.usersByEmployeeID == nil {
		s.usersByEmployeeID = make(map[string]*types.User)
		// Populate from usersByID if possible
		for _, u := range s.usersByID {
			if u.EmployeeID != "" {
				s.usersByEmployeeID[u.EmployeeID] = u
			}
		}
	}
	if u, ok := s.usersByEmployeeID[employeeID]; ok {
		return u, nil
	}
	return nil, types.ErrUserNotFound
}

func (s *stubUserRepo) FindByIDForAuth(ctx context.Context, id string) (*types.User, error) {
	return s.FindByID(ctx, id)
}

func (s *stubUserRepo) Create(ctx context.Context, u *types.User) error {
	if s.createErr != nil {
		return s.createErr
	}
	if s.usersByID == nil {
		s.usersByID = make(map[string]*types.User)
		s.usersByEmail = make(map[string]*types.User)
	}
	cp := *u
	s.usersByID[u.ID] = &cp
	s.usersByEmail[u.Email] = &cp
	return nil
}

func (s *stubUserRepo) UpdateStatus(_ context.Context, u *types.User) error {
	stored, ok := s.usersByID[u.ID]
	if !ok {
		return types.ErrUserNotFound
	}
	stored.Status = u.Status
	return nil
}

func (s *stubUserRepo) UpdatePassword(_ context.Context, u *types.User) error {
	stored, ok := s.usersByID[u.ID]
	if !ok {
		return types.ErrUserNotFound
	}
	stored.PasswordHash = u.PasswordHash
	return nil
}

func (s *stubUserRepo) Update(ctx context.Context, u *types.User) error {
	if s.usersByID == nil {
		s.usersByID = make(map[string]*types.User)
	}
	if s.usersByEmail == nil {
		s.usersByEmail = make(map[string]*types.User)
	}
	cp := *u
	s.usersByID[u.ID] = &cp
	s.usersByEmail[u.Email] = &cp
	return nil
}

func (s *stubUserRepo) UpdateLastLogin(ctx context.Context, id string) error { return nil }
func (s *stubUserRepo) DeleteIdentity(_ context.Context, u *types.User) error {
	if _, ok := s.usersByID[u.ID]; !ok {
		return types.ErrUserNotFound
	}
	delete(s.usersByID, u.ID)
	delete(s.usersByEmail, u.Email)
	return nil
}

func (s *stubUserRepo) HasOtherActiveAdmin(_ context.Context, _, userID string, tenantWide bool) (bool, error) {
	for id, role := range s.rolesByUserID {
		if id != userID && (role == "tenant_admin" || (!tenantWide && role == "company_admin")) {
			return true, nil
		}
	}
	return false, nil
}

func (s *stubUserRepo) UpdateMeProfile(ctx context.Context, userID, displayName string, _, _, _, _ *bool) error {
	return nil
}

func (s *stubUserRepo) GetUserPreferences(_ context.Context, _, _ string) (*types.UserPreferences, error) {
	return nil, nil
}

func (s *stubUserRepo) SeedUserPreferencesFromUser(_ context.Context, _, _ string, _ *types.User) error {
	return nil
}

func (s *stubUserRepo) MergeUserPreferences(
	_ context.Context,
	tenantID, userID string,
	patch types.UserPreferencesPatch,
) (*types.UserPreferences, error) {
	return &types.UserPreferences{TenantID: tenantID, UserID: userID}, nil
}

func (s *stubUserRepo) GetCompanyAccess(ctx context.Context, userID string) ([]types.UserCompanyAccess, error) {
	return nil, nil
}

func (s *stubUserRepoWithCompanyAccess) GetCompanyAccess(
	ctx context.Context,
	userID string,
) ([]types.UserCompanyAccess, error) {
	return s.access, nil
}

func (s *stubUserRepo) AddCompanyAccess(ctx context.Context, a *types.UserCompanyAccess) error {
	return nil
}

func (s *stubUserRepo) ListByTenant(
	ctx context.Context,
	tenantID string,
	limit, offset int,
) ([]types.User, int64, error) {
	return nil, 0, nil
}

func (s *stubUserRepo) ListByTenantForCompany(
	ctx context.Context,
	tenantID, companyID string,
	limit, offset int,
) ([]types.User, int64, error) {
	return nil, 0, nil
}

func (s *stubUserRepo) ListUsers(context.Context, types.UserListFilter) ([]types.User, int64, error) {
	return nil, 0, nil
}

func (s *stubUserRepo) GetEffectiveRoleForUser(ctx context.Context, userID string) (string, error) {
	if s.rolesByUserID != nil {
		if r, ok := s.rolesByUserID[userID]; ok {
			return r, nil
		}
	}
	return "viewer", nil
}

func (s *stubUserRepo) GetEffectiveRolesForUser(ctx context.Context, userID string) ([]string, error) {
	role, err := s.GetEffectiveRoleForUser(ctx, userID)
	return []string{role}, err
}

func (s *stubUserRepo) UserHasActiveRoleForCompany(ctx context.Context, userID, companyID string) (bool, error) {
	if s.activeCompanyRoles == nil {
		return false, nil
	}
	want := strings.TrimSpace(companyID)
	for _, c := range s.activeCompanyRoles[userID] {
		if strings.EqualFold(strings.TrimSpace(c), want) {
			return true, nil
		}
	}
	return false, nil
}

func (s *stubUserRepo) ResolveTenantForUser(ctx context.Context, userID string) (string, error) {
	if u, ok := s.usersByID[userID]; ok && u != nil {
		return u.TenantID, nil
	}
	return "", nil
}

func (s *stubUserRepo) GetCompanyTenantID(_ context.Context, companyID string) (string, error) {
	if s.companyTenantIDs != nil {
		return s.companyTenantIDs[companyID], nil
	}
	return "", nil
}

func (s *stubUserRepo) Upsert(ctx context.Context, u *types.User) error {
	if s.createErr != nil {
		return s.createErr
	}
	if s.usersByID == nil {
		s.usersByID = make(map[string]*types.User)
		s.usersByEmail = make(map[string]*types.User)
	}
	cp := *u
	s.usersByID[u.ID] = &cp
	s.usersByEmail[u.Email] = &cp
	return nil
}

func (s *stubUserRepo) GetCompanyDisplayName(ctx context.Context, companyID string) (string, error) {
	return "", nil
}

func (s *stubUserRepo) GetTenantMFAEnforcement(context.Context, string) (string, error) {
	return "off", nil
}

func (s *stubUserRepo) SetDeveloperMode(ctx context.Context, userID string, enabled bool) error {
	return nil
}

// ---------------------------------------------------------------------------
// workspaceStubSystemRepo — minimal SystemRepository for Login(workspace) tests
// ---------------------------------------------------------------------------

type workspaceStubSystemRepo struct {
	byHost map[string]*types.Tenant
}

func (w *workspaceStubSystemRepo) GetTenantByHosts(_ context.Context, hosts []string) (map[string]any, error) {
	for _, h := range hosts {
		key := strings.ToLower(strings.TrimSpace(h))
		if t := w.byHost[key]; t != nil {
			return map[string]any{
				"id":   t.ID,
				"name": t.Name,
			}, nil
		}
	}
	return nil, nil
}

func (w *workspaceStubSystemRepo) GetTenantByHost(ctx context.Context, host string) (map[string]any, error) {
	return w.GetTenantByHosts(ctx, []string{host})
}

func (w *workspaceStubSystemRepo) ListTenants(_ context.Context, _, _ int32) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

func (w *workspaceStubSystemRepo) ListCompanies(_ context.Context, _ string, _, _ int32) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

// stubEntityRepo — minimal EntityRepository for TrackSession tests
// ---------------------------------------------------------------------------

type stubEntityRepo struct {
	// mu guards data and the lastList* fields. Logout deactivates sessions in
	// background goroutines (each calling Update), which run concurrently with
	// test assertions reading the same map — so every map access is serialized.
	mu              sync.Mutex
	data            map[string]map[string]map[string]any
	sys             plugincaps.SystemLookupPort
	createErr       error
	lastListEntity  string
	lastListFilters map[string]any
}

// rowField returns data[entity][id][key] under the lock. Used by tests that read
// rows mutated by async logout workers.
func (m *stubEntityRepo) rowField(entity, id, key string) any {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rows := m.data[entity]; rows != nil {
		if row := rows[id]; row != nil {
			return row[key]
		}
	}
	return nil
}

// countFieldValue returns how many rows of entity have field==val, under the lock.
func (m *stubEntityRepo) countFieldValue(entity, key string, val any) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, row := range m.data[entity] {
		if row[key] == val {
			n++
		}
	}
	return n
}

func newStubEntityRepo() *stubEntityRepo {
	return &stubEntityRepo{data: map[string]map[string]map[string]any{}}
}

func (m *stubEntityRepo) QueryAnalytical(
	ctx context.Context,
	entity string,
	opts plugincaps.Pagination,
	filters map[string]any,
	groupBy []plugincaps.GroupOption,
	aggregations []plugincaps.AggregationOption,
) ([]map[string]any, error) {
	items, _, err := m.List(ctx, entity, filters, opts.Limit, opts.Offset)
	return items, err
}

func (m *stubEntityRepo) List(
	_ context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastListEntity = entity
	if filters != nil {
		m.lastListFilters = make(map[string]any, len(filters))
		for k, v := range filters {
			m.lastListFilters[k] = v
		}
	} else {
		m.lastListFilters = nil
	}
	rows := m.data[entity]
	if rows == nil {
		return []map[string]any{}, 0, nil
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		match := true
		for k, v := range filters {
			if k == "include_archived" || k == "include_total" || k == "__skip_total" || k == "__fields" || k == "__full_row" {
				continue
			}
			if opMap, ok := v.(map[string]any); ok {
				if inRaw, hasIn := opMap["$in"]; hasIn {
					inVals, ok := inRaw.([]any)
					if !ok {
						match = false
						break
					}
					found := false
					for _, in := range inVals {
						if row[k] == in {
							found = true
							break
						}
					}
					if !found {
						match = false
						break
					}
					continue
				}
			}
			if row[k] != v {
				match = false
				break
			}
		}
		if match {
			cp := make(map[string]any, len(row))
			for k, v := range row {
				cp[k] = v
			}
			out = append(out, cp)
		}
	}
	total := int64(len(out))
	if offset > 0 && int(offset) < len(out) {
		out = out[offset:]
	}
	if offset > 0 && int(offset) >= len(out) {
		return []map[string]any{}, total, nil
	}
	if limit > 0 && int(limit) < len(out) {
		out = out[:limit]
	}
	return out, total, nil
}

func (m *stubEntityRepo) ListForUpdate(
	ctx context.Context,
	e string,
	f map[string]any,
	l, o int32,
) ([]map[string]any, int64, error) {
	return m.List(ctx, e, f, l, o)
}

func (m *stubEntityRepo) ListWithCursor(
	ctx context.Context,
	e string,
	f map[string]any,
	l int32,
	_ string,
) ([]map[string]any, int64, int64, error) {
	return nil, 0, 0, nil
}

func (m *stubEntityRepo) Get(_ context.Context, entity, id string) (map[string]any, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.data[entity] != nil {
		if row, ok := m.data[entity][id]; ok {
			return row, nil
		}
	}
	return nil, apperr.NotFound(entity, id)
}

func (m *stubEntityRepo) Create(_ context.Context, entity string, payload map[string]any) (map[string]any, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.createErr != nil {
		err := m.createErr
		m.createErr = nil
		return nil, err
	}
	if m.data[entity] == nil {
		m.data[entity] = map[string]map[string]any{}
	}
	id, _ := payload["id"].(string)
	cpy := make(map[string]any, len(payload))
	for k, v := range payload {
		cpy[k] = v
	}
	m.data[entity][id] = cpy
	return cpy, nil
}

func (m *stubEntityRepo) Update(
	ctx context.Context,
	entity, id string,
	payload map[string]any,
) (map[string]any, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.data[entity] == nil || m.data[entity][id] == nil {
		return nil, apperr.NotFound(entity, id)
	}
	// Simulate tenant/company scope filtering: if context has tenant_id and session has different tenant_id, fail
	scope := tenant.FromContext(ctx)
	if scope.TenantID != "" {
		if row := m.data[entity][id]; row != nil {
			if sessionTenantID, ok := row["tenant_id"].(string); ok && sessionTenantID != "" &&
				sessionTenantID != scope.TenantID {
				return nil, apperr.NotFound(entity, id) // Scope mismatch - simulate filtered update
			}
		}
	}
	for k, v := range payload {
		m.data[entity][id][k] = v
	}
	return m.data[entity][id], nil
}

// stubEntityRepoPgxNoRowsOnEmployee returns pgx.ErrNoRows for Employee Get/Update, matching
// PostgresEntityRepository when a scoped query matches no row (apperr.NotFound is not used there).
type stubEntityRepoPgxNoRowsOnEmployee struct {
	*stubEntityRepo
}

func (m *stubEntityRepoPgxNoRowsOnEmployee) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	if strings.EqualFold(strings.TrimSpace(entity), "employee") {
		return nil, pgx.ErrNoRows
	}
	return m.stubEntityRepo.Get(ctx, entity, id)
}

func (m *stubEntityRepoPgxNoRowsOnEmployee) Update(
	ctx context.Context,
	entity, id string,
	payload map[string]any,
) (map[string]any, error) {
	if strings.EqualFold(strings.TrimSpace(entity), "employee") {
		return nil, pgx.ErrNoRows
	}
	return m.stubEntityRepo.Update(ctx, entity, id, payload)
}

func (m *stubEntityRepo) Delete(_ context.Context, entity, id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.data[entity] == nil || m.data[entity][id] == nil {
		return false, nil
	}
	delete(m.data[entity], id)
	return true, nil
}

func (m *stubEntityRepo) HardDelete(context.Context, string, string) (bool, error) { return false, nil }

func (m *stubEntityRepo) Archive(context.Context, string, string, string) (map[string]any, error) {
	return nil, nil
}

func (m *stubEntityRepo) Restore(context.Context, string, string) (map[string]any, error) {
	return nil, nil
}

func (m *stubEntityRepo) Void(context.Context, string, string, string) (map[string]any, error) {
	return nil, nil
}

func (m *stubEntityRepo) Count(_ context.Context, entity string, filters map[string]any) (int64, error) {
	items, total, err := m.List(context.Background(), entity, filters, 0, 0)
	if err != nil {
		return 0, err
	}
	_ = items
	return total, nil
}

func (m *stubEntityRepo) ListData(
	ctx context.Context,
	e string,
	f map[string]any,
	l, o int32,
) ([]map[string]any, error) {
	items, _, err := m.List(ctx, e, f, l, o)
	return items, err
}

func (m *stubEntityRepo) Search(context.Context, string, string, []string, int32) ([]map[string]any, error) {
	return nil, nil
}

func (m *stubEntityRepo) SearchPage(
	context.Context,
	string,
	string,
	[]string,
	int32,
	int32,
) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

func (m *stubEntityRepo) SearchPageData(
	context.Context,
	string,
	string,
	[]string,
	int32,
	int32,
) ([]map[string]any, error) {
	return nil, nil
}

func (m *stubEntityRepo) SearchCount(context.Context, string, string, []string) (int64, error) {
	return 0, nil
}

func (m *stubEntityRepo) QueryEntityPage(
	context.Context,
	string,
	plugincaps.QueryPageParams,
) (plugincaps.QueryPageResult, error) {
	return plugincaps.QueryPageResult{}, nil
}

func (m *stubEntityRepo) QueryEntityData(
	context.Context,
	string,
	plugincaps.QueryPageParams,
) ([]map[string]any, error) {
	return nil, nil
}

func (m *stubEntityRepo) CountEntity(context.Context, string, plugincaps.QueryPageParams) (int64, error) {
	return 0, nil
}

func (m *stubEntityRepo) Sum(context.Context, string, string, map[string]any) (float64, error) {
	return 0, nil
}

func (m *stubEntityRepo) MaxUpdatedAt(context.Context, string, map[string]any) (*time.Time, error) {
	return nil, nil
}

func (m *stubEntityRepo) ResolveRegisterHome(_ context.Context, registerID string) (string, string, error) {
	for _, bucket := range m.data {
		if item, ok := bucket[registerID]; ok {
			tid, _ := item["tenant_id"].(string)
			cid, _ := item["company_id"].(string)
			if tid != "" && cid != "" {
				return tid, cid, nil
			}
		}
	}
	return "", "", apperr.NotFound("register", registerID)
}

func (m *stubEntityRepo) SystemLookupPort() plugincaps.SystemLookupPort { return m.sys }

var _ plugincaps.CRUDPort = (*stubEntityRepo)(nil)

type countingEntityRepo struct {
	*stubEntityRepo
	updateCalls         int
	createCalls         int
	updateCallsByEntity map[string]int
	createCallsByEntity map[string]int
}

func (m *countingEntityRepo) Update(
	ctx context.Context,
	entity, id string,
	payload map[string]any,
) (map[string]any, error) {
	m.updateCalls++
	if m.updateCallsByEntity == nil {
		m.updateCallsByEntity = map[string]int{}
	}
	m.updateCallsByEntity[entity]++
	return m.stubEntityRepo.Update(ctx, entity, id, payload)
}

func (m *countingEntityRepo) Create(
	ctx context.Context,
	entity string,
	payload map[string]any,
) (map[string]any, error) {
	m.createCalls++
	if m.createCallsByEntity == nil {
		m.createCallsByEntity = map[string]int{}
	}
	m.createCallsByEntity[entity]++
	return m.stubEntityRepo.Create(ctx, entity, payload)
}

// ---------------------------------------------------------------------------
// Password reset tests (6-1)
// ---------------------------------------------------------------------------

func TestSendPasswordResetEmail_UnknownEmail(t *testing.T) {
	// Should succeed silently (no user found — avoids email enumeration)
	userRepo := &stubUserRepo{
		usersByID:    map[string]*types.User{},
		usersByEmail: map[string]*types.User{},
	}
	repo := newStubEntityRepo()
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	err := svc.Credentials.SendPasswordResetEmail(context.Background(), "nobody@example.com", "")
	if err != nil {
		t.Fatalf("expected nil for unknown email; got %v", err)
	}
}

func TestSendPasswordResetEmail_Empty(t *testing.T) {
	svc := NewServices(testDeps(newStubEntityRepo(), &stubUserRepo{}, nil), &stubUserRepo{})
	err := svc.Credentials.SendPasswordResetEmail(context.Background(), "", "")
	if err == nil {
		t.Fatal("expected validation error for empty email")
	}
}

func TestResetUserPassword_Expired(t *testing.T) {
	ctx := context.Background()
	tokens := newMemoryAuthTokenStore()
	tokens.seed(credentials.TokenPasswordReset, "u1", "", "tok1", time.Now().Add(-2*time.Hour))
	userRepo := &stubUserRepo{usersByID: map[string]*types.User{"u1": {ID: "u1"}}}
	svc := NewServices(testDeps(newStubEntityRepo(), userRepo, nil), userRepo, WithAuthTokenStore(tokens))
	err := svc.Credentials.ResetUserPassword(ctx, "tok1", "NewPass1234!")
	if err == nil {
		t.Fatal("expected expiry error")
	}
}

func TestChangePassword_WrongOldPassword(t *testing.T) {
	ctx := context.Background()
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct"), bcrypt.DefaultCost)
	user := &types.User{ID: "u1", PasswordHash: string(hash)}
	userRepo := &stubUserRepo{
		usersByID:    map[string]*types.User{"u1": user},
		usersByEmail: map[string]*types.User{},
	}
	svc := NewServices(testDeps(newStubEntityRepo(), userRepo, nil), userRepo)
	err := svc.Credentials.ChangePassword(ctx, "u1", "wrong", "NewPass1234!")
	if err == nil {
		t.Fatal("expected error for wrong old password")
	}
}

func TestChangePassword_Success(t *testing.T) {
	ctx := context.Background()
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct"), bcrypt.DefaultCost)
	user := &types.User{ID: "u1", PasswordHash: string(hash)}
	userRepo := &stubUserRepo{
		usersByID:    map[string]*types.User{"u1": user},
		usersByEmail: map[string]*types.User{"u@test.com": user},
	}
	svc := NewServices(testDeps(newStubEntityRepo(), userRepo, nil), userRepo, WithAuthTokenStore(newMemoryAuthTokenStore()))
	err := svc.Credentials.ChangePassword(ctx, "u1", "correct", "NewPass1234!")
	if err != nil {
		t.Fatalf("expected success; got %v", err)
	}
	// Old password should no longer work
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("correct")) == nil {
		t.Error("old password should be invalid after change")
	}
}

// ---------------------------------------------------------------------------
// Refresh token rotation tests (6-1)
// ---------------------------------------------------------------------------

func TestRefreshWithToken_InvalidToken(t *testing.T) {
	ctx := context.Background()
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(newStubEntityRepo(), nil, jwtMgr), nil, WithRefreshStore(newStubRefreshStore(nil)))
	_, err := svc.Session.RefreshWithToken(ctx, "nonexistent-token", "")
	if err == nil {
		t.Fatal("expected error for nonexistent refresh token")
	}
}

// stubRefreshStore is the in-memory refresh store that also records
// revocations and can age used tokens past the reuse grace window.
type stubRefreshStore struct {
	*platformauth.MemoryRefreshTokenStore
	usedAge         time.Duration
	revokedUsers    []string
	revokedFamilies []string
	revokeErr       error
}

func newStubRefreshStore(seed map[string]platformauth.RefreshTokenRecord) *stubRefreshStore {
	s := &stubRefreshStore{MemoryRefreshTokenStore: platformauth.NewMemoryRefreshTokenStore()}
	now := time.Now()
	for token, rec := range seed {
		rec.FamilyStartedAt = now
		rec.ExpiresAt = now.Add(time.Hour)
		if err := s.Store(context.Background(), token, rec); err != nil {
			panic(err)
		}
	}
	return s
}

func (s *stubRefreshStore) Get(ctx context.Context, token string) (*platformauth.RefreshTokenRecord, error) {
	rec, err := s.MemoryRefreshTokenStore.Get(ctx, token)
	if rec != nil && rec.UsedAt != nil && s.usedAge > 0 {
		aged := rec.UsedAt.Add(-s.usedAge)
		rec.UsedAt = &aged
	}
	return rec, err
}

func (s *stubRefreshStore) RevokeFamily(ctx context.Context, familyID string) error {
	s.revokedFamilies = append(s.revokedFamilies, familyID)
	if s.revokeErr != nil {
		return s.revokeErr
	}
	return s.MemoryRefreshTokenStore.RevokeFamily(ctx, familyID)
}

func (s *stubRefreshStore) RevokeUser(ctx context.Context, userID string) error {
	s.revokedUsers = append(s.revokedUsers, userID)
	if s.revokeErr != nil {
		return s.revokeErr
	}
	return s.MemoryRefreshTokenStore.RevokeUser(ctx, userID)
}

// ---------------------------------------------------------------------------
// TrackSession regression tests
// ---------------------------------------------------------------------------

func TestTrackSession_NoCompanyContext(t *testing.T) {
	repo := newStubEntityRepo()
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-1": {
				ID:         "user-1",
				TenantID:   "tenant-1",
				EmployeeID: "", // No employee mapping for this test
			},
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1",
		UserID:   "user-1",
	})

	result, err := svc.Session.TrackSession(ctx, types.TrackSessionRequest{
		SessionID: "sess-no-company",
	})
	if err != nil {
		t.Fatalf("TrackSession without company should succeed: %v", err)
	}
	if result.Success != true {
		t.Errorf("expected success=true; got %v", result)
	}

	row := repo.data["UserSession"]["sess-no-company"]
	if row == nil {
		t.Fatal("session row not created")
	}
	if row["tenant_id"] != "tenant-1" {
		t.Errorf("expected tenant_id=tenant-1; got %v", row["tenant_id"])
	}
	if _, hasCompany := row["company_id"]; hasCompany {
		t.Errorf("company_id should not be set when no company in scope; got %v", row["company_id"])
	}
}

func TestTrackSession_WithCompanyContext(t *testing.T) {
	repo := newStubEntityRepo()
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-1": {
				ID:         "user-1",
				TenantID:   "tenant-1",
				EmployeeID: "", // No employee mapping for this test
			},
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-1",
		UserID:    "user-1",
	})

	result, err := svc.Session.TrackSession(ctx, types.TrackSessionRequest{
		SessionID: "sess-with-company",
	})
	if err != nil {
		t.Fatalf("TrackSession with company should succeed: %v", err)
	}
	if result.Success != true {
		t.Errorf("expected success=true; got %v", result)
	}

	row := repo.data["UserSession"]["sess-with-company"]
	if row == nil {
		t.Fatal("session row not created")
	}
	if row["tenant_id"] != "tenant-1" {
		t.Errorf("expected tenant_id=tenant-1; got %v", row["tenant_id"])
	}
	if row["company_id"] != "company-1" {
		t.Errorf("expected company_id=company-1; got %v", row["company_id"])
	}
}

func TestTrackSession_UpdateExisting(t *testing.T) {
	repo := newStubEntityRepo()
	repo.data["UserSession"] = map[string]map[string]any{
		"sess-existing": {"id": "sess-existing", "tenant_id": "tenant-1", "status": "idle"},
	}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-1": {
				ID:         "user-1",
				TenantID:   "tenant-1",
				EmployeeID: "", // No employee mapping for this test
			},
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1",
		UserID:   "user-1",
	})

	result, err := svc.Session.TrackSession(ctx, types.TrackSessionRequest{
		SessionID: "sess-existing",
	})
	if err != nil {
		t.Fatalf("TrackSession update should succeed: %v", err)
	}
	if result.Success != true {
		t.Errorf("expected success=true; got %v", result)
	}

	row := repo.data["UserSession"]["sess-existing"]
	if row["status"] != "active" {
		t.Errorf("expected status=active after update; got %v", row["status"])
	}
}

func TestTrackSession_DuplicateCreateIsIdempotent(t *testing.T) {
	repo := newStubEntityRepo()
	repo.data["UserSession"] = map[string]map[string]any{
		"sess-race": {"id": "sess-race", "tenant_id": "tenant-1", "status": "idle"},
	}
	repo.createErr = &pgconn.PgError{
		Code:           "23505",
		ConstraintName: "user_sessions_pkey",
	}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-1": {
				ID:         "user-1",
				TenantID:   "tenant-1",
				EmployeeID: "", // No employee mapping for this test
			},
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1",
		UserID:   "user-1",
	})

	result, err := svc.Session.TrackSession(ctx, types.TrackSessionRequest{
		SessionID: "sess-race",
	})
	if err != nil {
		t.Fatalf("TrackSession should tolerate duplicate create: %v", err)
	}
	if result.Success != true {
		t.Errorf("expected success=true; got %v", result)
	}

	row := repo.data["UserSession"]["sess-race"]
	if row["status"] != "active" {
		t.Errorf("expected status=active after duplicate-create recovery; got %v", row["status"])
	}
}

func TestTrackSession_DuplicateCreateDifferentConstraintFails(t *testing.T) {
	repo := newStubEntityRepo()
	repo.createErr = &pgconn.PgError{
		Code:           "23505",
		ConstraintName: "some_other_unique",
	}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-1": {
				ID:         "user-1",
				TenantID:   "tenant-1",
				EmployeeID: "", // No employee mapping for this test
			},
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1",
		UserID:   "user-1",
	})

	_, err := svc.Session.TrackSession(ctx, types.TrackSessionRequest{
		SessionID: "sess-fail",
		Action:    "session_opened",
	})
	if err == nil {
		t.Fatal("expected error for non-session duplicate constraint")
	}
	if !strings.Contains(err.Error(), "auth.create.UserSession.failed") {
		t.Errorf("expected track session create wrapped error; got %v", err)
	}
}

// TestTrackSession_DuplicateCreateUpdateFailsDueToScope verifies that when duplicate create
// happens and retry update fails due to tenant/company scope mismatch, we still return success
// (idempotent behavior - session exists, which is the goal).
func TestTrackSession_DuplicateCreateUpdateFailsDueToScope(t *testing.T) {
	repo := newStubEntityRepo()
	// Simulate: session was created by concurrent request with different tenant scope
	repo.data["UserSession"] = map[string]map[string]any{
		"sess-scope-mismatch": {
			"id":        "sess-scope-mismatch",
			"tenant_id": "tenant-other", // Different tenant than current context
			"status":    "active",
		},
	}
	// First update will fail (not found due to scope filter)
	// Create will fail with unique violation (session exists)
	// Retry update will fail (scope mismatch - session has tenant-other, context has tenant-1)
	// Should still return success since session exists
	repo.createErr = &pgconn.PgError{
		Code:           "23505",
		ConstraintName: "user_sessions_pkey",
	}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-1": {
				ID:         "user-1",
				TenantID:   "tenant-1",
				EmployeeID: "", // No employee mapping for this test
			},
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1", // Different from session's tenant-other
		UserID:   "user-1",
	})

	result, err := svc.Session.TrackSession(ctx, types.TrackSessionRequest{
		SessionID: "sess-scope-mismatch",
	})
	if err != nil {
		t.Fatalf("TrackSession should succeed even when update fails due to scope mismatch: %v", err)
	}
	if result.Success != true {
		t.Errorf("expected success=true; got %v", result)
	}
	if result.Data["session_id"] != "sess-scope-mismatch" {
		t.Errorf("expected session_id=sess-scope-mismatch; got %v", result.Data["session_id"])
	}
}

// TestTrackSession_ResolvesEmployeeID verifies that TrackSession resolves employee_id
// from auth user_id and writes it to user_sessions.user_id (FK constraint requirement).
func TestTrackSession_ResolvesEmployeeID(t *testing.T) {
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"employee-1": {
			"id": "employee-1", "tenant_id": "tenant-1", "company_id": "company-1",
		},
	}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-1": {
				ID:         "user-1",
				TenantID:   "tenant-1",
				EmployeeID: "employee-1", // User has employee mapping
			},
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-1",
		UserID:    "user-1",
	})

	result, err := svc.Session.TrackSession(ctx, types.TrackSessionRequest{
		SessionID: "sess-with-employee",
		UserAgent: "Test Browser",
	})
	if err != nil {
		t.Fatalf("TrackSession should succeed: %v", err)
	}
	if result.Success != true {
		t.Errorf("expected success=true; got %v", result)
	}

	row := repo.data["UserSession"]["sess-with-employee"]
	if row == nil {
		t.Fatal("session row not created")
	}
	// Should write employee_id to user_id column (FK constraint)
	if row["user_id"] != "employee-1" {
		t.Errorf("expected user_id=employee-1; got %v", row["user_id"])
	}
	if row["user_agent"] != "Test Browser" {
		t.Errorf("expected user_agent to be persisted; got %v", row["user_agent"])
	}
	// Verify auth_user_id is preserved in raw_payload
	rawPayload, ok := row["raw_payload"].(json.RawMessage)
	if !ok {
		t.Fatal("raw_payload not found or wrong type")
	}
	var payload map[string]any
	if err := json.Unmarshal(rawPayload, &payload); err != nil {
		t.Fatalf("failed to unmarshal raw_payload: %v", err)
	}
	if payload["auth_user_id"] != "user-1" {
		t.Errorf("expected auth_user_id=user-1 in payload; got %v", payload["auth_user_id"])
	}
}

func TestTrackSession_EmployeeRepoPgxNoRowsDoesNot500(t *testing.T) {
	base := newStubEntityRepo()
	repo := &stubEntityRepoPgxNoRowsOnEmployee{stubEntityRepo: base}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-1": {
				ID:         "user-1",
				TenantID:   "tenant-1",
				EmployeeID: "employee-1",
			},
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-1",
		UserID:    "user-1",
	})

	result, err := svc.Session.TrackSession(ctx, types.TrackSessionRequest{
		SessionID: "sess-pgx-no-rows-employee",
	})
	if err != nil {
		t.Fatalf("TrackSession should succeed when Employee Get/Update return pgx.ErrNoRows: %v", err)
	}
	if result.Success != true {
		t.Errorf("expected success=true; got %v", result)
	}
	row := base.data["UserSession"]["sess-pgx-no-rows-employee"]
	if row == nil {
		t.Fatal("session row not created")
	}
	if row["user_id"] == "employee-1" {
		t.Fatal("employee id must not be written when the scoped employee lookup misses")
	}
}

// TestTrackSession_NoEmployeeMapping verifies that TrackSession handles users
// without employee_id mapping gracefully (writes null user_id instead of failing).
func TestTrackSession_NoEmployeeMapping(t *testing.T) {
	repo := newStubEntityRepo()
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-no-employee": {
				ID:         "user-no-employee",
				TenantID:   "tenant-1",
				EmployeeID: "", // User has no employee mapping
			},
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1",
		UserID:   "user-no-employee",
	})

	result, err := svc.Session.TrackSession(ctx, types.TrackSessionRequest{
		SessionID: "sess-no-employee",
	})
	if err != nil {
		t.Fatalf("TrackSession should succeed even without employee mapping: %v", err)
	}
	if result.Success != true {
		t.Errorf("expected success=true; got %v", result)
	}

	row := repo.data["UserSession"]["sess-no-employee"]
	if row == nil {
		t.Fatal("session row not created")
	}
	// Should not set user_id when employee_id is missing (avoids FK violation)
	if _, hasUserID := row["user_id"]; hasUserID && row["user_id"] != nil && row["user_id"] != "" {
		t.Errorf("expected user_id to be null/empty when no employee mapping; got %v", row["user_id"])
	}
	// Verify auth_user_id is still preserved in raw_payload
	rawPayload, ok := row["raw_payload"].(json.RawMessage)
	if !ok {
		t.Fatal("raw_payload not found or wrong type")
	}
	var payload map[string]any
	if err := json.Unmarshal(rawPayload, &payload); err != nil {
		t.Fatalf("failed to unmarshal raw_payload: %v", err)
	}
	if payload["auth_user_id"] != "user-no-employee" {
		t.Errorf("expected auth_user_id=user-no-employee in payload; got %v", payload["auth_user_id"])
	}
}

// TestTrackSession_FallbackResolvesEmployeeByUserID verifies TrackSession can resolve
// user_sessions.user_id from Employee.user_id when users.employee_id is missing.
func TestTrackSession_FallbackResolvesEmployeeByUserID(t *testing.T) {
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"employee-fallback-1": {
			"id":         "employee-fallback-1",
			"user_id":    "user-no-employee",
			"tenant_id":  "tenant-1",
			"company_id": "company-1",
		},
	}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-no-employee": {
				ID:         "user-no-employee",
				TenantID:   "tenant-1",
				EmployeeID: "", // Missing direct mapping on user row
			},
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-1",
		UserID:    "user-no-employee",
	})

	result, err := svc.Session.TrackSession(ctx, types.TrackSessionRequest{
		SessionID: "sess-fallback-employee",
	})
	if err != nil {
		t.Fatalf("TrackSession should succeed with employee fallback: %v", err)
	}
	if result.Success != true {
		t.Errorf("expected success=true; got %v", result)
	}

	row := repo.data["UserSession"]["sess-fallback-employee"]
	if row == nil {
		t.Fatal("session row not created")
	}
	if row["user_id"] != "employee-fallback-1" {
		t.Errorf("expected fallback user_id=employee-fallback-1; got %v", row["user_id"])
	}
	updatedUser, err := userRepo.FindByID(ctx, "user-no-employee")
	if err != nil {
		t.Fatalf("expected user to remain available: %v", err)
	}
	if updatedUser.EmployeeID != "employee-fallback-1" {
		t.Errorf("expected user employee_id to be synchronized; got %q", updatedUser.EmployeeID)
	}
}

func TestTrackSession_RejectsConflictingEmployeeBackLink(t *testing.T) {
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"employee-conflict-1": {
			"id":         "employee-conflict-1",
			"user_id":    "other-user",
			"tenant_id":  "tenant-1",
			"company_id": "company-1",
		},
	}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-track-1": {
				ID:         "user-track-1",
				TenantID:   "tenant-1",
				EmployeeID: "employee-conflict-1",
			},
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-1",
		UserID:    "user-track-1",
	})

	_, err := svc.Session.TrackSession(ctx, types.TrackSessionRequest{
		SessionID: "sess-link-conflict",
	})
	if err == nil {
		t.Fatal("expected track session to fail on conflicting employee linkage")
	}
	if !errors.Is(err, types.ErrEmployeeLinkConflict) {
		t.Fatalf("expected types.ErrEmployeeLinkConflict; got %v", err)
	}
}

// companyScopedHRLookup is a minimal plugincaps.HRLookupPort fake whose
// GetEmployee only succeeds when the requested companyID matches the
// employee's stored company — unlike stubEntityRepo.Get (used elsewhere in
// this file), which ignores scope entirely and cannot exercise cross-company
// rejection.
type companyScopedHRLookup struct {
	employees map[string]map[string]string // employeeID -> {tenant_id, company_id}
}

func (h *companyScopedHRLookup) GetEmployee(_ context.Context, tenantID, companyID, employeeID string) (map[string]any, error) {
	emp, ok := h.employees[employeeID]
	if !ok || emp["tenant_id"] != tenantID {
		return nil, apperr.NotFound("Employee", employeeID)
	}
	// Mirrors the production GetEmployee/entity-store behavior the audit
	// flagged: an empty companyID skips the company comparison entirely
	// instead of meaning "match nothing". That is exactly the fail-open gap
	// employeeExistsInScope's old CompanyID-cleared retry exploited.
	if companyID != "" && emp["company_id"] != companyID {
		return nil, apperr.NotFound("Employee", employeeID)
	}
	return map[string]any{"id": employeeID, "tenant_id": tenantID, "company_id": emp["company_id"]}, nil
}

func (h *companyScopedHRLookup) FindEmployeeByUser(context.Context, string, string, string) (map[string]any, error) {
	return nil, apperr.NotFoundMsg("employee not found")
}

func (h *companyScopedHRLookup) ListEmployees(context.Context, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

// Repair 181: employeeExistsInScope used to retry with CompanyID cleared
// whenever the company-scoped lookup failed, and GetEmployee skips the
// company comparison when that argument is empty — so a requested employee
// id from a *different* company in the same tenant was silently accepted
// and written onto user_sessions.user_id, which has no company check of its
// own. The retry must be gone: a cross-company employee id must not resolve.
func TestTrackSession_RequestedEmployeeIDFromAnotherCompanyIsIgnored(t *testing.T) {
	repo := newStubEntityRepo()
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-cross-co": {
				ID:         "user-cross-co",
				TenantID:   "tenant-1",
				EmployeeID: "",
			},
		},
	}
	deps := testDeps(repo, userRepo, nil)
	deps.Registry.Deregister(plugincaps.CapHRLookup)
	deps.Registry.Register(plugincaps.CapHRLookup, plugincaps.HRLookupPort(&companyScopedHRLookup{employees: map[string]map[string]string{
		"employee-company-b": {"tenant_id": "tenant-1", "company_id": "company-b"},
	}}))
	svc := NewServices(deps, userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-a",
		UserID:    "user-cross-co",
	})

	result, err := svc.Session.TrackSession(ctx, types.TrackSessionRequest{
		SessionID:  "sess-cross-co",
		EmployeeID: "employee-company-b",
	})
	if err != nil {
		t.Fatalf("TrackSession: %v", err)
	}
	if result.Success != true {
		t.Fatalf("expected success=true; got %+v", result)
	}
	row := repo.data["UserSession"]["sess-cross-co"]
	if row == nil {
		t.Fatal("session row not created")
	}
	if row["user_id"] == "employee-company-b" {
		t.Fatal("expected the cross-company employee id to be rejected, not written onto the session")
	}
}

func TestTrackSession_TenantWideContextUsesResolvedCompanyForEmployee(t *testing.T) {
	repo := newStubEntityRepo()
	userRepo := &stubUserRepo{usersByID: map[string]*types.User{
		"user-cross-co": {ID: "user-cross-co", TenantID: "tenant-1"},
	}}
	deps := testDeps(repo, userRepo, nil)
	deps.Registry.Deregister(plugincaps.CapHRLookup)
	deps.Registry.Register(plugincaps.CapHRLookup, plugincaps.HRLookupPort(&companyScopedHRLookup{employees: map[string]map[string]string{
		"employee-company-b": {"tenant_id": "tenant-1", "company_id": "company-b"},
	}}))
	svc := NewServices(deps, userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", UserID: "user-cross-co"})

	_, err := svc.Session.TrackSession(ctx, types.TrackSessionRequest{
		SessionID:  "sess-resolved-company",
		CompanyID:  "company-a",
		EmployeeID: "employee-company-b",
	})
	if err != nil {
		t.Fatalf("TrackSession: %v", err)
	}
	row := repo.data["UserSession"]["sess-resolved-company"]
	if row == nil {
		t.Fatal("session row not created")
	}
	if row["company_id"] != "company-a" {
		t.Fatalf("expected resolved company-a, got %v", row["company_id"])
	}
	if row["user_id"] == "employee-company-b" {
		t.Fatal("cross-company employee was written onto session")
	}
}

func TestUpdateUser_AllowsDifferentDefaultCompanyThanContext(t *testing.T) {
	repo := newStubEntityRepo()
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-scope-1": {
				ID:               "user-scope-1",
				Email:            "scope@example.com",
				TenantID:         "tenant-1",
				DefaultCompanyID: "company-other",
				FullName:         "Before",
			},
		},
		usersByEmail: map[string]*types.User{},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-ctx",
		UserID:    "admin-1",
		Role:      "tenant_admin",
	})

	updated, err := svc.Users.UpdateUser(ctx, "user-scope-1", types.UpdateUserRequest{
		FullName: "After",
	})
	if err != nil {
		t.Fatalf("UpdateUser should succeed when default company differs from context: %v", err)
	}
	if updated.FullName != "After" {
		t.Fatalf("expected full name After, got %q", updated.FullName)
	}
}

// A company manager saves a user who works in the manager's company but whose
// default company is another one: the role is granted where the manager works.
func TestUpdateUser_CompanyCallerGrantsRoleInItsOwnCompany(t *testing.T) {
	repo := newStubEntityRepo()
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-1": {ID: "user-1", Email: "u1@example.com", TenantID: "tenant-1", DefaultCompanyID: "company-other"},
		},
		usersByEmail:       map[string]*types.User{},
		rolesByUserID:      map[string]string{"user-1": "cashier"},
		activeCompanyRoles: map[string][]string{"user-1": {"company-ctx"}},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1", CompanyID: "company-ctx", UserID: "manager-1", Role: "manager",
	})

	if _, err := svc.Users.UpdateUser(ctx, "user-1", types.UpdateUserRequest{Role: "cashier"}); err != nil {
		t.Fatalf("a manager saving a user of its company with a role: %v", err)
	}
	if n := repo.countFieldValue("UserRole", "company_id", "company-ctx"); n != 1 {
		t.Fatalf("roles granted in the manager's company = %d, want 1", n)
	}
	if n := repo.countFieldValue("UserRole", "company_id", "company-other"); n != 0 {
		t.Fatalf("roles granted in the user's default company = %d, want 0", n)
	}

	// A tenant administrator still grants in the user's default company.
	admin := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1", CompanyID: "company-ctx", UserID: "admin-1", Role: "tenant_admin",
	})
	if _, err := svc.Users.UpdateUser(admin, "user-1", types.UpdateUserRequest{Role: "cashier"}); err != nil {
		t.Fatalf("a tenant admin saving the same user: %v", err)
	}
	if n := repo.countFieldValue("UserRole", "company_id", "company-other"); n != 1 {
		t.Fatalf("roles granted in the user's default company by a tenant admin = %d, want 1", n)
	}
}

// The employee editor re-sends the role the user already holds on every save.
// That is not an assignment: a manager may still save a peer manager's phone.
func TestUpdateUser_ResendingTheHeldRoleIsNotAnAssignment(t *testing.T) {
	repo := newStubEntityRepo()
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"peer-1": {ID: "peer-1", Email: "peer@example.com", TenantID: "tenant-1", DefaultCompanyID: "company-ctx"},
		},
		usersByEmail:       map[string]*types.User{},
		rolesByUserID:      map[string]string{"peer-1": "manager"},
		companyRoleTypes:   map[string]string{"company-ctx": "manager"},
		activeCompanyRoles: map[string][]string{"peer-1": {"company-ctx"}},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1", CompanyID: "company-ctx", UserID: "manager-1", Role: "manager",
	})

	updated, err := svc.Users.UpdateUser(ctx, "peer-1", types.UpdateUserRequest{
		Role: "manager", RoleType: "manager", Mobile: "0100200300",
	})
	if err != nil {
		t.Fatalf("saving a peer's phone with the role they hold: %v", err)
	}
	if updated.Mobile != "0100200300" {
		t.Fatalf("mobile = %q, want the saved one", updated.Mobile)
	}
	if n := repo.countFieldValue("UserRole", "member_id", "peer-1"); n != 0 {
		t.Fatalf("role rows written for an unchanged role = %d, want 0", n)
	}

	// Another role is still an assignment, and a manager cannot make a peer an admin.
	if _, err := svc.Users.UpdateUser(ctx, "peer-1", types.UpdateUserRequest{Role: "company_admin"}); !apperr.IsForbidden(err) {
		t.Fatalf("raising a peer to company_admin: err = %v, want forbidden", err)
	}
}

func TestUpdateUser_SyncsEmployeeUserLink(t *testing.T) {
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"emp-sync-1": {
			"id":      "emp-sync-1",
			"user_id": "",
		},
	}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-sync-1": {
				ID:         "user-sync-1",
				Email:      "sync@example.com",
				TenantID:   "tenant-1",
				EmployeeID: "",
			},
		},
		usersByEmail: map[string]*types.User{},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	// Provide tenant context matching the user's tenant_id (required by bug-5 fix).
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1"})
	_, err := svc.Users.UpdateUser(ctx, "user-sync-1", types.UpdateUserRequest{
		EmployeeID: stringPtr("emp-sync-1"),
	})
	if err != nil {
		t.Fatalf("UpdateUser should succeed: %v", err)
	}
	emp := repo.data["Employee"]["emp-sync-1"]
	if emp == nil {
		t.Fatal("expected employee row to exist")
	}
	if emp["user_id"] != "user-sync-1" {
		t.Errorf("expected employee.user_id=user-sync-1; got %v", emp["user_id"])
	}
}

func TestUpdateUser_RejectsEmployeeLinkedToAnotherUser(t *testing.T) {
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"emp-conflict-1": {
			"id":      "emp-conflict-1",
			"user_id": "other-user",
		},
	}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-sync-2": {
				ID:         "user-sync-2",
				Email:      "sync2@example.com",
				TenantID:   "tenant-1",
				EmployeeID: "",
			},
		},
		usersByEmail: map[string]*types.User{},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	// Provide tenant context matching the user's tenant_id (required by bug-5 fix).
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1"})
	_, err := svc.Users.UpdateUser(ctx, "user-sync-2", types.UpdateUserRequest{
		EmployeeID: stringPtr("emp-conflict-1"),
	})
	if err == nil {
		t.Fatal("expected employee link conflict error")
	}
	if !errors.Is(err, types.ErrEmployeeLinkConflict) {
		t.Fatalf("expected types.ErrEmployeeLinkConflict; got %v", err)
	}
}

func stringPtr(v string) *string { return &v }

// Relinking a login moves it: the previous employee no longer names the user,
// and the newly linked employee keeps HR's data (nothing is copied onto it).
func TestUpdateUser_RelinkAndUnlinkEmployee(t *testing.T) {
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"emp-old": {"id": "emp-old", "user_id": "user-link-1", "full_name": "Old Person"},
		"emp-new": {"id": "emp-new", "user_id": "", "full_name": "HR Name", "job_title": "Baker"},
	}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-link-1": {
				ID: "user-link-1", Email: "link@example.com", TenantID: "tenant-1",
				EmployeeID: "emp-old", FullName: "Account Name", Position: "Stale",
			},
		},
		usersByEmail: map[string]*types.User{},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1"})

	if _, err := svc.Users.UpdateUser(ctx, "user-link-1", types.UpdateUserRequest{EmployeeID: stringPtr("emp-new")}); err != nil {
		t.Fatalf("relink: %v", err)
	}
	if got := repo.data["Employee"]["emp-old"]["user_id"]; got != nil {
		t.Errorf("previous employee still linked: user_id=%v", got)
	}
	emp := repo.data["Employee"]["emp-new"]
	if emp["user_id"] != "user-link-1" {
		t.Errorf("new employee user_id=%v", emp["user_id"])
	}
	if emp["full_name"] != "HR Name" || emp["job_title"] != "Baker" {
		t.Errorf("linking overwrote HR data: %v / %v", emp["full_name"], emp["job_title"])
	}

	if _, err := svc.Users.UpdateUser(ctx, "user-link-1", types.UpdateUserRequest{EmployeeID: stringPtr("")}); err != nil {
		t.Fatalf("unlink: %v", err)
	}
	if got := repo.data["Employee"]["emp-new"]["user_id"]; got != nil {
		t.Errorf("unlinked employee still linked: user_id=%v", got)
	}
	if got := userRepo.usersByID["user-link-1"].EmployeeID; got != "" {
		t.Errorf("user still names employee %q", got)
	}
}

// A save carries only the account fields it changed onto the employee.
func TestUpdateUser_ProfileSyncOnlyChangedFields(t *testing.T) {
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"emp-p": {"id": "emp-p", "user_id": "user-p", "full_name": "Same Name", "job_title": "Manager (HR)"},
	}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-p": {ID: "user-p", Email: "p@example.com", TenantID: "tenant-1", EmployeeID: "emp-p", FullName: "Same Name", Position: "Clerk (stale)"},
		},
		usersByEmail: map[string]*types.User{},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1"})

	if _, err := svc.Users.UpdateUser(ctx, "user-p", types.UpdateUserRequest{FullName: "Same Name", Position: "Clerk (stale)", Mobile: "+201000"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	emp := repo.data["Employee"]["emp-p"]
	if emp["job_title"] != "Manager (HR)" {
		t.Errorf("unchanged position overwrote the employee's job title: %v", emp["job_title"])
	}
	if emp["mobile"] != "+201000" {
		t.Errorf("changed mobile not carried: %v", emp["mobile"])
	}
}

// Deleting the account keeps the employee record as it was: employment is
// HR's, and HR accepts no "deleted" employment status.
func TestDeleteUser_KeepsEmployeeRecord(t *testing.T) {
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"emp-del-1": {
			"id":                "emp-del-1",
			"employment_status": "active",
			"user_id":           "user-del-1",
		},
	}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-del-1": {
				ID:         "user-del-1",
				Email:      "del@example.com",
				EmployeeID: "emp-del-1",
				Status:     "active",
			},
		},
		usersByEmail: map[string]*types.User{},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	if err := svc.Users.DeleteUser(context.Background(), "user-del-1"); err != nil {
		t.Fatalf("DeleteUser should succeed: %v", err)
	}
	emp := repo.data["Employee"]["emp-del-1"]
	if emp == nil {
		t.Fatal("expected employee row to exist")
	}
	if emp["employment_status"] != "active" {
		t.Fatalf("expected employee employment_status to stay active; got %v", emp["employment_status"])
	}
	if _, ok := userRepo.usersByID["user-del-1"]; ok {
		t.Fatal("expected the account to be deleted, not marked deleted")
	}
}

func TestDeleteUser_RefusesSelfAndLastAdmin(t *testing.T) {
	newRepo := func() *stubUserRepo {
		return &stubUserRepo{
			usersByID: map[string]*types.User{
				"admin-1": {ID: "admin-1", TenantID: "tenant-1", Email: "a1@example.com", Status: "active"},
				"admin-2": {ID: "admin-2", TenantID: "tenant-1", Email: "a2@example.com", Status: "active"},
			},
			usersByEmail:  map[string]*types.User{},
			rolesByUserID: map[string]string{"admin-1": "company_admin"},
		}
	}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", UserID: "admin-1", Role: "tenant_admin"})

	userRepo := newRepo()
	svc := NewServices(testDeps(newStubEntityRepo(), userRepo, nil), userRepo)
	if err := svc.Users.DeleteUser(ctx, "admin-1"); !apperr.IsBadRequest(err) {
		t.Fatalf("deleting your own account must be refused, got %v", err)
	}

	// admin-2 is the only admin left: their delete is refused.
	userRepo = newRepo()
	userRepo.rolesByUserID = map[string]string{"admin-2": "company_admin"}
	svc = NewServices(testDeps(newStubEntityRepo(), userRepo, nil), userRepo)
	if err := svc.Users.DeleteUser(ctx, "admin-2"); !apperr.IsConflict(err) {
		t.Fatalf("deleting the last admin must be refused, got %v", err)
	}
	if _, ok := userRepo.usersByID["admin-2"]; !ok {
		t.Fatal("the last admin must not be deleted")
	}

	// With another admin left the delete goes through.
	userRepo.rolesByUserID["admin-1"] = "tenant_admin"
	if err := svc.Users.DeleteUser(ctx, "admin-2"); err != nil {
		t.Fatalf("delete with another admin left: %v", err)
	}
}

// TestTrackSession_UserNotFound verifies that TrackSession handles missing users
// gracefully (writes null user_id instead of failing with FK violation).
func TestTrackSession_UserNotFound(t *testing.T) {
	repo := newStubEntityRepo()
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{}, // User not found
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1",
		UserID:   "user-not-found",
	})

	result, err := svc.Session.TrackSession(ctx, types.TrackSessionRequest{
		SessionID: "sess-user-not-found",
	})
	if err != nil {
		t.Fatalf("TrackSession should succeed even when user not found: %v", err)
	}
	if result.Success != true {
		t.Errorf("expected success=true; got %v", result.Success)
	}

	row := repo.data["UserSession"]["sess-user-not-found"]
	if row == nil {
		t.Fatal("session row not created")
	}
	// Should not set user_id when user not found (avoids FK violation)
	if _, hasUserID := row["user_id"]; hasUserID && row["user_id"] != nil && row["user_id"] != "" {
		t.Errorf("expected user_id to be null/empty when user not found; got %v", row["user_id"])
	}
	// Verify auth_user_id is still preserved in raw_payload
	rawPayload, ok := row["raw_payload"].(json.RawMessage)
	if !ok {
		t.Fatal("raw_payload not found or wrong type")
	}
	var payload map[string]any
	if err := json.Unmarshal(rawPayload, &payload); err != nil {
		t.Fatalf("failed to unmarshal raw_payload: %v", err)
	}
	if payload["auth_user_id"] != "user-not-found" {
		t.Errorf("expected auth_user_id=user-not-found in payload; got %v", payload["auth_user_id"])
	}
}

// TestTrackSession_RequestUserIDOverride verifies that request user_id override
// is properly resolved to employee_id.
func TestTrackSession_RequestUserIDOverrideRejectedWithoutScopePermission(t *testing.T) {
	repo := newStubEntityRepo()
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-override": {
				ID:         "user-override",
				TenantID:   "tenant-1",
				EmployeeID: "employee-override",
			},
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1",
		UserID:   "user-context", // Context user (ignored when request provides user_id)
	})

	result, err := svc.Session.TrackSession(ctx, types.TrackSessionRequest{
		SessionID: "sess-override",
		UserID:    "user-override", // Request override
	})
	if err == nil {
		t.Fatalf("TrackSession should reject unauthorized override; got result: %+v", result)
	}
}

// A suspended workspace's session cannot be renewed: the refresh is refused
// with the workspace error and works again once the workspace is reactivated
// only through a new sign-in.
func TestRefreshWithToken_SuspendedWorkspaceIsRefused(t *testing.T) {
	ctx := context.Background()
	user := &types.User{ID: "user-1", TenantID: "tenant-1", Email: "u@example.com", Status: "active"}
	userRepo := &stubUserRepo{
		tenantLifecycle: "suspended",
		usersByID:       map[string]*types.User{"user-1": user},
		usersByEmail:    map[string]*types.User{"u@example.com": user},
		rolesByUserID:   map[string]string{"user-1": "manager"},
	}
	refreshStore := newStubRefreshStore(map[string]platformauth.RefreshTokenRecord{
		"rt-1": {FamilyID: "fam-1", UserID: "user-1", TenantID: "tenant-1"},
	})
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(newStubEntityRepo(), userRepo, jwtMgr), userRepo, WithRefreshStore(refreshStore))

	res, err := svc.Session.RefreshWithToken(ctx, "rt-1", "tenant-1")
	if !errors.Is(err, types.ErrWorkspaceSuspended) {
		t.Fatalf("refresh in a suspended workspace: want ErrWorkspaceSuspended, got res=%v err=%v", res, err)
	}
}

func TestRefreshWithToken_FirstUseSucceedsAndReuseFails(t *testing.T) {
	ctx := context.Background()
	hash, _ := bcrypt.GenerateFromPassword([]byte("pass123"), bcrypt.DefaultCost)
	user := &types.User{
		ID:           "user-1",
		TenantID:     "tenant-1",
		Email:        "u@example.com",
		PasswordHash: string(hash),
		Status:       "active",
	}
	userRepo := &stubUserRepo{
		usersByID:     map[string]*types.User{"user-1": user},
		usersByEmail:  map[string]*types.User{"u@example.com": user},
		rolesByUserID: map[string]string{"user-1": "manager"},
	}
	refreshStore := newStubRefreshStore(map[string]platformauth.RefreshTokenRecord{
		"rt-1": {FamilyID: "fam-1", UserID: "user-1", TenantID: "tenant-1"},
	})
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(newStubEntityRepo(), userRepo, jwtMgr), userRepo, WithRefreshStore(refreshStore))

	res, err := svc.Session.RefreshWithToken(ctx, "rt-1", "tenant-1")
	if err != nil {
		t.Fatalf("first refresh should succeed: %v", err)
	}
	if res.RefreshToken == "" {
		t.Fatal("expected rotated refresh token")
	}

	// Age the token's use past the duplicate-refresh grace window.
	refreshStore.usedAge = 31 * time.Second

	_, err = svc.Session.RefreshWithToken(ctx, "rt-1", "tenant-1")
	if !errors.Is(err, types.ErrRefreshReuse) {
		t.Fatalf("expected types.ErrRefreshReuse on reused token; got %v", err)
	}
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("expected AppError on reused token; got %T", err)
	}
	if appErr.Status != http.StatusUnauthorized || appErr.ErrorCode != apperr.ErrCodeTokenExpired {
		t.Fatalf("status/error_code=%d/%d, want %d/%d", appErr.Status, appErr.ErrorCode, http.StatusUnauthorized, apperr.ErrCodeTokenExpired)
	}
	if len(refreshStore.revokedFamilies) != 1 || refreshStore.revokedFamilies[0] != "fam-1" {
		t.Fatalf("expected family revocation on reuse, got: %+v", refreshStore.revokedFamilies)
	}
}

func TestRefreshWithToken_ReturnsStaticRedirectForResolvedSurface(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name             string
		role             string
		tenantID         string
		expectedTenantID string
		wantRedirect     string
		wantSurface      string
	}{
		{name: "tenant", role: "manager", tenantID: "tenant-1", expectedTenantID: "tenant-1", wantRedirect: "/companies", wantSurface: "tenant"},
		{name: "pos", role: "cashier", tenantID: "tenant-1", expectedTenantID: "tenant-1", wantRedirect: "/pos", wantSurface: "pos"},
		{name: "platform", role: "platform_admin", tenantID: "", expectedTenantID: "", wantRedirect: "/support/platformadminpanel", wantSurface: "platform"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			userID := "user-" + tc.name
			user := &types.User{
				ID:       userID,
				TenantID: tc.tenantID,
				Email:    tc.name + "@example.com",
				Status:   "active",
				RoleType: tc.role,
			}
			userRepo := &stubUserRepo{
				usersByID:     map[string]*types.User{userID: user},
				rolesByUserID: map[string]string{userID: tc.role},
			}
			refreshStore := newStubRefreshStore(map[string]platformauth.RefreshTokenRecord{
				"rt-" + tc.name: {FamilyID: "fam-" + tc.name, UserID: userID, TenantID: tc.tenantID},
			})
			jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
			svc := NewServices(testDeps(newStubEntityRepo(), userRepo, jwtMgr), userRepo, WithRefreshStore(refreshStore))

			res, err := svc.Session.RefreshWithToken(ctx, "rt-"+tc.name, tc.expectedTenantID)
			if err != nil {
				t.Fatalf("refresh should succeed: %v", err)
			}
			if res.RedirectTo != tc.wantRedirect || res.Surface != tc.wantSurface {
				t.Fatalf("redirect=%q surface=%q want %q/%q", res.RedirectTo, res.Surface, tc.wantRedirect, tc.wantSurface)
			}
		})
	}
}

func waitForAsyncLogout(t *testing.T, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if done() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timed out waiting for async logout workers")
}

// Logging out ends only the sign-in the request comes from: the user's other
// devices keep their refresh tokens and their tracked session.
func TestLogout_EndsOnlyTheCurrentSession(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", UserID: "user-1"})
	repo := newStubEntityRepo()
	repo.data["UserSession"] = map[string]map[string]any{
		"sess-fam-1": {"id": "sess-fam-1", "user_id": "employee-1", "status": "active"},
		"sess-fam-2": {"id": "sess-fam-2", "user_id": "employee-1", "status": "active"},
	}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-1": {ID: "user-1", EmployeeID: "employee-1"},
		},
	}
	refresh := newStubRefreshStore(nil)
	for _, fam := range []string{"fam-1", "fam-2"} {
		if err := refresh.Store(ctx, "token-"+fam, platformauth.RefreshTokenRecord{
			FamilyID: fam, UserID: "user-1", TenantID: "tenant-1", FamilyStartedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour),
		}); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo, WithRefreshStore(refresh))
	if err := svc.Session.Logout(ctx, "user-1", "fam-1", ""); err != nil {
		t.Fatalf("logout failed: %v", err)
	}
	if got := repo.rowField("UserSession", "sess-fam-1", "status"); got != "logged_out" {
		t.Fatalf("current session status = %v, want logged_out", got)
	}
	if got := repo.rowField("UserSession", "sess-fam-2", "status"); got != "active" {
		t.Fatalf("other session status = %v, want active", got)
	}
	if active, _ := refresh.FamilyActive(ctx, "fam-1"); active {
		t.Fatal("the current sign-in can still refresh")
	}
	if active, _ := refresh.FamilyActive(ctx, "fam-2"); !active {
		t.Fatal("logout ended the user's other sign-in")
	}
	if len(refresh.revokedUsers) != 0 {
		t.Fatalf("logout revoked every session of the user: %v", refresh.revokedUsers)
	}

	// A token from before sessions were tracked names its sign-in by the
	// refresh cookie.
	if err := svc.Session.Logout(ctx, "user-1", "", "token-fam-2"); err != nil {
		t.Fatalf("logout by refresh token failed: %v", err)
	}
	if active, _ := refresh.FamilyActive(ctx, "fam-2"); active {
		t.Fatal("logout by refresh cookie left the sign-in active")
	}
}

func TestTrackSession_HeartbeatThrottlingSkipsRapidWrites(t *testing.T) {
	base := newStubEntityRepo()
	repo := &countingEntityRepo{stubEntityRepo: base}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-1": {
				ID:         "user-1",
				TenantID:   "tenant-1",
				Email:      "u@example.com",
				EmployeeID: "emp-1",
			},
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-1",
		UserID:    "user-1",
		Role:      "manager",
	})
	req := types.TrackSessionRequest{
		SessionID: "sess-throttle",
		Action:    "heartbeat",
	}
	if _, err := svc.Session.TrackSession(ctx, req); err != nil {
		t.Fatalf("first TrackSession failed: %v", err)
	}
	writesAfterFirst := repo.updateCallsByEntity["UserSession"] + repo.createCallsByEntity["UserSession"]

	if _, err := svc.Session.TrackSession(ctx, req); err != nil {
		t.Fatalf("second TrackSession failed: %v", err)
	}
	writesAfterSecond := repo.updateCallsByEntity["UserSession"] + repo.createCallsByEntity["UserSession"]
	if writesAfterSecond != writesAfterFirst {
		t.Fatalf(
			"expected second heartbeat to be throttled (no extra writes), before=%d after=%d",
			writesAfterFirst,
			writesAfterSecond,
		)
	}
}

func TestChangePassword_RevokesRefreshFamilies(t *testing.T) {
	ctx := context.Background()
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct"), bcrypt.DefaultCost)
	user := &types.User{ID: "u1", PasswordHash: string(hash)}
	userRepo := &stubUserRepo{usersByID: map[string]*types.User{"u1": user}}
	refreshStore := newStubRefreshStore(nil)
	svc := NewServices(testDeps(newStubEntityRepo(), userRepo, nil), userRepo, WithRefreshStore(refreshStore), WithAuthTokenStore(newMemoryAuthTokenStore()))

	if err := svc.Credentials.ChangePassword(ctx, "u1", "correct", "NewPass1234!"); err != nil {
		t.Fatalf("change password failed: %v", err)
	}
	if len(refreshStore.revokedUsers) != 1 || refreshStore.revokedUsers[0] != "u1" {
		t.Fatalf("expected refresh revoke for u1, got %+v", refreshStore.revokedUsers)
	}
}

func TestResetUserPassword_ConsumesTokenAndPreventsReplay(t *testing.T) {
	ctx := context.Background()
	token := "reset-token"
	tokens := newMemoryAuthTokenStore()
	tokens.seed(credentials.TokenPasswordReset, "u1", "", token, time.Now().Add(time.Hour))
	hash, _ := bcrypt.GenerateFromPassword([]byte("oldpass"), bcrypt.DefaultCost)
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"u1": {ID: "u1", PasswordHash: string(hash)},
		},
	}
	refreshStore := newStubRefreshStore(nil)
	svc := NewServices(testDeps(newStubEntityRepo(), userRepo, nil), userRepo, WithRefreshStore(refreshStore), WithAuthTokenStore(tokens))

	if err := svc.Credentials.ResetUserPassword(ctx, token, "NewPass1234!"); err != nil {
		t.Fatalf("first reset should succeed: %v", err)
	}
	if len(refreshStore.revokedUsers) != 1 || refreshStore.revokedUsers[0] != "u1" {
		t.Fatalf("expected refresh revoke for u1, got %+v", refreshStore.revokedUsers)
	}

	err := svc.Credentials.ResetUserPassword(ctx, token, "AnotherPass123!")
	if err == nil {
		t.Fatal("expected replay reset to fail after token consumption")
	}
}

func TestChangePassword_InvalidatesExistingRefreshTokens(t *testing.T) {
	ctx := context.Background()
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct"), bcrypt.DefaultCost)
	user := &types.User{
		ID:           "u1",
		TenantID:     "tenant-1",
		Email:        "u1@example.com",
		PasswordHash: string(hash),
	}
	userRepo := &stubUserRepo{
		usersByID:     map[string]*types.User{"u1": user},
		usersByEmail:  map[string]*types.User{"u1@example.com": user},
		rolesByUserID: map[string]string{"u1": "manager"},
	}
	refreshStore := newStubRefreshStore(map[string]platformauth.RefreshTokenRecord{
		"rt-stale": {FamilyID: "fam-stale", UserID: "u1", TenantID: "tenant-1"},
	})
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0)
	svc := NewServices(testDeps(newStubEntityRepo(), userRepo, jwtMgr), userRepo, WithRefreshStore(refreshStore), WithAuthTokenStore(newMemoryAuthTokenStore()))

	if err := svc.Credentials.ChangePassword(ctx, "u1", "correct", "NewPass1234!"); err != nil {
		t.Fatalf("change password failed: %v", err)
	}
	if _, err := svc.Session.RefreshWithToken(ctx, "rt-stale", "tenant-1"); err == nil {
		t.Fatal("expected stale refresh token to be invalid after password change")
	}
}

func TestTrackSession_CrossTenantOverrideRejected(t *testing.T) {
	repo := newStubEntityRepo()
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-foreign": {
				ID:         "user-foreign",
				TenantID:   "tenant-foreign",
				EmployeeID: "emp-foreign",
			},
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-local",
		UserID:   "admin-user",
		Role:     "tenant_admin",
	})
	_, err := svc.Session.TrackSession(ctx, types.TrackSessionRequest{
		SessionID: "sess-cross-tenant",
		UserID:    "user-foreign",
	})
	if err == nil {
		t.Fatal("expected cross-tenant session override to be rejected")
	}
}

func TestGetUserCompanies_UsesBatchedCompanyLookup(t *testing.T) {
	repo := newStubEntityRepo()
	repo.data["Company"] = map[string]map[string]any{
		"c-1": {"id": "c-1", "name": "One", "code": "ONE", "tenant_id": "t-1", "archived": false, "is_active": true},
		"c-2": {"id": "c-2", "name": "Two", "tenant_id": "t-1", "archived": false, "is_active": true},
	}
	userRepo := &stubUserRepoWithCompanyAccess{
		access: []types.UserCompanyAccess{
			{UserID: "u-1", CompanyID: "c-1"},
			{UserID: "u-1", CompanyID: "c-2"},
			{UserID: "u-1", CompanyID: "c-1"},
		},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		UserID:   "u-1",
		TenantID: "t-1",
		Role:     "viewer",
	})

	companies, err := svc.Users.GetUserCompanies(ctx, "u-1")
	if err != nil {
		t.Fatalf("GetUserCompanies failed: %v", err)
	}
	if repo.lastListEntity != "Company" {
		t.Fatalf("expected batched Company list query, got %q", repo.lastListEntity)
	}
	if len(companies) != 2 {
		t.Fatalf("expected 2 companies, got %d", len(companies))
	}
	if companies[0].CompanyID != "c-1" || companies[1].CompanyID != "c-2" {
		t.Fatalf(
			"expected access-order company IDs [c-1 c-2], got [%v %v]",
			companies[0].CompanyID,
			companies[1].CompanyID,
		)
	}
	if companies[0].Code != "ONE" {
		t.Fatalf("expected stored company code ONE, got %q", companies[0].Code)
	}
	if !companies[0].IsActive {
		t.Fatalf("expected company c-1 to be active")
	}
	if companies[1].Code != "TWO" {
		t.Fatalf("expected derived company code TWO, got %q", companies[1].Code)
	}
	idFilter, ok := repo.lastListFilters["id"].(map[string]any)
	if !ok {
		t.Fatalf("expected id $in filter, got %#v", repo.lastListFilters["id"])
	}
	inVals, ok := idFilter["$in"].([]any)
	if !ok || len(inVals) != 2 {
		t.Fatalf("expected 2 ids in $in filter, got %#v", idFilter["$in"])
	}
}

// dummyLockout implements LoginLockout for testing
type dummyLockout struct{}

func (dummyLockout) Check(context.Context, string) error      { return nil }
func (dummyLockout) FailureCount(context.Context, string) int { return 7 }
func (dummyLockout) RecordFailure(context.Context, string)    {}
func (dummyLockout) RecordSuccess(context.Context, string)    {}

func TestNewServices_WithOptions(t *testing.T) {

	repo := newStubEntityRepo()
	userRepo := &stubUserRepo{}
	jwtMgr := platformauth.NewJWTManager("test", 0)

	lockout := &dummyLockout{}
	deps := testDeps(repo, userRepo, jwtMgr)
	deps.Config.TrackSessionMinUpdateSec = 10

	deps.Config.AppBaseURL = "https://example.com"
	svc := NewServices(
		deps,
		userRepo,
		WithLockout(lockout),
	)

	if got := svc.Session.LoginFailureCount(context.Background(), "a@example.com"); got != 7 {
		t.Errorf("expected the lockout option to reach the session service, got failure count %d", got)
	}
}

func (m *workspaceStubSystemRepo) GetCompany(ctx context.Context, tenantID, companyID string) (map[string]any, error) {
	return map[string]any{
		"id":        companyID,
		"tenant_id": tenantID,
	}, nil
}

func (m *workspaceStubSystemRepo) GetTenant(ctx context.Context, tenantID string) (map[string]any, error) {
	return map[string]any{
		"id": tenantID,
	}, nil
}

// The employee editor's "No POS Access" sends an empty pos_role. It used to be
// ignored on update (the employee kept signing in at the till) and replaced by
// the system role on create.
func TestUserSave_EmptyPOSRoleRemovesTillAccess(t *testing.T) {
	repo := newStubEntityRepo()
	repo.data["Employee"] = map[string]map[string]any{
		"emp-1": {"id": "emp-1", "user_id": "user-1", "pos_role": "cashier"},
		"emp-2": {"id": "emp-2", "user_id": "user-2", "pos_role": "cashier"},
	}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-1": {ID: "user-1", Email: "u1@example.com", TenantID: "tenant-1", EmployeeID: "emp-1"},
			"user-2": {ID: "user-2", Email: "u2@example.com", TenantID: "tenant-1", EmployeeID: "emp-2"},
		},
		usersByEmail: map[string]*types.User{},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1", CompanyID: "company-1", UserID: "admin-1", Role: "tenant_admin",
	})
	none, supervisor := "", "supervisor"

	if _, err := svc.Users.UpdateUser(ctx, "user-1", types.UpdateUserRequest{PosRole: &none}); err != nil {
		t.Fatalf("saving No POS Access: %v", err)
	}
	if got := conv.AsString(repo.data["Employee"]["emp-1"]["pos_role"]); got != "" {
		t.Fatalf("pos_role after No POS Access = %q, want none", got)
	}
	// A save that does not send pos_role leaves it alone; one that names a role sets it.
	if _, err := svc.Users.UpdateUser(ctx, "user-2", types.UpdateUserRequest{FullName: "Renamed"}); err != nil {
		t.Fatal(err)
	}
	if got := conv.AsString(repo.data["Employee"]["emp-2"]["pos_role"]); got != "cashier" {
		t.Fatalf("pos_role after a save without it = %q, want cashier", got)
	}
	if _, err := svc.Users.UpdateUser(ctx, "user-2", types.UpdateUserRequest{PosRole: &supervisor}); err != nil {
		t.Fatal(err)
	}
	if got := conv.AsString(repo.data["Employee"]["emp-2"]["pos_role"]); got != "supervisor" {
		t.Fatalf("pos_role = %q, want supervisor", got)
	}
}

// "No Access" is sent as the role "none". It names no role: a user without a
// role is saved as before (it used to answer 403 "cannot assign role" on every
// save), and for a user who holds a role the save says what removes it.
func TestUpdateUser_NoAccessRoleChoice(t *testing.T) {
	repo := newStubEntityRepo()
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-none": {ID: "user-none", Email: "n@example.com", TenantID: "tenant-1", DefaultCompanyID: "company-1"},
			"user-role": {ID: "user-role", Email: "r@example.com", TenantID: "tenant-1", DefaultCompanyID: "company-1"},
		},
		usersByEmail:  map[string]*types.User{},
		rolesByUserID: map[string]string{"user-role": "cashier"},
	}
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1", CompanyID: "company-1", UserID: "admin-1", Role: "tenant_admin",
	})

	updated, err := svc.Users.UpdateUser(ctx, "user-none", types.UpdateUserRequest{FullName: "Saved", Role: "none", RoleType: "none"})
	if err != nil || updated.FullName != "Saved" {
		t.Fatalf("saving a user without a role under No Access: %v", err)
	}
	if n := repo.countFieldValue("UserRole", "role_type", "none"); n != 0 {
		t.Fatalf("a role named none was granted %d times", n)
	}
	_, err = svc.Users.UpdateUser(ctx, "user-role", types.UpdateUserRequest{FullName: "Saved", Role: "none", RoleType: "none"})
	if apperr.HTTPStatus(err) != http.StatusUnprocessableEntity || !strings.Contains(err.Error(), "cashier") {
		t.Fatalf("No Access for a user holding a role: %v, want 422 naming the role", err)
	}
}

func (s *stubUserRepo) GetTenantLifecycle(context.Context, string) (string, error) {
	return s.tenantLifecycle, nil
}
