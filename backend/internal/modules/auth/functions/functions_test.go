package functions

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/access"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestAuthFunctions_GetUsers(t *testing.T) {
	registry := functions.NewRegistry()
	svc := &stubAuthServiceForFunctions{users: []types.UserRecord{{ID: "u1", Email: "a@b.com"}}}
	RegisterFunctions(registry, stubDeps(svc))

	payload := json.RawMessage(`{}`)
	if !registry.Has("getUsers") {
		t.Fatal("getUsers not registered")
	}
	result, err := registry.Dispatch(context.Background(), "getUsers", payload)
	if err != nil {
		t.Fatalf("getUsers: %v", err)
	}
	m, ok := result.(map[string]any)
	if !ok {
		t.Fatalf("expected map; got %T", result)
	}
	switch v := m["total"].(type) {
	case int:
		if v != 1 {
			t.Errorf("total: got %v", v)
		}
	case int64:
		if v != 1 {
			t.Errorf("total: got %v", v)
		}
	case float64:
		if v != 1 {
			t.Errorf("total: got %v", v)
		}
	default:
		t.Errorf("total: unexpected type %T %v", m["total"], m["total"])
	}
	items, ok := m["items"].([]types.UserRecord)
	if !ok {
		t.Errorf("items: unexpected type %T", m["items"])
	} else if len(items) != 1 || items[0].Email != "a@b.com" {
		t.Errorf("items: got %v", items)
	}
}

func TestAuthFunctions_ListCompanyUserSessions(t *testing.T) {
	registry := functions.NewRegistry()
	svc := &stubAuthServiceForFunctions{}
	RegisterFunctions(registry, stubDeps(svc))

	const name = "listCompanyUserSessions"
	permission, ok := registry.GetPermission(name)
	if !ok || permission.Resource != "usersession" || permission.Action != "view" {
		t.Fatalf("session directory permission: %+v", permission)
	}
	if !registry.IsReadOnly(name) {
		t.Fatal("session directory must be read-only")
	}
	payload := json.RawMessage(`{"page":3,"size":20,"status":"expired","search":"Edge"}`)
	if _, err := registry.Dispatch(context.Background(), name, payload); err != nil {
		t.Fatal(err)
	}
	want := types.SessionDirectoryRequest{Page: 3, Size: 20, Status: "expired", Search: "Edge"}
	if svc.lastSessionDirectoryReq != want {
		t.Fatalf("got request %+v, want %+v", svc.lastSessionDirectoryReq, want)
	}
}

func TestAuthFunctions_ListRoleAssignments(t *testing.T) {
	registry := functions.NewRegistry()
	RegisterFunctions(registry, stubDeps(&stubAuthServiceForFunctions{}))
	const name = "listRoleAssignments"
	permission, ok := registry.GetPermission(name)
	if !ok || permission.Resource != "accesscontrol" || permission.Action != "manage" {
		t.Fatalf("role directory permission: %+v", permission)
	}
	if !registry.IsReadOnly(name) {
		t.Fatal("role directory must be read-only")
	}
}

func TestAuthFunctions_GetPlatformUsers(t *testing.T) {
	registry := functions.NewRegistry()
	svc := &stubAuthServiceForFunctions{users: []types.UserRecord{{ID: "u1", Email: "a@b.com"}}}
	RegisterFunctions(registry, stubDeps(svc))

	payload := json.RawMessage(`{}`)
	if !registry.Has("getPlatformUsers") {
		t.Fatal("getPlatformUsers not registered")
	}
	result, err := registry.Dispatch(context.Background(), "getPlatformUsers", payload)
	if err != nil {
		t.Fatalf("getPlatformUsers: %v", err)
	}
	m, ok := result.(map[string]any)
	if !ok {
		t.Fatalf("expected map; got %T", result)
	}
	items, ok := m["items"].([]types.UserRecord)
	if !ok {
		t.Errorf("items: unexpected type %T", m["items"])
	} else if len(items) != 1 || items[0].Email != "a@b.com" {
		t.Errorf("items: got %v", items)
	}
}

func TestAuthFunctions_ValidatePermission(t *testing.T) {
	registry := functions.NewRegistry()
	svc := &stubAuthServiceForFunctions{}
	RegisterFunctions(registry, stubDeps(svc))

	payload := json.RawMessage(`{"resource":"product","action":"view"}`)
	if !registry.Has("validatePermission") {
		t.Fatal("validatePermission not registered")
	}
	result, err := registry.Dispatch(context.Background(), "validatePermission", payload)
	if err != nil {
		t.Fatalf("validatePermission: %v", err)
	}
	m, ok := result.(types.AuthActionResponse)
	if !ok {
		t.Fatalf("expected types.AuthActionResponse; got %T", result)
	}
	if m.Data["allowed"] != true {
		t.Errorf("allowed: got %v", m.Data["allowed"])
	}
}

