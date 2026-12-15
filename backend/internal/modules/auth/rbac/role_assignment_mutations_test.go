package rbac

import (
	"context"
	"errors"
	"testing"
	"time"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type roleAuditRecord struct {
	id        string
	action    string
	tenantID  string
	companyID string
	payload   map[string]any
}

func roleMutationService(t *testing.T) (*Service, *testutil.MockEntityRepository, *[]roleAuditRecord) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	port := crud.NewCRUDPort(repo)
	audits := []roleAuditRecord{}
	svc := NewService(Deps{
		CRUD: userUpdateCRUD{CRUDPort: port, onUserUpdate: func(context.Context, string, map[string]any) {}},
		Users: &fakeUserRepo{
			findByID: activeUsersIn("t1"),
			getCompanyTenantID: func(ctx context.Context, companyID string) (string, error) {
				entity, err := port.Get(ctx, "Company", companyID)
				if err != nil || entity == nil {
					return "", err
				}
				return conv.AsString(entity["tenant_id"]), nil
			},
		},
		TxMgr: testutil.NoOpTxManager{},
		Audit: funcAuditWriter{write: func(ctx context.Context, _, id, action string, payload map[string]any) {
			audits = append(audits, roleAuditRecord{
				id: id, action: action,
				tenantID: logging.TenantIDFromContext(ctx), companyID: logging.CompanyIDFromContext(ctx),
				payload: payload,
			})
		}},
	})
	return svc, repo, &audits
}

func TestAssignUserRole_PendingElevationIsNeverActive(t *testing.T) {
	svc, repo, audits := roleMutationService(t)
	repo.Seed("UserRole", map[string]any{
		"id": "requester-admin", "auth_user_id": "requester", "tenant_id": "t1",
		"role_type": "tenant_admin", "status": "active", "is_active": true, "is_default": true,
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "requester", Role: "tenant_admin",
	})
	status := "pending"
	active := true
	makeDefault := true
	validFrom := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	expiresAt := time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)

	result, err := svc.AssignUserRole(ctx, authtypes.AssignUserRoleRequest{
		UserID: "target", RoleType: "tenant_admin", TenantID: "t1", Scope: "tenant",
		Status: &status, IsActive: &active, IsDefault: &makeDefault,
		ValidFrom: &validFrom, ExpiresAt: &expiresAt,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Data["status"] != "pending" || result.Data["is_active"] != false {
		t.Fatalf("pending assignment became effective: %#v", result.Data)
	}
	row, err := repo.Get(ctx, "UserRole", result.Data["assignment_id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if row["assigned_by"] != "requester" || row["valid_from"] == nil || row["expires_at"] == nil {
		t.Fatalf("server-owned or validity metadata missing: %#v", row)
	}
	if len(*audits) != 1 || (*audits)[0].action != "user_role.assigned" {
		t.Fatalf("audits=%v", *audits)
	}
}

func TestAssignUserRole_ActiveHierarchyViolationStillRejected(t *testing.T) {
	svc, _, _ := roleMutationService(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "tenant_admin",
	})
	status := "active"
	_, err := svc.AssignUserRole(ctx, authtypes.AssignUserRoleRequest{
		UserID: "target", RoleType: "tenant_admin", TenantID: "t1", CompanyID: "c1", Status: &status,
	})
	if err == nil {
		t.Fatal("expected equal-privilege active assignment to be rejected")
	}
}

func TestAssignUserRole_TenantScopeDoesNotInheritActiveCompany(t *testing.T) {
	svc, repo, _ := roleMutationService(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "platform_admin",
	})
	result, err := svc.AssignUserRole(ctx, authtypes.AssignUserRoleRequest{
		UserID: "target", RoleType: "tenant_admin", TenantID: "t1", Scope: "tenant",
	})
	if err != nil {
		t.Fatal(err)
	}
	row, err := repo.Get(ctx, "UserRole", result.Data["assignment_id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if row["company_id"] != nil && row["company_id"] != "" {
		t.Fatalf("tenant-wide assignment inherited company: %#v", row)
	}
}

func TestAssignUserRole_TenantScopeRejectsCompanyCaller(t *testing.T) {
	svc, _, _ := roleMutationService(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "company_admin",
	})
	if _, err := svc.AssignUserRole(ctx, authtypes.AssignUserRoleRequest{
		UserID: "target", RoleType: "cashier", TenantID: "t1", Scope: "tenant",
	}); err == nil {
		t.Fatal("expected company caller to be denied tenant-wide assignment")
	}
}

