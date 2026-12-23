package rbac

import (
	"context"
	"testing"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The till role copied from the account when a member joined moves with it: a
// demoted manager no longer approves at the till, and one whose role is
// removed no longer opens it. A till role given on its own stays.
func TestRoleChangesCarryTheTillRole(t *testing.T) {
	cashier, revoked, off := "cashier", "revoked", false
	for name, tc := range map[string]struct {
		tillRole string
		change   func(context.Context, *Service) error
		want     string
	}{
		"given one more role": {"manager", func(ctx context.Context, s *Service) error {
			_, err := s.AssignUserRole(ctx, authtypes.AssignUserRoleRequest{UserID: "mona", RoleType: cashier, CompanyID: "c1"})
			return err
		}, "manager"},
		"one of two roles removed": {"manager", func(ctx context.Context, s *Service) error {
			if _, err := s.AssignUserRole(ctx, authtypes.AssignUserRoleRequest{UserID: "mona", RoleType: cashier, CompanyID: "c1"}); err != nil {
				return err
			}
			_, err := s.RevokeUserRole(ctx, authtypes.RevokeUserRoleRequest{AssignmentID: "r1"})
			return err
		}, "cashier"},
		"assignment changed": {"Manager", func(ctx context.Context, s *Service) error {
			_, err := s.UpdateUserRoleAssignment(ctx, authtypes.UpdateUserRoleAssignmentRequest{AssignmentID: "r1", RoleType: &cashier})
			return err
		}, "cashier"},
		"role removed": {"manager", func(ctx context.Context, s *Service) error {
			_, err := s.RevokeUserRole(ctx, authtypes.RevokeUserRoleRequest{AssignmentID: "r1"})
			return err
		}, ""},
		"several removed at once": {"manager", func(ctx context.Context, s *Service) error {
			_, err := s.RevokeUserRoles(ctx, authtypes.RevokeUserRolesRequest{AssignmentIDs: []string{"r1"}})
			return err
		}, ""},
		"switched off": {"manager", func(ctx context.Context, s *Service) error {
			_, err := s.UpdateUserRoleAssignment(ctx, authtypes.UpdateUserRoleAssignmentRequest{AssignmentID: "r1", IsActive: &off, Status: &revoked})
			return err
		}, ""},
		"account role ensured": {"manager", func(ctx context.Context, s *Service) error {
			return s.EnsureUserRole(ctx, "mona", cashier, "t1", "c1")
		}, "cashier"},
		"till role of its own": {"cashier", func(ctx context.Context, s *Service) error {
			_, err := s.RevokeUserRole(ctx, authtypes.RevokeUserRoleRequest{AssignmentID: "r1"})
			return err
		}, "cashier"},
	} {
		t.Run(name, func(t *testing.T) {
			svc, repo, _ := roleMutationService(t)
			repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1"})
			repo.Seed("UserRole", map[string]any{
				"id": "r1", "auth_user_id": "mona", "tenant_id": "t1", "company_id": "c1",
				"role_type": "manager", "base_role_type": "manager", "status": "active", "is_active": true, "is_default": true,
			})
			repo.Seed("Employee",
				map[string]any{"id": "e1", "user_id": "mona", "tenant_id": "t1", "company_id": "c1", "pos_role": tc.tillRole},
				map[string]any{"id": "e2", "user_id": "mona", "tenant_id": "t1", "company_id": "c2", "pos_role": "manager"},
				map[string]any{"id": "e3", "user_id": "samir", "tenant_id": "t1", "company_id": "c1", "pos_role": "manager"},
			)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "owner", Role: "tenant_admin"})
			if err := tc.change(ctx, svc); err != nil {
				t.Fatal(err)
			}
			for id, want := range map[string]string{"e1": tc.want, "e2": "manager", "e3": "manager"} {
				row, err := repo.Get(ctx, "Employee", id)
				if err != nil {
					t.Fatal(err)
				}
				if got := conv.AsString(row["pos_role"]); got != want {
					t.Errorf("%s till role = %q, want %q", id, got, want)
				}
			}
		})
	}
}