func TestAuthFunctions_AssignUserRole(t *testing.T) {
	registry := functions.NewRegistry()
	svc := &stubAuthServiceForFunctions{}
	RegisterFunctions(registry, stubDeps(svc))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "admin-1", Role: "tenant_admin"})
	payload := json.RawMessage(`{"user_id":"u2","role_type":"manager","tenant_id":"t-1","company_id":"c-1"}`)
	if _, err := registry.Dispatch(ctx, "assignUserRole", payload); err != nil {
		t.Fatalf("assignUserRole should succeed: %v", err)
	}
	if svc.lastAssignUserRoleReq.UserID != "u2" || svc.lastAssignUserRoleReq.RoleType != "manager" {
		t.Fatalf("assign request mismatch: %+v", svc.lastAssignUserRoleReq)
	}
}

func TestAuthFunctions_UpdateUser_CanonicalKeysOnly(t *testing.T) {
	registry := functions.NewRegistry()
	svc := &stubAuthServiceForFunctions{}
	RegisterFunctions(registry, stubDeps(svc))

	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", Role: "admin"})
	if _, err := registry.Dispatch(ctx, "updateUser", json.RawMessage(`{"user_id":"u1","full_name":"Updated Name","avatar_url":"a.png"}`)); err != nil {
		t.Fatalf("updateUser with canonical keys: %v", err)
	}
	for _, body := range []string{
		`{"user_id":"u1","updates":{"full_name":"Updated Name"}}`,
		`{"user_id":"u1","display_name":"N"}`,
		`{"user_id":"u1","profile_picture":"p.png"}`,
		`{"user_id":"u1","phone":"555"}`,
		`{"user_id":"u1","job_title":"Cashier"}`,
		`{"user_id":"u1","employee_code":"E1"}`,
		`{"auth_user_id":"u1","full_name":"N"}`,
	} {
		if _, err := registry.Dispatch(ctx, "updateUser", json.RawMessage(body)); err == nil {
			t.Errorf("updateUser must refuse the alias payload %s", body)
		}
	}
}

func TestAuthFunctions_TrackSession_RequiresScope(t *testing.T) {
	registry := functions.NewRegistry()
	svc := &stubAuthServiceForFunctions{}
	RegisterFunctions(registry, stubDeps(svc))

	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", Role: "admin"})
	payload := json.RawMessage(`{}`)
	if _, err := registry.Dispatch(ctx, "trackSession", payload); err == nil {
		t.Fatal("expected trackSession to fail when tenant/company are absent from context and payload")
	}
}

func TestAuthFunctions_TrackSession_RejectsPayloadScopeMismatch(t *testing.T) {
	registry := functions.NewRegistry()
	svc := &stubAuthServiceForFunctions{}
	RegisterFunctions(registry, stubDeps(svc))

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		UserID:    "u1",
		Role:      "admin",
		TenantID:  "t-1",
		CompanyID: "c-1",
	})
	payload := json.RawMessage(`{"user_id":"u1","session_id":"sess-1","tenant_id":"t-2","company_id":"c-1"}`)
	if _, err := registry.Dispatch(ctx, "trackSession", payload); err == nil {
		t.Fatal("expected tenant mismatch error")
	}
}

func TestAuthFunctions_TrackSession_AllowsMatchingScope(t *testing.T) {
	registry := functions.NewRegistry()
	svc := &stubAuthServiceForFunctions{}
	RegisterFunctions(registry, stubDeps(svc))

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		UserID:    "u1",
		Role:      "admin",
		TenantID:  "t-1",
		CompanyID: "c-1",
	})
	payload := json.RawMessage(`{"user_id":"u1","session_id":"sess-1","tenant_id":"t-1","company_id":"c-1"}`)
	if _, err := registry.Dispatch(ctx, "trackSession", payload); err != nil {
		t.Fatalf("trackSession with matching scope should succeed: %v", err)
	}
	if got := svc.lastTrackSessionScope.TenantID; got != "t-1" {
		t.Fatalf("expected tenant scope t-1, got %q", got)
	}
	if got := svc.lastTrackSessionScope.CompanyID; got != "c-1" {
		t.Fatalf("expected company scope c-1, got %q", got)
	}
}