func TestAssignUserRoles_AppliesSelectedCompaniesInOneOuterTransaction(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company",
		map[string]any{"id": "c1", "tenant_id": "t1"},
		map[string]any{"id": "c2", "tenant_id": "t1"},
	)
	port := crud.NewCRUDPort(repo)
	txCalls := 0
	svc := NewService(Deps{
		CRUD: userUpdateCRUD{CRUDPort: port, onUserUpdate: func(context.Context, string, map[string]any) {}},
		Users: &fakeUserRepo{
			findByID: activeUsersIn("t1"),
			getCompanyTenantID: func(ctx context.Context, companyID string) (string, error) {
				entity, err := port.Get(ctx, "Company", companyID)
				if err != nil || entity == nil {
					return "", err
				}
				return conv.AsString(entity["tenant_id"]), nil
			},
		},
		TxMgr: funcTxManager{withTx: func(ctx context.Context, fn db.TxFunc) error {
			txCalls++
			return fn(ctx, nil)
		}},
		Audit: platformaudit.NullWriter{},
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "tenant_admin",
	})
	result, err := svc.AssignUserRoles(ctx, authtypes.AssignUserRolesRequest{Assignments: []authtypes.AssignUserRoleRequest{
		{UserID: "target", RoleType: "cashier", TenantID: "t1", CompanyID: "c1", Scope: "company"},
		{UserID: "target", RoleType: "cashier", TenantID: "t1", CompanyID: "c2", Scope: "company"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	items, ok := result.Data["items"].([]map[string]any)
	if !ok || len(items) != 2 || items[0]["company_id"] != "c1" || items[1]["company_id"] != "c2" {
		t.Fatalf("result=%#v", result.Data)
	}
	if txCalls != 1 {
		t.Fatalf("transaction calls=%d, want one outer transaction", txCalls)
	}
}

func TestAssignUserRoles_RejectsCompanyOutsideCallerTenant(t *testing.T) {
	svc, repo, audits := roleMutationService(t)
	repo.Seed("Company", map[string]any{"id": "foreign-company", "tenant_id": "t2"})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "tenant_admin",
	})
	_, err := svc.AssignUserRoles(ctx, authtypes.AssignUserRolesRequest{Assignments: []authtypes.AssignUserRoleRequest{{
		UserID: "target", RoleType: "cashier", TenantID: "t1", CompanyID: "foreign-company", Scope: "company",
	}}})
	if err == nil {
		t.Fatal("expected foreign-tenant company assignment to be rejected")
	}
	if len(*audits) != 0 {
		t.Fatalf("foreign-tenant attempt emitted audits: %#v", *audits)
	}
}

func TestAssignUserRole_ProtectsSoleTenantAdminFromScheduledReplacement(t *testing.T) {
	svc, repo, _ := roleMutationService(t)
	repo.Seed("UserRole", map[string]any{
		"id": "only-admin", "auth_user_id": "target", "tenant_id": "t1",
		"role_type": "tenant_admin", "status": "active", "is_active": true, "is_default": true,
	})
	start := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", UserID: "platform", Role: "platform_admin",
	})
	if _, err := svc.AssignUserRole(ctx, authtypes.AssignUserRoleRequest{
		UserID: "target", RoleType: "tenant_admin", TenantID: "t1", Scope: "tenant", ValidFrom: &start,
	}); err == nil {
		t.Fatal("expected continuity protection for scheduled replacement")
	}
	row, _ := repo.Get(ctx, "UserRole", "only-admin")
	if row["valid_from"] != nil {
		t.Fatalf("sole administrator was replaced with a future assignment: %#v", row)
	}
}

func TestUpdateUserRoleAssignment_ActivationEnforcesHierarchy(t *testing.T) {
	svc, repo, _ := roleMutationService(t)
	repo.Seed("UserRole", map[string]any{
		"id": "pending-admin", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
		"role_type": "tenant_admin", "status": "pending", "is_active": false,
	})
	status := "active"
	active := true
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "tenant_admin",
	})
	_, err := svc.UpdateUserRoleAssignment(ctx, authtypes.UpdateUserRoleAssignmentRequest{
		AssignmentID: "pending-admin", Status: &status, IsActive: &active,
	})
	if err == nil {
		t.Fatal("expected activation hierarchy violation")
	}
	row, _ := repo.Get(ctx, "UserRole", "pending-admin")
	if row["status"] != "pending" || row["is_active"] != false {
		t.Fatalf("rejected activation mutated row: %#v", row)
	}
}

func TestRevokeUserRole_ProtectsLastActiveTenantAdmin(t *testing.T) {
	svc, repo, _ := roleMutationService(t)
	repo.Seed("UserRole", map[string]any{
		"id": "only-admin", "auth_user_id": "admin-1", "tenant_id": "t1",
		"role_type": "tenant_admin", "status": "active", "is_active": true, "is_default": true,
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", UserID: "platform", Role: "platform_admin",
	})
	if _, err := svc.RevokeUserRole(ctx, authtypes.RevokeUserRoleRequest{AssignmentID: "only-admin"}); err == nil {
		t.Fatal("expected last tenant administrator protection")
	}
	row, _ := repo.Get(ctx, "UserRole", "only-admin")
	if row["is_active"] != true {
		t.Fatalf("last admin was revoked: %#v", row)
	}
}

