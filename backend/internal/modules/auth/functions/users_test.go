package functions

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestAuthFunctions_GetUsersDispatch(t *testing.T) {
	reg, _ := authFuncRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "tenant_admin"})
	payload, _ := json.Marshal(map[string]any{"page": 1, "size": 10, "filters": map[string]any{"query": "jane"}})
	out, err := reg.Dispatch(ctx, "getUsers", payload)
	if err != nil {
		t.Fatal(err)
	}
	m := out.(map[string]any)
	if m["items"] == nil {
		t.Fatalf("out=%v", m)
	}
}

func TestAuthFunctions_GetUserDispatch(t *testing.T) {
	reg, _ := authFuncRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "tenant_admin"})
	payload, _ := json.Marshal(map[string]any{"user_id": "u1"})
	out, err := reg.Dispatch(ctx, "getUser", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("expected user payload")
	}
}

func TestAuthFunctions_GetUserDefaultsToAuthenticatedIdentity(t *testing.T) {
	reg, _ := authFuncRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "cashier"})
	out, err := reg.Dispatch(ctx, "getUser", []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("expected authenticated user payload")
	}
}

func TestAuthFunctions_AssignUserRoleDispatch(t *testing.T) {
	reg, svc := authFuncRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "admin", Role: "tenant_admin"})
	payload, _ := json.Marshal(map[string]any{"user_id": "u1", "role_type": "cashier", "tenant_id": "t1"})
	out, err := reg.Dispatch(ctx, "assignUserRole", payload)
	if err != nil {
		t.Fatal(err)
	}
	if !out.(types.AuthActionResponse).Success {
		t.Fatalf("out=%v", out)
	}
	if svc.lastAssignUserRoleReq.RoleType != "cashier" {
		t.Fatalf("req=%+v", svc.lastAssignUserRoleReq)
	}
}

func TestAuthFunctions_RoleAssignmentMutationContracts(t *testing.T) {
	reg, svc := authFuncRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "admin", Role: "tenant_admin"})
	assignPayload, _ := json.Marshal(map[string]any{
		"user_id": "u1", "role_type": "cashier", "tenant_id": "t1", "company_id": "c1",
		"is_default": true, "status": "active", "valid_from": "2026-09-08T00:00:00Z",
		"expires_at": "2026-10-08T00:00:00Z",
	})
	if _, err := reg.Dispatch(ctx, "assignUserRole", assignPayload); err != nil {
		t.Fatal(err)
	}
	if svc.lastAssignUserRoleReq.IsDefault == nil || !*svc.lastAssignUserRoleReq.IsDefault ||
		svc.lastAssignUserRoleReq.ValidFrom == nil || svc.lastAssignUserRoleReq.ExpiresAt == nil {
		t.Fatalf("assign request lost lifecycle metadata: %+v", svc.lastAssignUserRoleReq)
	}

	updatePayload, _ := json.Marshal(map[string]any{
		"assignment_id": "assignment-1", "role_type": "manager", "role_id": "custom-manager",
		"is_active": true, "is_default": true, "status": "active", "approval_note": "approved",
		"valid_from": "2026-09-08T00:00:00Z", "expires_at": "2026-10-08T00:00:00Z",
	})
	if _, err := reg.Dispatch(ctx, "updateUserRoleAssignment", updatePayload); err != nil {
		t.Fatal(err)
	}
	if svc.lastUpdateUserRoleReq.AssignmentID != "assignment-1" ||
		svc.lastUpdateUserRoleReq.RoleType == nil || *svc.lastUpdateUserRoleReq.RoleType != "manager" ||
		svc.lastUpdateUserRoleReq.RoleID == nil || *svc.lastUpdateUserRoleReq.RoleID != "custom-manager" ||
		svc.lastUpdateUserRoleReq.ValidFrom == nil || svc.lastUpdateUserRoleReq.ExpiresAt == nil {
		t.Fatalf("update request lost governed fields: %+v", svc.lastUpdateUserRoleReq)
	}

	revokePayload, _ := json.Marshal(map[string]any{"assignment_id": "assignment-1"})
	if _, err := reg.Dispatch(ctx, "revokeUserRole", revokePayload); err != nil {
		t.Fatal(err)
	}
	if svc.lastRevokeUserRoleReq.AssignmentID != "assignment-1" {
		t.Fatalf("revoke request=%+v", svc.lastRevokeUserRoleReq)
	}
	revokeManyPayload, _ := json.Marshal(map[string]any{"assignment_ids": []string{"assignment-1", "assignment-2"}})
	if _, err := reg.Dispatch(ctx, "revokeUserRoles", revokeManyPayload); err != nil {
		t.Fatal(err)
	}
	if len(svc.lastRevokeUserRolesReq.AssignmentIDs) != 2 || svc.lastRevokeUserRolesReq.AssignmentIDs[1] != "assignment-2" {
		t.Fatalf("bulk revoke request=%+v", svc.lastRevokeUserRolesReq)
	}

	bulkPayload, _ := json.Marshal(map[string]any{"assignments": []map[string]any{
		{"user_id": "u1", "role_type": "cashier", "tenant_id": "t1", "company_id": "c1", "scope": "company"},
		{"user_id": "u1", "role_type": "cashier", "tenant_id": "t1", "company_id": "c2", "scope": "company"},
	}})
	if _, err := reg.Dispatch(ctx, "assignUserRoles", bulkPayload); err != nil {
		t.Fatal(err)
	}
	if len(svc.lastAssignUserRolesReq.Assignments) != 2 || svc.lastAssignUserRolesReq.Assignments[1].CompanyID != "c2" {
		t.Fatalf("bulk request=%+v", svc.lastAssignUserRolesReq)
	}
}