func TestAuthFunctions_SendPasswordResetEmail_AllowsUserIDPayload(t *testing.T) {
	registry := functions.NewRegistry()
	svc := &stubAuthServiceForFunctions{}
	RegisterFunctions(registry, stubDeps(svc))

	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", Role: "admin"})
	payload := json.RawMessage(`{"user_id":"u1"}`)
	if _, err := registry.Dispatch(ctx, "sendPasswordResetEmail", payload); err != nil {
		t.Fatalf("sendPasswordResetEmail with user_id should succeed: %v", err)
	}
}

func TestRequireManagedUserTarget_AllowsSelfAndAllowedRoles(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", Role: "cashier"})
	target, err := access.RequireManagedUserTarget(ctx, "")
	if err != nil {
		t.Fatalf("expected self access, got error: %v", err)
	}
	if target != "u1" {
		t.Fatalf("expected self target u1, got %q", target)
	}

	adminCtx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "admin", Role: "tenant_admin"})
	target, err = access.RequireManagedUserTarget(adminCtx, "u2")
	if err != nil {
		t.Fatalf("expected admin access, got error: %v", err)
	}
	if target != "u2" {
		t.Fatalf("expected target u2, got %q", target)
	}

	superAdminCtx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "super", Role: "platform_admin"})
	target, err = access.RequireManagedUserTarget(superAdminCtx, "u2")
	if err != nil {
		t.Fatalf("expected platform_admin access, got error: %v", err)
	}
	if target != "u2" {
		t.Fatalf("expected target u2 for platform_admin, got %q", target)
	}

	managerCtx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "m1", Role: "manager"})
	target, err = access.RequireManagedUserTarget(managerCtx, "u2")
	if err != nil {
		t.Fatalf("expected manager access, got error: %v", err)
	}
	if target != "u2" {
		t.Fatalf("expected target u2 for manager, got %q", target)
	}
}

func TestRequireManagedUserTarget_DeniesCrossUserForNonAdmin(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", Role: "cashier"})
	if _, err := access.RequireManagedUserTarget(ctx, "u2"); err == nil {
		t.Fatal("expected forbidden error for cross-user non-admin access")
	}
}

func TestAuthFunctions_DeleteUserRequiresExplicitTarget(t *testing.T) {
	registry := functions.NewRegistry()
	svc := &stubAuthServiceForFunctions{}
	RegisterFunctions(registry, stubDeps(svc))

	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", Role: "admin"})
	_, err := registry.Dispatch(ctx, "deleteUser", json.RawMessage(`{}`))
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Code != apperr.CodeValidation {
		t.Fatalf("expected typed validation error, got %v", err)
	}
	if svc.lastDeletedUserID != "" {
		t.Fatalf("delete service must not run without an explicit target, got %q", svc.lastDeletedUserID)
	}
}

func TestAuthFunctions_GetUserCompanies_DeniesCrossUserForNonAdmin(t *testing.T) {
	registry := functions.NewRegistry()
	svc := &stubAuthServiceForFunctions{}
	RegisterFunctions(registry, stubDeps(svc))

	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", Role: "cashier"})
	payload := json.RawMessage(`{"user_id":"u2"}`)
	if _, err := registry.Dispatch(ctx, "getUserCompanies", payload); err == nil {
		t.Fatal("expected getUserCompanies to reject cross-user access for non-admin")
	}
}

func TestAuthFunctions_GetUserCompanies_DefaultsToCallerWhenMissingUserID(t *testing.T) {
	registry := functions.NewRegistry()
	svc := &stubAuthServiceForFunctions{}
	RegisterFunctions(registry, stubDeps(svc))

	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", Role: "admin"})
	payload := json.RawMessage(`{}`)
	if _, err := registry.Dispatch(ctx, "getUserCompanies", payload); err != nil {
		t.Fatalf("expected getUserCompanies to succeed for caller, got %v", err)
	}
	if svc.lastGetUserCompaniesUserID != "u1" {
		t.Fatalf("expected user_id to default to caller u1, got %q", svc.lastGetUserCompaniesUserID)
	}
}

func TestSetupAdmin_DisabledInProduction(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	registry := functions.NewRegistry()
	svc := &stubAuthServiceForFunctions{}
	RegisterFunctions(registry, stubDeps(svc))

	_, err := registry.Dispatch(context.Background(), "setupAdmin", json.RawMessage("{}"))
	if err == nil {
		t.Fatal("expected error when disabled in production")
	}
}