func TestUpdateUserRoleAssignment_RejectsExpiryOnSoleTenantAdmin(t *testing.T) {
	svc, repo, _ := roleMutationService(t)
	repo.Seed("UserRole", map[string]any{
		"id": "only-admin", "auth_user_id": "admin-1", "tenant_id": "t1",
		"role_type": "tenant_admin", "status": "active", "is_active": true, "is_default": true,
	})
	expiresAt := time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", UserID: "platform", Role: "platform_admin",
	})
	if _, err := svc.UpdateUserRoleAssignment(ctx, authtypes.UpdateUserRoleAssignmentRequest{
		AssignmentID: "only-admin", ExpiresAt: &expiresAt,
	}); err == nil {
		t.Fatal("expected tenant administrator continuity protection")
	}
	row, _ := repo.Get(ctx, "UserRole", "only-admin")
	if row["expires_at"] != nil {
		t.Fatalf("sole admin was scheduled to expire: %#v", row)
	}
}

func TestRevokeUserRole_PromotesAnotherDefaultAndAudits(t *testing.T) {
	svc, repo, audits := roleMutationService(t)
	repo.Seed("UserRole",
		map[string]any{
			"id": "default-role", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
			"role_type": "manager", "status": "active", "is_active": true, "is_default": true,
		},
		map[string]any{
			"id": "other-role", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c2",
			"role_type": "cashier", "status": "active", "is_active": true, "is_default": false,
		},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", UserID: "caller", Role: "tenant_admin",
	})
	result, err := svc.RevokeUserRole(ctx, authtypes.RevokeUserRoleRequest{AssignmentID: "default-role"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Data["status"] != "revoked" || result.Data["is_active"] != false {
		t.Fatalf("result=%#v", result.Data)
	}
	other, _ := repo.Get(ctx, "UserRole", "other-role")
	if other["is_default"] != true {
		t.Fatalf("another active role was not promoted: %#v", other)
	}
	if len(*audits) != 2 || (*audits)[0].action != "user_role.default_updated" || (*audits)[1].action != "user_role.revoked" {
		t.Fatalf("audits=%v", *audits)
	}
	previous, ok := (*audits)[1].payload["previous"].(map[string]any)
	if !ok || previous["status"] != "active" || previous["is_active"] != true {
		t.Fatalf("revoke audit omitted previous assignment: %#v", (*audits)[1].payload)
	}
	defaultPrevious, ok := (*audits)[0].payload["previous"].(map[string]any)
	if !ok || defaultPrevious["is_default"] != false {
		t.Fatalf("default audit omitted previous assignment: %#v", (*audits)[0].payload)
	}
}

func TestRevokeUserRoles_AtomicallyRejectsCrossCompanySet(t *testing.T) {
	svc, repo, audits := roleMutationService(t)
	repo.Seed("UserRole",
		map[string]any{
			"id": "company-one", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
			"role_type": "cashier", "status": "active", "is_active": true,
		},
		map[string]any{
			"id": "company-two", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c2",
			"role_type": "cashier", "status": "active", "is_active": true,
		},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "company-admin", Role: "company_admin",
	})
	_, err := svc.RevokeUserRoles(ctx, authtypes.RevokeUserRolesRequest{
		AssignmentIDs: []string{"company-one", "company-two"},
	})
	if err == nil {
		t.Fatal("expected cross-company assignment set to be rejected")
	}
	first, _ := repo.Get(ctx, "UserRole", "company-one")
	if !userRoleAdministrativelyActive(first) || len(*audits) != 0 {
		t.Fatalf("mutation occurred before complete authorization: row=%#v audits=%#v", first, *audits)
	}
}