func TestAuthFunctions_RevokeUserSessionsDispatch(t *testing.T) {
	reg, svc := authFuncRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "admin", Role: "tenant_admin",
	})
	payload, _ := json.Marshal(map[string]any{"session_ids": []string{"session-1", "session-2"}})
	if _, err := reg.Dispatch(ctx, "revokeUserSessions", payload); err != nil {
		t.Fatal(err)
	}
	if len(svc.lastRevokeUserSessionsReq.SessionIDs) != 2 || svc.lastRevokeUserSessionsReq.SessionIDs[1] != "session-2" {
		t.Fatalf("revoke sessions request=%+v", svc.lastRevokeUserSessionsReq)
	}
}

func TestAuthFunctions_RoleAssignmentMutationsRequireAccessControlManage(t *testing.T) {
	reg, _ := authFuncRegistry(t)
	for _, name := range []string{
		"bulkUpdateUserRoles",
		"assignUserRole",
		"assignUserRoles",
		"updateUserRoleAssignment",
		"revokeUserRole",
		"revokeUserRoles",
		"approveRoleChange",
	} {
		permission, ok := reg.GetPermission(name)
		if !ok {
			t.Fatalf("permission metadata missing for %s", name)
		}
		if permission.Resource != "accesscontrol" || permission.Action != "manage" {
			t.Fatalf("%s permission=%+v, want accesscontrol.manage", name, permission)
		}
	}
}

func TestAuthFunctions_BulkUpdateUserRolesDispatch(t *testing.T) {
	reg, _ := authFuncRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "admin", Role: "tenant_admin"})
	payload, _ := json.Marshal(map[string]any{
		"updates": []map[string]any{{"user_id": "u1", "role_type": "manager"}},
	})
	out, err := reg.Dispatch(ctx, "bulkUpdateUserRoles", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("expected response")
	}
}

func TestAuthFunctions_TrackSessionDispatch(t *testing.T) {
	reg, svc := authFuncRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})
	payload, _ := json.Marshal(map[string]any{
		"user_id": "u1", "session_id": "sess-1", "action": "heartbeat",
		"tenant_id": "t1", "company_id": "c1",
	})
	out, err := reg.Dispatch(ctx, "trackSession", payload)
	if err != nil {
		t.Fatal(err)
	}
	if !out.(types.AuthActionResponse).Success {
		t.Fatalf("out=%v", out)
	}
	if svc.lastTrackSessionScope.TenantID != "t1" {
		t.Fatalf("scope=%+v", svc.lastTrackSessionScope)
	}
}