func TestSetupAdmin_DisabledWhenProdAlias(t *testing.T) {
	t.Setenv("APP_ENV", "prod")
	t.Setenv("ALLOW_SETUP_ADMIN", "true")
	registry := functions.NewRegistry()
	svc := &stubAuthServiceForFunctions{}
	RegisterFunctions(registry, stubDeps(svc))

	_, err := registry.Dispatch(context.Background(), "setupAdmin", json.RawMessage("{}"))
	if err == nil {
		t.Fatal("expected error when APP_ENV=prod")
	}
}

func TestSetupAdmin_RequiresScopedUser(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	registry := functions.NewRegistry()
	svc := &stubAuthServiceForFunctions{}
	RegisterFunctions(registry, stubDeps(svc))

	// ensure no leaked env from other tests
	_ = os.Unsetenv("APP_ENV")
	t.Setenv("APP_ENV", "development")

	_, err := registry.Dispatch(context.Background(), "setupAdmin", json.RawMessage("{}"))
	if err == nil {
		t.Fatal("expected error when user_id is missing")
	}
}

func TestAuthFunctions_UsesStrictDecodeHelper(t *testing.T) {
	data, err := os.ReadFile("functions.go")
	if err != nil {
		t.Fatalf("read functions.go: %v", err)
	}
	content := string(data)
	if strings.Contains(content, "json.Unmarshal(payload, &") {
		t.Fatal("auth function handlers should use strict payload decoder helper")
	}
}

type stubAuthServiceForFunctions struct {
	users                      []types.UserRecord
	lastDeletedUserID          string
	lastTrackSessionScope      tenant.Scope
	lastGetUserCompaniesUserID string
	lastAssignUserRoleReq      types.AssignUserRoleRequest
	lastAssignUserRolesReq     types.AssignUserRolesRequest
	lastUpdateUserRoleReq      types.UpdateUserRoleAssignmentRequest
	lastRevokeUserRoleReq      types.RevokeUserRoleRequest
	lastRevokeUserRolesReq     types.RevokeUserRolesRequest
	lastRevokeUserSessionsReq  types.RevokeUserSessionsRequest
	lastSessionDirectoryReq    types.SessionDirectoryRequest
	lastSetupEmailUser         *types.User
	// lastPINChange is the target, current PIN and new PIN of the last change.
	lastPINChange [3]string
	pinDirectErr  error
}

func (s *stubAuthServiceForFunctions) CreateUserWithDetails(
	_ context.Context,
	req types.CreateUserWithDetailsRequest,
) (*types.User, error) {
	return &types.User{ID: "new-user", EmployeeID: "emp-new-user", Email: req.Email, FullName: req.FullName}, nil
}

func (s *stubAuthServiceForFunctions) UpdatePosStaff(
	_ context.Context,
	req types.UpdatePosStaffRequest,
) (*types.CreatePosStaffResponse, error) {
	return &types.CreatePosStaffResponse{EmployeeID: req.EmployeeID}, nil
}

func (s *stubAuthServiceForFunctions) RemovePosStaff(context.Context, types.RemovePosStaffRequest) error {
	return nil
}

func (s *stubAuthServiceForFunctions) CreatePosStaff(
	ctx context.Context,
	req types.CreatePosStaffRequest,
	setPIN func(ctx context.Context, employeeID string) error,
) (*types.CreatePosStaffResponse, error) {
	if err := setPIN(ctx, "emp-pos-1"); err != nil {
		return nil, err
	}
	return &types.CreatePosStaffResponse{
		EmployeeID: "emp-pos-1",
		UserID:     "user-pos-1",
		FullName:   req.FullName,
		POSRole:    "cashier",
		PosOnly:    true,
	}, nil
}

func (s *stubAuthServiceForFunctions) UpdateUser(context.Context, string, types.UpdateUserRequest) (*types.User, error) {
	return nil, nil
}

func (s *stubAuthServiceForFunctions) DeleteUser(_ context.Context, userID string) error {
	s.lastDeletedUserID = userID
	return nil
}

func (s *stubAuthServiceForFunctions) ResetUserMFA(context.Context, string) error { return nil }
func (s *stubAuthServiceForFunctions) AssertCanManageCredentials(context.Context, string) error {
	return nil
}

func (s *stubAuthServiceForFunctions) GetUser(context.Context, types.GetUserRequest) (types.UserRecord, error) {
	return types.UserRecord{ID: "u1", Email: "user@example.com"}, nil
}