func TestRevokeUserRoles_TenantAdminRevokesAuthorizedSet(t *testing.T) {
	svc, repo, audits := roleMutationService(t)
	repo.Seed("UserRole",
		map[string]any{
			"id": "company-one", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
			"role_type": "manager", "status": "active", "is_active": true, "is_default": true,
		},
		map[string]any{
			"id": "company-two", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c2",
			"role_type": "cashier", "status": "active", "is_active": true,
		},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "tenant-admin", Role: "tenant_admin",
	})
	result, err := svc.RevokeUserRoles(ctx, authtypes.RevokeUserRolesRequest{
		AssignmentIDs: []string{"company-one", "company-two"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Data["count"] != 2 || len(*audits) < 2 {
		t.Fatalf("result=%#v audits=%#v", result.Data, *audits)
	}
	for _, id := range []string{"company-one", "company-two"} {
		row, _ := repo.Get(ctx, "UserRole", id)
		if userRoleAdministrativelyActive(row) || normalizeAssignmentStatus(conv.AsString(row["status"])) != "revoked" {
			t.Fatalf("assignment %s was not revoked: %#v", id, row)
		}
	}
}

func TestRevokeUserRoles_NeutralizesPendingFutureAndInactiveAssignments(t *testing.T) {
	svc, repo, audits := roleMutationService(t)
	repo.Seed("UserRole",
		map[string]any{
			"id": "pending", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
			"role_type": "cashier", "status": "pending", "is_active": false, "is_default": true,
		},
		map[string]any{
			"id": "future", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
			"role_type": "viewer", "status": "active", "is_active": true, "is_default": false,
			"valid_from": time.Now().Add(time.Hour).UTC(),
		},
		map[string]any{
			"id": "inactive", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
			"role_type": "viewer", "status": "inactive", "is_active": false, "is_default": false,
		},
		map[string]any{
			"id": "rejected", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
			"role_type": "viewer", "status": "rejected", "is_active": false, "is_default": false,
		},
		map[string]any{
			"id": "expired", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
			"role_type": "viewer", "status": "active", "is_active": true, "is_default": false,
			"expires_at": time.Now().Add(-time.Hour).UTC(),
		},
		map[string]any{
			"id": "already-revoked", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
			"role_type": "viewer", "status": "revoked", "is_active": false, "is_default": false,
		},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "tenant-admin", Role: "tenant_admin",
	})
	result, err := svc.RevokeUserRoles(ctx, authtypes.RevokeUserRolesRequest{
		AssignmentIDs: []string{"pending", "future", "inactive", "rejected", "expired", "already-revoked"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Data["count"] != 5 {
		t.Fatalf("count=%v, want 5 newly revoked assignments", result.Data["count"])
	}
	for _, id := range []string{"pending", "future", "inactive", "rejected", "expired", "already-revoked"} {
		row, _ := repo.Get(ctx, "UserRole", id)
		if row["status"] != "revoked" || conv.ToBool(row["is_active"]) || conv.ToBool(row["is_default"]) {
			t.Fatalf("assignment %s retained future authority: %#v", id, row)
		}
	}
	if len(*audits) != 5 {
		t.Fatalf("audits=%d, want one for each newly revoked assignment", len(*audits))
	}
}

func TestRevokeUserRoles_RejectsTenantWideRowForCompanyAdminBeforeMutation(t *testing.T) {
	svc, repo, _ := roleMutationService(t)
	repo.Seed("UserRole",
		map[string]any{
			"id": "company-role", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
			"role_type": "cashier", "status": "active", "is_active": true,
		},
		map[string]any{
			"id": "tenant-role", "auth_user_id": "target", "tenant_id": "t1",
			"role_type": "tenant_admin", "status": "active", "is_active": true,
		},
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "company-admin", Role: "company_admin",
	})
	_, err := svc.RevokeUserRoles(ctx, authtypes.RevokeUserRolesRequest{
		AssignmentIDs: []string{"company-role", "tenant-role"},
	})
	if err == nil {
		t.Fatal("expected tenant-wide role to be hidden from company admin")
	}
	companyRole, _ := repo.Get(ctx, "UserRole", "company-role")
	if !userRoleAdministrativelyActive(companyRole) {
		t.Fatal("company role changed before complete set authorization")
	}
}

func TestUpdateUserRoleAssignment_DefaultIsAtomicAndScoped(t *testing.T) {
	svc, repo, _ := roleMutationService(t)
	repo.Seed("UserRole",
		map[string]any{
			"id": "old-default", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
			"role_type": "manager", "status": "active", "is_active": true, "is_default": true,
		},
		map[string]any{
			"id": "new-default", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c2",
			"role_type": "cashier", "status": "active", "is_active": true, "is_default": false,
		},
	)
	makeDefault := true
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "caller", Role: "tenant_admin"})
	if _, err := svc.UpdateUserRoleAssignment(ctx, authtypes.UpdateUserRoleAssignmentRequest{
		AssignmentID: "new-default", IsDefault: &makeDefault,
	}); err != nil {
		t.Fatal(err)
	}
	old, _ := repo.Get(ctx, "UserRole", "old-default")
	updated, _ := repo.Get(ctx, "UserRole", "new-default")
	if old["is_default"] != false || updated["is_default"] != true {
		t.Fatalf("defaults old=%#v new=%#v", old, updated)
	}
}

func TestUpdateUserRoleAssignment_DefaultSyncsUserLandingCompanyInsideTransaction(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("UserRole",
		map[string]any{
			"id": "old-default", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
			"role_type": "manager", "status": "active", "is_active": true, "is_default": true,
		},
		map[string]any{
			"id": "new-default", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c2",
			"role_type": "cashier", "status": "active", "is_active": true, "is_default": false,
		},
	)
	port := crud.NewCRUDPort(repo)
	inTransaction := false
	var syncedUserID, syncedTenantID, syncedCompanyID string
	svc := NewService(Deps{
		CRUD: userUpdateCRUD{CRUDPort: port, onUserUpdate: func(_ context.Context, userID string, payload map[string]any) {
			if !inTransaction {
				t.Fatal("user landing company was synchronized outside the role mutation transaction")
			}
			syncedUserID, syncedCompanyID = userID, conv.AsString(payload["default_company_id"])
			syncedTenantID = conv.AsString(payload["default_tenant_id"])
		}},
		Users: &fakeUserRepo{findByID: activeUsersIn("t1")},
		TxMgr: funcTxManager{withTx: func(ctx context.Context, fn db.TxFunc) error {
			inTransaction = true
			defer func() { inTransaction = false }()
			return fn(ctx, nil)
		}},
		Audit: platformaudit.NullWriter{},
	})
	makeDefault := true
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "caller", Role: "tenant_admin"})
	if _, err := svc.UpdateUserRoleAssignment(ctx, authtypes.UpdateUserRoleAssignmentRequest{
		AssignmentID: "new-default", IsDefault: &makeDefault,
	}); err != nil {
		t.Fatal(err)
	}
	if syncedUserID != "target" || syncedTenantID != "t1" || syncedCompanyID != "c2" {
		t.Fatalf("synced user/tenant/company=%q/%q/%q, want target/t1/c2", syncedUserID, syncedTenantID, syncedCompanyID)
	}
}