// A user created without a password is emailed a link to set one; with a
// password, no email goes out.
func TestAuthFunctions_CreateUserWithDetailsSendsSetupEmail(t *testing.T) {
	reg, svc := authFuncRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "admin", Role: "tenant_admin"})
	payload, _ := json.Marshal(map[string]any{"email": "new@example.com", "full_name": "New User", "role": "cashier"})
	out, err := reg.Dispatch(ctx, "createUserWithDetails", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out.(map[string]any)["setup_email_sent"] != true || svc.lastSetupEmailUser == nil || svc.lastSetupEmailUser.Email != "new@example.com" {
		t.Fatalf("out=%v setup=%v", out, svc.lastSetupEmailUser)
	}

	svc.lastSetupEmailUser = nil
	payload, _ = json.Marshal(map[string]any{"email": "pw@example.com", "password": "Secret!Pass2026", "role": "cashier"})
	out, err = reg.Dispatch(ctx, "createUserWithDetails", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out.(map[string]any)["setup_email_sent"] != false || svc.lastSetupEmailUser != nil {
		t.Fatalf("password given, setup email sent: out=%v", out)
	}
}

func TestAuthFunctions_CreateUserWithDetailsPosPin(t *testing.T) {
	reg, svc := authFuncRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "admin", Role: "tenant_admin"})

	// Rejects malformed PIN before creating user.
	badPayload, _ := json.Marshal(map[string]any{"email": "cashier@example.com", "role": "cashier", "pos_pin": "12a"})
	if _, err := reg.Dispatch(ctx, "createUserWithDetails", badPayload); err == nil {
		t.Fatal("expected validation error for malformed pos_pin")
	}

	// Valid 4-8 digit PIN sets employee PIN atomically.
	okPayload, _ := json.Marshal(map[string]any{
		"email": "cashier@example.com", "password": "Secret!Pass2026", "role": "cashier", "pos_pin": "4829",
	})
	out, err := reg.Dispatch(ctx, "createUserWithDetails", okPayload)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if out.(map[string]any)["pin_set"] != true {
		t.Fatalf("expected pin_set=true, got %v", out)
	}
	if svc.lastPINChange != [3]string{"emp-new-user", "", "4829"} {
		t.Fatalf("unexpected PIN change: %+v", svc.lastPINChange)
	}

	// Duplicate/rejected PIN cleans up the just-created user.
	svc.lastDeletedUserID = ""
	svc.pinDirectErr = context.DeadlineExceeded
	if _, err := reg.Dispatch(ctx, "createUserWithDetails", okPayload); err == nil {
		t.Fatal("expected error when PIN assignment fails")
	}
	if svc.lastDeletedUserID != "new-user" {
		t.Fatalf("expected rollback delete of new-user, got %q", svc.lastDeletedUserID)
	}
}

func TestAuthFunctions_GetUserRolesDispatch(t *testing.T) {
	reg, _ := authFuncRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "admin", Role: "tenant_admin"})
	payload, _ := json.Marshal(map[string]any{"user_id": "u1"})
	out, err := reg.Dispatch(ctx, "getUserRoles", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("expected roles")
	}
}

func TestAuthFunctions_CreateCustomRoleDispatch(t *testing.T) {
	reg, _ := authFuncRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "admin", Role: "tenant_admin"})
	payload, _ := json.Marshal(map[string]any{"name": "Shift Lead", "base_role_type": "supervisor"})
	out, err := reg.Dispatch(ctx, "createCustomRole", payload)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatal("expected role response")
	}
}

func TestAuthFunctions_DelegatedPlatformOperatorCannotMutateCredentials(t *testing.T) {
	reg, _ := authFuncRegistry(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:                  "t1",
		UserID:                    "delegate-op",
		Role:                      "platform_admin",
		DelegatedPlatformOperator: true,
	})
	for name, body := range map[string]map[string]any{
		"email":          {"user_id": "u1", "email": "delegate@linearbits.com"},
		"password":       {"user_id": "u1", "password": "NewPassword!2026"},
		"role":           {"user_id": "u1", "role": "tenant_admin"},
		"role_type":      {"user_id": "u1", "role_type": "platform_admin"},
		"pos_role":       {"user_id": "u1", "pos_role": "manager"},
		"employee_id":    {"user_id": "u1", "employee_id": "emp-1"},
		"is_system_user": {"user_id": "u1", "is_system_user": true},
	} {
		payload, _ := json.Marshal(body)
		if _, err := reg.Dispatch(ctx, "updateUser", payload); err == nil {
			t.Fatalf("expected delegated platform operator updateUser %s mutation to be refused", name)
		}
	}
	payload, _ := json.Marshal(map[string]any{"user_id": "u1", "full_name": "Updated Name"})
	if _, err := reg.Dispatch(ctx, "updateUser", payload); err != nil {
		t.Fatalf("expected delegated platform operator non-credential updateUser to succeed, got %v", err)
	}
}

func TestAuthFunctions_UpdateUserRefusesPlatformRolesAndManagedPassword(t *testing.T) {
	deps := stubDeps(&stubAuthServiceForFunctions{})
	deps.ManagedByLinearBits = true
	reg := functions.NewRegistry()
	RegisterFunctions(reg, deps)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1",
		UserID:   "owner-op",
		Role:     "platform_admin",
	})
	for _, body := range []map[string]any{
		{"user_id": "u1", "role": "platform_admin"},
		{"user_id": "u1", "role_type": "setup_admin"},
		{"user_id": "u1", "password": "NewPassword!2026"},
	} {
		payload, _ := json.Marshal(body)
		if _, err := reg.Dispatch(ctx, "updateUser", payload); err == nil {
			t.Fatalf("expected updateUser %v to be refused", body)
		}
	}
}