func (s *stubAuthServiceForFunctions) GetUsers(
	ctx context.Context,
	req types.GetUsersRequest,
) (types.GetUsersResponse, error) {
	page := req.Page
	if page <= 0 {
		page = 1
	}
	size := req.Size
	if size <= 0 {
		size = len(s.users)
		if size <= 0 {
			size = 1
		}
	}
	return types.GetUsersResponse{
		Items: s.users,
		Total: int64(len(s.users)),
		Page:  page,
		Size:  size,
	}, nil
}

func (s *stubAuthServiceForFunctions) GetPlatformUsers(
	ctx context.Context,
	req types.GetPlatformUsersRequest,
) (types.GetUsersResponse, error) {
	return s.GetUsers(ctx, types.GetUsersRequest{
		Query:   req.Query,
		Filters: req.Filters,
		Page:    req.Page,
		Size:    req.Size,
	})
}

func (s *stubAuthServiceForFunctions) GetUserCompanies(
	_ context.Context,
	userID string,
) ([]types.UserCompanyRecord, error) {
	s.lastGetUserCompaniesUserID = userID
	return []types.UserCompanyRecord{}, nil
}

func (s *stubAuthServiceForFunctions) BulkUpdateUserRoles(
	context.Context,
	types.BulkUpdateUserRolesRequest,
) (types.AuthActionResponse, error) {
	return types.AuthActionResponse{Success: true}, nil
}

func (s *stubAuthServiceForFunctions) ValidatePermission(
	ctx context.Context,
	req types.ValidatePermissionRequest,
) (types.AuthActionResponse, error) {
	return types.AuthActionResponse{Success: true, Data: map[string]any{"allowed": true}}, nil
}

func (s *stubAuthServiceForFunctions) ValidateSecurityAction(
	context.Context,
	types.ValidateSecurityActionRequest,
) (types.AuthActionResponse, error) {
	return types.AuthActionResponse{Success: true}, nil
}

func (s *stubAuthServiceForFunctions) AssignTenantAdmin(context.Context, string) (types.AuthActionResponse, error) {
	return types.AuthActionResponse{Success: true}, nil
}

func (s *stubAuthServiceForFunctions) BootstrapAssignTenantAdmin(context.Context, string) (types.AuthActionResponse, error) {
	return types.AuthActionResponse{Success: true}, nil
}

func (s *stubAuthServiceForFunctions) ChangeOwnPIN(_ context.Context, currentPIN, newPIN string) error {
	s.lastPINChange = [3]string{"self", currentPIN, newPIN}
	return nil
}

func (s *stubAuthServiceForFunctions) ChangeEmployeePIN(_ context.Context, userID, currentPIN, newPIN string) error {
	s.lastPINChange = [3]string{userID, currentPIN, newPIN}
	return nil
}

func (s *stubAuthServiceForFunctions) VerifyEmployeePIN(
	context.Context,
	types.VerifyEmployeePINRequest,
) (types.AuthActionResponse, error) {
	return types.AuthActionResponse{Success: true}, nil
}

func (s *stubAuthServiceForFunctions) SendPasswordResetEmail(context.Context, string, string) error {
	return nil
}

func (s *stubAuthServiceForFunctions) SendAccountSetupEmail(_ context.Context, user *types.User, _ string) (bool, error) {
	s.lastSetupEmailUser = user
	return true, nil
}

func (s *stubAuthServiceForFunctions) ResendVerificationEmail(context.Context, string, string) error {
	return nil
}

func (s *stubAuthServiceForFunctions) VerifyEmail(context.Context, string) (string, error) {
	return "verified@example.com", nil
}

func (s *stubAuthServiceForFunctions) ResetUserPasswordWithEmail(context.Context, string, string) (string, error) {
	return "user@example.com", nil
}

func (s *stubAuthServiceForFunctions) ResetUserPassword(context.Context, string, string) error {
	return nil
}

func (s *stubAuthServiceForFunctions) ListUserAccessSummaries(context.Context, types.UserAccessSummaryRequest) (types.UserAccessSummaryResponse, error) {
	return types.UserAccessSummaryResponse{}, nil
}

func (s *stubAuthServiceForFunctions) ListRoleAssignments(context.Context, types.RoleAssignmentDirectoryRequest) (types.RoleAssignmentDirectoryResponse, error) {
	return types.RoleAssignmentDirectoryResponse{}, nil
}

func (s *stubAuthServiceForFunctions) GetUserRoles(
	ctx context.Context,
	req types.GetUserRolesRequest,
) ([]types.UserRoleRecord, error) {
	return []types.UserRoleRecord{}, nil
}