func TestUpdateUserRoleAssignment_TenantWideDefaultSyncsDeterministicLandingCompany(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("UserRole",
		map[string]any{
			"id": "tenant-default", "auth_user_id": "target", "tenant_id": "t1",
			"role_type": "tenant_admin", "status": "active", "is_active": true, "is_default": false,
		},
		map[string]any{
			"id": "company-two", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c2",
			"role_type": "cashier", "status": "active", "is_active": true, "is_default": false,
		},
		map[string]any{
			"id": "company-one", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
			"role_type": "cashier", "status": "active", "is_active": true, "is_default": false,
		},
	)
	port := crud.NewCRUDPort(repo)
	var syncedCompanyID string
	svc := NewService(Deps{
		CRUD: userUpdateCRUD{CRUDPort: port, onUserUpdate: func(_ context.Context, _ string, payload map[string]any) {
			syncedCompanyID = conv.AsString(payload["default_company_id"])
		}},
		Users: &fakeUserRepo{findByID: activeUsersIn("t1")},
		TxMgr: testutil.NoOpTxManager{},
		Audit: platformaudit.NullWriter{},
	})
	makeDefault := true
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "platform", Role: "platform_admin"})
	if _, err := svc.UpdateUserRoleAssignment(ctx, authtypes.UpdateUserRoleAssignmentRequest{
		AssignmentID: "tenant-default", IsDefault: &makeDefault,
	}); err != nil {
		t.Fatal(err)
	}
	if syncedCompanyID != "c1" {
		t.Fatalf("synced company=%q, want deterministic c1", syncedCompanyID)
	}
}

func TestUpdateUserRoleAssignment_CompanyAdminCannotChangeTenantDefault(t *testing.T) {
	svc, repo, _ := roleMutationService(t)
	repo.Seed("UserRole", map[string]any{
		"id": "assignment", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
		"role_type": "cashier", "status": "active", "is_active": true, "is_default": false,
	})
	makeDefault := true
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "company_admin",
	})
	if _, err := svc.UpdateUserRoleAssignment(ctx, authtypes.UpdateUserRoleAssignmentRequest{
		AssignmentID: "assignment", IsDefault: &makeDefault,
	}); err == nil {
		t.Fatal("expected company-scoped caller to be denied a tenant-wide default change")
	}
	row, _ := repo.Get(ctx, "UserRole", "assignment")
	if row["is_default"] != false {
		t.Fatalf("default changed despite denial: %#v", row)
	}
}

func TestUpdateUserRoleAssignment_ExactRoleEditValidatesCustomRole(t *testing.T) {
	svc, repo, _ := roleMutationService(t)
	repo.Seed("Role", map[string]any{
		"id": "custom-cashier", "tenant_id": "t1", "company_id": "c1",
		"base_role_type": "cashier", "is_active": true,
	})
	repo.Seed("UserRole", map[string]any{
		"id": "assignment", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
		"role_type": "manager", "status": "active", "is_active": true, "is_default": true,
	})
	roleType := "cashier"
	roleID := "custom-cashier"
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "tenant_admin",
	})
	result, err := svc.UpdateUserRoleAssignment(ctx, authtypes.UpdateUserRoleAssignmentRequest{
		AssignmentID: "assignment", RoleType: &roleType, RoleID: &roleID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Data["role_type"] != "cashier" || result.Data["role_id"] != "custom-cashier" {
		t.Fatalf("result=%#v", result.Data)
	}
}

func TestUpdateUserRoleAssignment_RejectsCrossCompanyMutation(t *testing.T) {
	svc, repo, _ := roleMutationService(t)
	repo.Seed("UserRole", map[string]any{
		"id": "other-company", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c2",
		"role_type": "cashier", "status": "active", "is_active": true,
	})
	inactive := false
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "company_admin",
	})
	if _, err := svc.UpdateUserRoleAssignment(ctx, authtypes.UpdateUserRoleAssignmentRequest{
		AssignmentID: "other-company", IsActive: &inactive,
	}); err == nil {
		t.Fatal("expected cross-company assignment to be hidden")
	}
}

