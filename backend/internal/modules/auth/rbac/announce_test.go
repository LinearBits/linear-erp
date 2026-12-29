package rbac

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// announcement is a record event in the words a workflow's trigger uses.
type announcement struct{ event, record, id, change, status string }

// recordAnnouncements collects what the services under test tell workflows
// about their records.
func recordAnnouncements(t *testing.T) func() []announcement {
	t.Helper()
	recorder := testutil.NewEventRecorder()
	registry, previous := crud.NewServiceRegistry(), crud.DefaultRegistry()
	registry.SetOutbox(testutil.BusOutbox{Bus: recorder.Bus})
	crud.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	return func() []announcement {
		var out []announcement
		for _, e := range recorder.Events() {
			change, status := events.RecordChangeOf(e)
			out = append(out, announcement{string(e.Type), conv.AsString(e.Payload["entity_type"]), e.EntityID, change, status})
		}
		return out
	}
}

// A role given is a new role to the company's rules, also when it takes the
// place of another one on the same assignment; anything else that happens to
// an assignment is a change of it.
func TestAnnounceRole(t *testing.T) {
	assignment := func(changes map[string]any) map[string]any {
		row := map[string]any{"id": "r1", "tenant_id": "t1", "company_id": "c1", "member_id": "mona", "role_type": "cashier", "status": "active", "is_active": true}
		maps.Copy(row, changes)
		return row
	}
	yesterday := time.Now().Add(-24 * time.Hour)
	for name, tc := range map[string]struct {
		previous, assignment map[string]any
		want                 []announcement
	}{
		"a new role":             {nil, assignment(nil), []announcement{{"entity.created", "UserRole", "r1", events.RecordCreated, "active"}}},
		"another role in place":  {assignment(nil), assignment(map[string]any{"role_type": "manager"}), []announcement{{"entity.created", "UserRole", "r1", events.RecordCreated, "active"}}},
		"a custom role in place": {assignment(nil), assignment(map[string]any{"role_id": "lead"}), []announcement{{"entity.created", "UserRole", "r1", events.RecordCreated, "active"}}},
		"ended":                  {assignment(nil), assignment(map[string]any{"status": "revoked", "is_active": false}), []announcement{{"entity.status_changed", "UserRole", "r1", events.RecordUpdated, "revoked"}}},
		"given back":             {assignment(map[string]any{"status": "revoked", "is_active": false}), assignment(nil), []announcement{{"entity.status_changed", "UserRole", "r1", events.RecordUpdated, "active"}}},
		"renewed after it ran out": {
			assignment(map[string]any{"expires_at": yesterday}), assignment(map[string]any{"role_type": "manager"}),
			[]announcement{{"entity.status_changed", "UserRole", "r1", events.RecordUpdated, "active"}},
		},
		"other branches":     {assignment(nil), assignment(map[string]any{"warehouse_ids": []string{"w1"}}), []announcement{{"entity.updated", "UserRole", "r1", events.RecordUpdated, ""}}},
		"a platform account": {nil, assignment(map[string]any{"tenant_id": ""}), nil},
	} {
		t.Run(name, func(t *testing.T) {
			announced := recordAnnouncements(t)
			if err := announceRole(context.Background(), tc.previous, tc.assignment); err != nil {
				t.Fatal(err)
			}
			if got := announced(); !slices.Equal(got, tc.want) {
				t.Fatalf("announced = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// Every way to give, change or end a role tells it once, along with the till
// role that moved with it.
func TestEveryRoleChangeIsAnnounced(t *testing.T) {
	cashier, warehouses := "cashier", []string{"w1"}
	tillMoved := announcement{"entity.updated", "Employee", "e1", events.RecordUpdated, ""}
	defaultCompanySet := announcement{"entity.updated", "User", "mona", events.RecordUpdated, ""}
	given := announcement{"entity.created", "UserRole", "", events.RecordCreated, "active"}
	replaced := announcement{"entity.created", "UserRole", "r1", events.RecordCreated, "active"}
	ended := announcement{"entity.status_changed", "UserRole", "r1", events.RecordUpdated, "revoked"}
	for name, tc := range map[string]struct {
		change func(context.Context, *Service) error
		want   []announcement
	}{
		"given": {func(ctx context.Context, s *Service) error {
			_, err := s.AssignUserRole(ctx, authtypes.AssignUserRoleRequest{UserID: "mona", RoleType: cashier, CompanyID: "c1"})
			return err
		}, []announcement{defaultCompanySet, given}},
		"given with the account": {func(ctx context.Context, s *Service) error {
			return s.EnsureUserRole(ctx, "samir", cashier, "t1", "c1")
		}, []announcement{given}},
		"replaced with the account's": {func(ctx context.Context, s *Service) error {
			return s.EnsureUserRole(ctx, "mona", cashier, "t1", "c1")
		}, []announcement{replaced, tillMoved}},
		"the same again": {func(ctx context.Context, s *Service) error {
			return s.EnsureUserRole(ctx, "mona", "manager", "t1", "c1")
		}, nil},
		"changed": {func(ctx context.Context, s *Service) error {
			_, err := s.UpdateUserRoleAssignment(ctx, authtypes.UpdateUserRoleAssignmentRequest{AssignmentID: "r1", RoleType: &cashier})
			return err
		}, []announcement{defaultCompanySet, replaced, tillMoved}},
		"kept to one branch": {func(ctx context.Context, s *Service) error {
			_, err := s.UpdateUserRoleAssignment(ctx, authtypes.UpdateUserRoleAssignmentRequest{AssignmentID: "r1", WarehouseIDs: &warehouses})
			return err
		}, []announcement{defaultCompanySet, {"entity.updated", "UserRole", "r1", events.RecordUpdated, ""}}},
		"ended": {func(ctx context.Context, s *Service) error {
			_, err := s.RevokeUserRole(ctx, authtypes.RevokeUserRoleRequest{AssignmentID: "r1"})
			return err
		}, []announcement{ended, tillMoved}},
		"ended with others": {func(ctx context.Context, s *Service) error {
			_, err := s.RevokeUserRoles(ctx, authtypes.RevokeUserRolesRequest{AssignmentIDs: []string{"r1"}})
			return err
		}, []announcement{ended, tillMoved}},
	} {
		t.Run(name, func(t *testing.T) {
			announced := recordAnnouncements(t)
			svc, repo, _ := roleMutationService(t)
			repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1"})
			repo.Seed("Warehouse", map[string]any{"id": "w1", "tenant_id": "t1", "company_id": "c1"})
			repo.Seed("UserRole", map[string]any{
				"id": "r1", "member_id": "mona", "tenant_id": "t1", "company_id": "c1",
				"role_type": "manager", "base_role_type": "manager", "status": "active", "is_active": true, "is_default": true,
			})
			repo.Seed("Employee", map[string]any{"id": "e1", "user_id": "mona", "tenant_id": "t1", "company_id": "c1", "pos_role": "manager"})
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "owner", Role: "tenant_admin"})
			if err := tc.change(ctx, svc); err != nil {
				t.Fatal(err)
			}
			got := announced()
			for i := range got {
				if got[i].change == events.RecordCreated && got[i].id != "r1" {
					got[i].id = ""
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("announced = %+v\nwant %+v", got, tc.want)
			}
		})
	}
}

// What a company's own role allows is worth a workflow's attention.
func TestACustomRoleIsAnnounced(t *testing.T) {
	announced := recordAnnouncements(t)
	svc, _ := rbacSvcWithRepo(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "admin-1", Role: "tenant_admin"})
	made, err := svc.CreateCustomRole(ctx, authtypes.CreateCustomRoleRequest{Name: "Store Lead", BaseRoleType: "manager"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateCustomRolePermissions(ctx, authtypes.UpdateCustomRolePermissionsRequest{
		RoleID: made.RoleID, Permissions: []authtypes.CustomRolePermissionEntry{{Resource: "sale", Action: "view", Granted: true}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteCustomRole(ctx, made.RoleID); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, a := range announced() {
		if a.record != "Role" || a.id != made.RoleID {
			t.Fatalf("announced %+v", a)
		}
		got = append(got, a.change)
	}
	if want := []string{events.RecordCreated, events.RecordUpdated, events.RecordDeleted}; !slices.Equal(got, want) {
		t.Fatalf("announced = %v, want %v", got, want)
	}
}