func (s *stubAuthServiceForFunctions) AssignUserRole(
	_ context.Context,
	req types.AssignUserRoleRequest,
) (types.AuthActionResponse, error) {
	s.lastAssignUserRoleReq = req
	return types.AuthActionResponse{Success: true}, nil
}

func (s *stubAuthServiceForFunctions) AssignUserRoles(
	_ context.Context,
	req types.AssignUserRolesRequest,
) (types.AuthActionResponse, error) {
	s.lastAssignUserRolesReq = req
	return types.AuthActionResponse{Success: true}, nil
}

func (s *stubAuthServiceForFunctions) ChangeUserRole(context.Context, string, string, string, string) (types.AuthActionResponse, error) {
	return types.AuthActionResponse{Success: true}, nil
}

func (s *stubAuthServiceForFunctions) UpdateUserRoleAssignment(
	_ context.Context,
	req types.UpdateUserRoleAssignmentRequest,
) (types.AuthActionResponse, error) {
	s.lastUpdateUserRoleReq = req
	return types.AuthActionResponse{Success: true}, nil
}

func (s *stubAuthServiceForFunctions) RevokeUserRole(
	_ context.Context,
	req types.RevokeUserRoleRequest,
) (types.AuthActionResponse, error) {
	s.lastRevokeUserRoleReq = req
	return types.AuthActionResponse{Success: true}, nil
}

func (s *stubAuthServiceForFunctions) RevokeUserRoles(
	_ context.Context,
	req types.RevokeUserRolesRequest,
) (types.AuthActionResponse, error) {
	s.lastRevokeUserRolesReq = req
	return types.AuthActionResponse{Success: true}, nil
}

func (s *stubAuthServiceForFunctions) ChangeEmployeePINDirect(_ context.Context, employeeID, currentPIN, newPIN string) error {
	s.lastPINChange = [3]string{employeeID, currentPIN, newPIN}
	return s.pinDirectErr
}

func (s *stubAuthServiceForFunctions) TrackSession(
	ctx context.Context,
	_ types.TrackSessionRequest,
) (types.AuthActionResponse, error) {
	s.lastTrackSessionScope = tenant.FromContext(ctx)
	return types.AuthActionResponse{Success: true, Data: map[string]any{"session_id": "sess-test"}}, nil
}
func (s *stubAuthServiceForFunctions) MySessions(context.Context) (types.AuthActionResponse, error) {
	return types.AuthActionResponse{Success: true}, nil
}

func (s *stubAuthServiceForFunctions) ListCompanyUserSessions(_ context.Context, req types.SessionDirectoryRequest) (types.SessionDirectoryResponse, error) {
	s.lastSessionDirectoryReq = req
	return types.SessionDirectoryResponse{}, nil
}

func (s *stubAuthServiceForFunctions) RevokeUserSessions(
	_ context.Context,
	req types.RevokeUserSessionsRequest,
) (types.AuthActionResponse, error) {
	s.lastRevokeUserSessionsReq = req
	return types.AuthActionResponse{Success: true}, nil
}
func (s *stubAuthServiceForFunctions) CreateCustomRole(
	context.Context,
	types.CreateCustomRoleRequest,
) (*types.CustomRoleResponse, error) {
	return &types.CustomRoleResponse{}, nil
}

func (s *stubAuthServiceForFunctions) UpdateCustomRolePermissions(
	context.Context,
	types.UpdateCustomRolePermissionsRequest,
) (*types.CustomRoleResponse, error) {
	return &types.CustomRoleResponse{}, nil
}

func (s *stubAuthServiceForFunctions) ListBuiltInRoles(context.Context) ([]types.BuiltInRole, error) {
	return nil, nil
}

func (s *stubAuthServiceForFunctions) GetCustomRolePermissions(context.Context, string) (*types.CustomRoleResponse, error) {
	return &types.CustomRoleResponse{}, nil
}

func (s *stubAuthServiceForFunctions) DeleteCustomRole(context.Context, string) error {
	return nil
}

func (s *stubAuthServiceForFunctions) VerifyManagerCredentials(
	context.Context,
	types.VerifyManagerCredentialsRequest,
) (types.AuthActionResponse, error) {
	return types.AuthActionResponse{Success: true}, nil
}

// stubDeps passes s for every service the functions call.
func stubDeps(s *stubAuthServiceForFunctions) Deps {
	return Deps{Users: s, Credentials: s, RBAC: s, Sessions: s}
}