func TestUpdateUserRoleAssignment_AuditsTargetCompanyScope(t *testing.T) {
	svc, repo, audits := roleMutationService(t)
	repo.Seed("UserRole", map[string]any{
		"id": "other-company", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c2",
		"role_type": "cashier", "status": "active", "is_active": true,
	})
	inactive := false
	ctx := logging.WithCompanyID(tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "tenant_admin",
	}), "c1")
	if _, err := svc.UpdateUserRoleAssignment(ctx, authtypes.UpdateUserRoleAssignmentRequest{
		AssignmentID: "other-company", IsActive: &inactive,
	}); err != nil {
		t.Fatal(err)
	}
	if len(*audits) != 1 || (*audits)[0].tenantID != "t1" || (*audits)[0].companyID != "c2" {
		t.Fatalf("audit scope=%#v, want tenant t1 company c2", *audits)
	}
}

func TestUserRoleAssignmentActive_RequiresActiveStatusAndValidityWindow(t *testing.T) {
	now := time.Now().UTC()
	cases := []struct {
		name string
		row  map[string]any
		want bool
	}{

		{name: "pending", row: map[string]any{"is_active": true, "status": "pending"}, want: false},
		{name: "rejected", row: map[string]any{"is_active": true, "status": "rejected"}, want: false},
		{name: "future", row: map[string]any{"is_active": true, "status": "active", "valid_from": now.Add(time.Hour)}, want: false},
		{name: "expired", row: map[string]any{"is_active": true, "status": "active", "expires_at": now.Add(-time.Hour)}, want: false},
		{name: "in window", row: map[string]any{
			"is_active": true, "status": "active", "valid_from": now.Add(-time.Hour), "expires_at": now.Add(time.Hour),
		}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := userRoleAssignmentActiveAt(tc.row, now); got != tc.want {
				t.Fatalf("active=%v, want %v", got, tc.want)
			}
		})
	}
}

func TestAssignUserRole_RejectsInvalidValidityWindow(t *testing.T) {
	svc, _, _ := roleMutationService(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "tenant_admin",
	})
	start := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	end := time.Now().UTC().Format(time.RFC3339)
	_, err := svc.AssignUserRole(ctx, authtypes.AssignUserRoleRequest{
		UserID: "target", RoleType: "cashier", TenantID: "t1", CompanyID: "c1",
		ValidFrom: &start, ExpiresAt: &end,
	})
	if err == nil {
		t.Fatal("expected invalid assignment window to be rejected")
	}
}

func TestUpdateUserRoleAssignment_NonActiveStatusesClearDefault(t *testing.T) {
	for _, status := range []string{"inactive", "pending", "rejected", "revoked", "expired"} {
		t.Run(status, func(t *testing.T) {
			svc, repo, _ := roleMutationService(t)
			repo.Seed("UserRole", map[string]any{
				"id": "assignment", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
				"role_type": "cashier", "status": "active", "is_active": true, "is_default": true,
			})
			ctx := tenant.WithScope(context.Background(), tenant.Scope{
				TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "tenant_admin",
			})
			result, err := svc.UpdateUserRoleAssignment(ctx, authtypes.UpdateUserRoleAssignmentRequest{
				AssignmentID: "assignment", Status: &status,
			})
			if err != nil {
				t.Fatal(err)
			}
			if result.Data["is_active"] != false || result.Data["is_default"] != false || result.Data["status"] != status {
				t.Fatalf("non-active assignment retained authority/default: %#v", result.Data)
			}
		})
	}
}

func TestAssignUserRole_RejectsAlreadyExpiredActiveGrant(t *testing.T) {
	svc, _, _ := roleMutationService(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "tenant_admin",
	})
	expiresAt := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	if _, err := svc.AssignUserRole(ctx, authtypes.AssignUserRoleRequest{
		UserID: "target", RoleType: "cashier", TenantID: "t1", CompanyID: "c1", Scope: "company",
		ExpiresAt: &expiresAt,
	}); err == nil {
		t.Fatal("expected already-expired active assignment to be rejected")
	}
}

func TestAssignUserRole_RejectsFutureDefault(t *testing.T) {
	svc, _, _ := roleMutationService(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "tenant_admin",
	})
	validFrom := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	makeDefault := true
	if _, err := svc.AssignUserRole(ctx, authtypes.AssignUserRoleRequest{
		UserID: "target", RoleType: "cashier", TenantID: "t1", CompanyID: "c1", Scope: "company",
		ValidFrom: &validFrom, IsDefault: &makeDefault,
	}); err == nil {
		t.Fatal("expected future assignment to be rejected as current default")
	}
}

func TestUpdateUserRoleAssignment_SchedulingDefaultPromotesEffectiveFallback(t *testing.T) {
	svc, repo, _ := roleMutationService(t)
	repo.Seed("UserRole",
		map[string]any{
			"id": "scheduled", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
			"role_type": "cashier", "status": "active", "is_active": true, "is_default": true,
		},
		map[string]any{
			"id": "fallback", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
			"role_type": "viewer", "status": "active", "is_active": true, "is_default": false,
		},
	)
	validFrom := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "tenant_admin",
	})
	if _, err := svc.UpdateUserRoleAssignment(ctx, authtypes.UpdateUserRoleAssignmentRequest{
		AssignmentID: "scheduled", ValidFrom: &validFrom,
	}); err != nil {
		t.Fatal(err)
	}
	scheduled, _ := repo.Get(ctx, "UserRole", "scheduled")
	fallback, _ := repo.Get(ctx, "UserRole", "fallback")
	if scheduled["is_default"] != false || fallback["is_default"] != true {
		t.Fatalf("scheduled/default invariant not preserved: scheduled=%#v fallback=%#v", scheduled, fallback)
	}
}

