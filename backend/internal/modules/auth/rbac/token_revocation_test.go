package rbac

import (
	"context"
	"testing"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// recordingRevoker remembers whose access tokens were revoked.
type recordingRevoker struct{ revoked []string }

func (r *recordingRevoker) RevokeUserTokens(_ context.Context, userID string) error {
	r.revoked = append(r.revoked, userID)
	return nil
}

func revokingRoleService(t *testing.T) (*Service, *recordingRevoker) {
	t.Helper()
	svc, repo, _ := roleMutationService(t)
	repo.Seed("UserRole",
		map[string]any{
			"id": "target-manager", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
			"role_type": "manager", "status": "active", "is_active": true, "is_default": true,
		},
	)
	revoker := &recordingRevoker{}
	svc.tokens = revoker
	return svc, revoker
}

// A role carried in an access token must not outlive its revocation: the
// target's tokens end, so their next refresh carries the role they now hold.
func TestRevokeUserRole_EndsTheTargetsAccessTokens(t *testing.T) {
	svc, revoker := revokingRoleService(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "caller", Role: "tenant_admin"})
	if _, err := svc.RevokeUserRole(ctx, authtypes.RevokeUserRoleRequest{AssignmentID: "target-manager"}); err != nil {
		t.Fatal(err)
	}
	if len(revoker.revoked) != 1 || revoker.revoked[0] != "target" {
		t.Fatalf("revoked = %v, want [target]", revoker.revoked)
	}
}

// A demotion through an assignment update ends the target's tokens too.
func TestUpdateUserRoleAssignment_DemotionEndsTheTargetsAccessTokens(t *testing.T) {
	svc, revoker := revokingRoleService(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "caller", Role: "tenant_admin"})
	cashier := "cashier"
	if _, err := svc.UpdateUserRoleAssignment(ctx, authtypes.UpdateUserRoleAssignmentRequest{
		AssignmentID: "target-manager", RoleType: &cashier,
	}); err != nil {
		t.Fatal(err)
	}
	if len(revoker.revoked) != 1 || revoker.revoked[0] != "target" {
		t.Fatalf("revoked = %v, want [target]", revoker.revoked)
	}
}

// A role moved by EnsureUserRole (bulk role updates, the user editor) ends
// the target's tokens.
func TestEnsureUserRole_ReassignEndsTheTargetsAccessTokens(t *testing.T) {
	svc, revoker := revokingRoleService(t)
	admin := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "tenant_admin"})
	if err := svc.EnsureUserRole(admin, "target", "cashier", "t1", "c1"); err != nil {
		t.Fatal(err)
	}
	if len(revoker.revoked) != 1 || revoker.revoked[0] != "target" {
		t.Fatalf("revoked = %v, want [target]", revoker.revoked)
	}
}

// Inside a transaction the tokens end only once it commits: a refresh in
// between would otherwise re-issue the old role from uncommitted rows.
func TestRevokeAccessTokens_WaitsForCommit(t *testing.T) {
	svc, revoker := revokingRoleService(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "caller", Role: "tenant_admin"})
	txCtx, hooks := db.ContextWithCommitHooks(ctx)
	svc.revokeAccessTokens(txCtx, "target")
	if len(revoker.revoked) != 0 {
		t.Fatalf("revoked before commit: %v", revoker.revoked)
	}
	hooks.Run()
	if len(revoker.revoked) != 1 {
		t.Fatalf("revoked after commit = %v, want [target]", revoker.revoked)
	}
	svc.revokeAccessTokens(ctx, "caller")
	if len(revoker.revoked) != 1 {
		t.Fatalf("the caller's own tokens were revoked: %v", revoker.revoked)
	}
	// The sign-in's own role sync has no caller: the token it just issued
	// already carries the role it records.
	svc.revokeAccessTokens(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"}), "target")
	if len(revoker.revoked) != 1 {
		t.Fatalf("a change with no caller revoked tokens: %v", revoker.revoked)
	}
}