func TestAssignUserRole_RejectsNonContinuousSoleTenantAdmin(t *testing.T) {
	tests := []struct {
		name      string
		validFrom *string
		expiresAt *string
	}{
		{name: "future", validFrom: assignmentTimestampPtr(time.Now().Add(time.Hour))},
		{name: "expiring", expiresAt: assignmentTimestampPtr(time.Now().Add(time.Hour))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo, _ := roleMutationService(t)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{
				TenantID: "t1", UserID: "platform", Role: "platform_admin",
			})
			if _, err := svc.AssignUserRole(ctx, authtypes.AssignUserRoleRequest{
				UserID: "target", RoleType: "tenant_admin", TenantID: "t1", Scope: "tenant",
				ValidFrom: tt.validFrom, ExpiresAt: tt.expiresAt,
			}); err == nil {
				t.Fatal("expected tenant administrator continuity protection")
			}
			rows, _, err := repo.List(ctx, "UserRole", map[string]any{"tenant_id": "t1"}, 10, 0)
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != 0 {
				t.Fatalf("non-continuous tenant administrator persisted: %#v", rows)
			}
		})
	}
}

func TestUpdateUserRoleAssignment_EnforcesRoleScopeParity(t *testing.T) {
	svc, repo, _ := roleMutationService(t)
	repo.Seed("UserRole", map[string]any{
		"id": "assignment", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
		"role_type": "cashier", "status": "active", "is_active": true,
	})
	tenantAdmin := "tenant_admin"
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "platform", Role: "platform_admin"})
	if _, err := svc.UpdateUserRoleAssignment(ctx, authtypes.UpdateUserRoleAssignmentRequest{
		AssignmentID: "assignment", RoleType: &tenantAdmin,
	}); err == nil {
		t.Fatal("expected company-scoped tenant_admin update to be rejected")
	}
}

func TestUpdateUserRoleAssignment_CompanyAdminCanDeactivateAndPreserveDefault(t *testing.T) {
	svc, repo, _ := roleMutationService(t)
	repo.Seed("UserRole",
		map[string]any{
			"id": "old-default", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
			"role_type": "cashier", "status": "active", "is_active": true, "is_default": true,
		},
		map[string]any{
			"id": "fallback", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
			"role_type": "viewer", "status": "active", "is_active": true, "is_default": false,
		},
	)
	inactive := false
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "company-admin", Role: "company_admin",
	})
	if _, err := svc.UpdateUserRoleAssignment(ctx, authtypes.UpdateUserRoleAssignmentRequest{
		AssignmentID: "old-default", IsActive: &inactive,
	}); err != nil {
		t.Fatal(err)
	}
	fallback, _ := repo.Get(ctx, "UserRole", "fallback")
	if fallback["is_default"] != true {
		t.Fatalf("authorized invariant fallback was not promoted: %#v", fallback)
	}
}

func TestAssignUserRoles_DoesNotEmitSideEffectsBeforeCommit(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	port := crud.NewCRUDPort(repo)
	audits := 0
	svc := NewService(Deps{
		CRUD: port,
		Users: &fakeUserRepo{findByID: func(_ context.Context, userID string) (*authtypes.User, error) {
			if userID == "bad-target" {
				return nil, errors.New("lookup failed")
			}
			return &authtypes.User{ID: userID, TenantID: "t1", Status: "active"}, nil
		}},
		TxMgr: testutil.NoOpTxManager{},
		Audit: funcAuditWriter{write: func(context.Context, string, string, string, map[string]any) {
			audits++
		}},
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "tenant_admin",
	})
	_, err := svc.AssignUserRoles(ctx, authtypes.AssignUserRolesRequest{Assignments: []authtypes.AssignUserRoleRequest{
		{UserID: "good-target", RoleType: "cashier", TenantID: "t1", CompanyID: "c1", Scope: "company"},
		{UserID: "bad-target", RoleType: "cashier", TenantID: "t1", CompanyID: "c1", Scope: "company"},
	}})
	if err == nil {
		t.Fatal("expected bulk transaction failure")
	}
	if audits != 0 {
		t.Fatalf("emitted %d audit side effects before failed transaction committed", audits)
	}
}

func TestRoleChange_BaseRoleTypeFollowsRoleType(t *testing.T) {
	// An invitation or tenant provisioning stores base_role_type next to
	// role_type, and sign-in reads it first.
	seed := map[string]any{
		"id": "assignment", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
		"role_type": "manager", "base_role_type": "manager", "status": "active", "is_active": true, "is_default": true,
	}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "caller", Role: "tenant_admin",
	})
	cashier := "cashier"
	for name, change := range map[string]func(*Service) error{
		"update": func(svc *Service) error {
			_, err := svc.UpdateUserRoleAssignment(ctx, authtypes.UpdateUserRoleAssignmentRequest{
				AssignmentID: "assignment", RoleType: &cashier,
			})
			return err
		},
		"assign": func(svc *Service) error {
			_, err := svc.AssignUserRole(ctx, authtypes.AssignUserRoleRequest{
				UserID: "target", RoleType: "cashier", TenantID: "t1", CompanyID: "c1",
			})
			return err
		},
		"ensure": func(svc *Service) error {
			return svc.EnsureUserRole(ctx, "target", "cashier", "t1", "c1")
		},
	} {
		t.Run(name, func(t *testing.T) {
			svc, repo, _ := roleMutationService(t)
			repo.Seed("UserRole", seed)
			if err := change(svc); err != nil {
				t.Fatal(err)
			}
			row, _ := repo.Get(ctx, "UserRole", "assignment")
			if row["role_type"] != "cashier" || row["base_role_type"] != "cashier" {
				t.Fatalf("demoted assignment kept the old base role: %#v", row)
			}
		})
	}
}

func TestRevokeUserRole_ScheduledGrantNeedsTheRankOfAnActiveOne(t *testing.T) {
	svc, repo, _ := roleMutationService(t)
	repo.Seed("UserRole", map[string]any{
		"id": "scheduled-admin", "auth_user_id": "target", "tenant_id": "t1", "company_id": "c1",
		"role_type": "company_admin", "status": "active", "is_active": true,
		"valid_from": time.Now().Add(time.Hour).UTC(),
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "manager", Role: "manager",
	})
	if _, err := svc.RevokeUserRole(ctx, authtypes.RevokeUserRoleRequest{AssignmentID: "scheduled-admin"}); !errors.Is(err, authtypes.ErrCannotAssignRole) {
		t.Fatalf("manager cancelled a scheduled company_admin grant: err=%v", err)
	}
	if _, err := svc.RevokeUserRoles(ctx, authtypes.RevokeUserRolesRequest{
		AssignmentIDs: []string{"scheduled-admin"},
	}); !errors.Is(err, authtypes.ErrCannotAssignRole) {
		t.Fatalf("manager cancelled a scheduled company_admin grant in bulk: err=%v", err)
	}
	row, _ := repo.Get(ctx, "UserRole", "scheduled-admin")
	if !userRoleAdministrativelyActive(row) {
		t.Fatalf("scheduled grant was revoked: %#v", row)
	}
}

func TestRoleAssignment_CompanyCallerLeavesDefaultHeldInAnotherCompany(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("UserRole",
		map[string]any{
			"id": "staff-other-company", "auth_user_id": "staff", "tenant_id": "t1", "company_id": "c2",
			"role_type": "cashier", "status": "active", "is_active": true, "is_default": true,
		},
		map[string]any{
			"id": "staff-own-company", "auth_user_id": "staff", "tenant_id": "t1", "company_id": "c1",
			"role_type": "cashier", "status": "active", "is_active": true, "is_default": false,
		},
		map[string]any{
			"id": "newcomer-other-company", "auth_user_id": "newcomer", "tenant_id": "t1", "company_id": "c2",
			"role_type": "cashier", "status": "active", "is_active": true, "is_default": true,
		},
	)
	svc := NewService(Deps{
		CRUD: repositoryRoleRows{CRUDPort: userUpdateCRUD{
			CRUDPort: crud.NewCRUDPort(repo), onUserUpdate: func(context.Context, string, map[string]any) {},
		}},
		Users: &fakeUserRepo{findByID: activeUsersIn("t1")},
		TxMgr: testutil.NoOpTxManager{},
		Audit: platformaudit.NullWriter{},
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "company-admin", Role: "company_admin",
	})

	supervisor := "supervisor"
	if _, err := svc.UpdateUserRoleAssignment(ctx, authtypes.UpdateUserRoleAssignmentRequest{
		AssignmentID: "staff-own-company", RoleType: &supervisor,
	}); err != nil {
		t.Fatalf("edit of own-company assignment: %v", err)
	}
	assigned, err := svc.AssignUserRole(ctx, authtypes.AssignUserRoleRequest{
		UserID: "newcomer", RoleType: "cashier", TenantID: "t1", CompanyID: "c1",
	})
	if err != nil {
		t.Fatalf("assignment in own company: %v", err)
	}

	for id, wantDefault := range map[string]bool{
		"staff-other-company": true, "staff-own-company": false,
		"newcomer-other-company": true, conv.AsString(assigned.Data["assignment_id"]): false,
	} {
		row, getErr := repo.Get(ctx, "UserRole", id)
		if getErr != nil {
			t.Fatal(getErr)
		}
		if conv.ToBool(row["is_default"]) != wantDefault {
			t.Fatalf("assignment %s is_default=%v, want %v", id, row["is_default"], wantDefault)
		}
	}
}

func assignmentTimestampPtr(value time.Time) *string {
	formatted := value.UTC().Format(time.RFC3339)
	return &formatted
}
