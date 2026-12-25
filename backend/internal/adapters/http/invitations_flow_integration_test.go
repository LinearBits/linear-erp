//go:build integration

package http_test

import (
	"context"
	"slices"
	"testing"
	"time"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/auth"
	authcapabilities "github.com/LinearBits/linear-erp/internal/modules/auth/capabilities"
	invrepo "github.com/LinearBits/linear-erp/internal/modules/invitations/repository"
	invservice "github.com/LinearBits/linear-erp/internal/modules/invitations/service"
	invtypes "github.com/LinearBits/linear-erp/internal/modules/invitations/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestInvitationsAcceptFlow invites an account of the inviting tenant and one
// of another tenant, and accepts from an anonymous, tenant-less request, all
// as the RLS-bound database role the server uses: the first is granted the
// company, the second is refused (an account belongs to one tenant).
func TestInvitationsAcceptFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	admin, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantB, companyB := ensureFlowIntegrationFixtures(ctx, t, admin)
	testutil.SeedFlowAPIKeyUser(ctx, t, admin, tenantB)
	inviterRoleID := uuid.NewString()
	if _, err := admin.Exec(ctx, `INSERT INTO user_roles (id, tenant_id, company_id, member_id, role_type, status, is_active)
		VALUES ($1, $2, $3, $4, 'company_admin', 'active', true)`, inviterRoleID, tenantB, companyB, testutil.FlowAPIKeyUserID); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(context.Background(), `DELETE FROM user_roles WHERE id = $1`, inviterRoleID)

	tenantA := uuid.NewString()
	userID := uuid.NewString()
	addr := "invite-flow-" + userID + "@example.com"
	outsiderID := uuid.NewString()
	outsiderAddr := "invite-flow-" + outsiderID + "@example.com"
	newAddr := "new-" + addr
	hash, err := bcrypt.GenerateFromPassword([]byte("Current1234!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'invite flow tenant')`, tenantA); err != nil {
		t.Fatal(err)
	}
	for id, meta := range map[string]struct{ tenant, email string }{
		userID:     {tenantB, addr},
		outsiderID: {tenantA, outsiderAddr},
	} {
		if _, err := admin.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, password_hash, status) VALUES ($1, $2, $3, $4, 'active')`,
			id, meta.tenant, meta.email, string(hash)); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		bg := context.Background()
		addrs := []string{addr, outsiderAddr, newAddr}
		_, _ = admin.Exec(bg, `DELETE FROM user_roles WHERE member_id IN (SELECT id FROM workspace_members WHERE email = ANY($1))`, addrs)
		_, _ = admin.Exec(bg, `DELETE FROM company_invitations WHERE email = ANY($1)`, addrs)
		_, _ = admin.Exec(bg, `DELETE FROM employees WHERE id IN (SELECT employee_id FROM workspace_members WHERE email = $1)`, newAddr)
		_, _ = admin.Exec(bg, `DELETE FROM workspace_members WHERE email = ANY($1)`, addrs)
		_, _ = admin.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantA)
	})

	pool := testutil.OpenIntegrationRLSDBPool(t, ctx)
	txMgr := postgres.NewTxManager(pool)
	userRepo := authrepo.NewUserRepository(pool)
	crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool))
	authSvc := auth.NewServices(httpTestDepsWith(crudPort,
		pluginkit.ServiceDeps{DB: pool, TxMgr: txMgr, Config: testutil.Config()}), userRepo)
	svc := invservice.NewService(
		invrepo.NewRepository(pool),
		authcapabilities.NewUserWritePort(userRepo, authSvc.Users, authSvc.Credentials, authSvc.RBAC),
		txMgr,
		nil,
		"app.example.com",
	).WithInviterAuthorization(authcapabilities.NewAuthorizationPort(crudPort, authcapabilities.NewAuthcorePermissionEngine()))

	adminCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantB, UserID: testutil.FlowAPIKeyUserID, Role: "company_admin"})
	inv, err := svc.CreateInvitation(adminCtx, invservice.CreateInvitationInput{Email: addr, Role: "cashier", CompanyID: companyB})
	if err != nil {
		t.Fatalf("create invitation: %v", err)
	}
	var stored string
	if err := admin.QueryRow(ctx, `SELECT token_hash FROM company_invitations WHERE id = $1`, inv.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != invrepo.TokenHash(inv.Token) {
		t.Fatal("the invitation token is not stored as its hash")
	}

	anon := context.Background()
	if _, err := admin.Exec(ctx, `UPDATE company_invitations SET expires_at=now()-interval '1 hour' WHERE id=$1`, inv.ID); err != nil {
		t.Fatal(err)
	}
	for _, includeExpired := range []bool{false, true} {
		list, err := svc.ListByCompany(adminCtx, companyB, includeExpired)
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(list, func(row invtypes.Invitation) bool { return row.ID == inv.ID }) != includeExpired {
			t.Fatalf("expired invitation visibility with include_expired=%v", includeExpired)
		}
	}
	oldToken := inv.Token
	inv, err = svc.ResendInvitation(adminCtx, inv.ID, companyB)
	if err != nil {
		t.Fatal(err)
	}
	if inv.Token == oldToken {
		t.Fatal("renewal reused the old invitation link")
	}
	if previous, err := svc.ValidateInvitationToken(anon, oldToken); err == nil && previous.Valid {
		t.Fatal("replaced invitation link was still usable")
	}
	if _, err := admin.Exec(ctx, `UPDATE user_roles SET is_active = false WHERE id = $1`, inviterRoleID); err != nil {
		t.Fatal(err)
	}
	if denied, err := svc.ValidateInvitationToken(anon, inv.Token); err != nil || denied.Valid {
		t.Fatalf("invitation with an inactive inviter role: resp=%+v err=%v", denied, err)
	}
	if _, err := admin.Exec(ctx, `UPDATE user_roles SET is_active = true WHERE id = $1`, inviterRoleID); err != nil {
		t.Fatal(err)
	}
	resp, err := svc.ValidateInvitationToken(anon, inv.Token)
	if err != nil || !resp.Valid || !resp.User.Exists || resp.Company.ID != companyB {
		t.Fatalf("validate: resp=%+v err=%v", resp, err)
	}

	_, err = svc.AcceptInvitation(anon, invtypes.InvitationAcceptRequest{Token: inv.Token, Password: "Wrong12345!"})
	if !apperr.IsForbidden(err) {
		t.Fatalf("wrong password: err = %v, want forbidden", err)
	}
	if _, err := svc.AcceptInvitation(anon, invtypes.InvitationAcceptRequest{Token: inv.Token, Password: "Current1234!"}); err != nil {
		t.Fatalf("accept: %v", err)
	}

	var roleTenant, roleType string
	if err := admin.QueryRow(ctx,
		`SELECT tenant_id::text, role_type FROM user_roles WHERE member_id = $1 AND company_id = $2 AND deleted_at IS NULL`,
		userID, companyB).Scan(&roleTenant, &roleType); err != nil {
		t.Fatalf("company access not granted: %v", err)
	}
	if roleTenant != tenantB || roleType != "cashier" {
		t.Fatalf("access = tenant %s role %s", roleTenant, roleType)
	}
	var users int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM workspace_members WHERE lower(email) = lower($1)`, addr).Scan(&users); err != nil || users != 1 {
		t.Fatalf("accounts for the email = %d (err %v), want the existing one only", users, err)
	}
	var status string
	var acceptedAt *time.Time
	if err := admin.QueryRow(ctx, `SELECT status, accepted_at FROM company_invitations WHERE id = $1`, inv.ID).Scan(&status, &acceptedAt); err != nil {
		t.Fatal(err)
	}
	if status != "accepted" || acceptedAt == nil {
		t.Fatalf("invitation status %q accepted_at %v", status, acceptedAt)
	}
	if _, err := svc.AcceptInvitation(anon, invtypes.InvitationAcceptRequest{Token: inv.Token, Password: "Current1234!"}); err == nil {
		t.Fatal("invitation accepted twice")
	}

	// An account of another tenant proves it owns the email and is told it
	// cannot join; nothing is granted and the invitation stays open.
	outsiderInv, err := svc.CreateInvitation(adminCtx, invservice.CreateInvitationInput{Email: outsiderAddr, Role: "cashier", CompanyID: companyB})
	if err != nil {
		t.Fatalf("create invitation for another tenant's account: %v", err)
	}
	if _, err := svc.AcceptInvitation(anon, invtypes.InvitationAcceptRequest{Token: outsiderInv.Token, Password: "Current1234!"}); !apperr.IsConflict(err) {
		t.Fatalf("accept as another tenant's account: err = %v, want conflict", err)
	}
	var granted int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM user_roles WHERE member_id = $1`, outsiderID).Scan(&granted); err != nil || granted != 0 {
		t.Fatalf("roles granted to another tenant's account = %d (err %v), want none", granted, err)
	}
	if err := admin.QueryRow(ctx, `SELECT status FROM company_invitations WHERE id = $1`, outsiderInv.ID).Scan(&status); err != nil || status != "pending" {
		t.Fatalf("refused invitation status = %q (err %v), want pending", status, err)
	}

	// A new email gets an account in the invitation's tenant. With no mailer
	// the link went back to the inviter, so it can't choose the password.
	newInv, err := svc.CreateInvitation(adminCtx, invservice.CreateInvitationInput{Email: newAddr, Role: "cashier", CompanyID: companyB})
	if err != nil {
		t.Fatalf("create second invitation: %v", err)
	}
	if _, err := svc.AcceptInvitation(anon, invtypes.InvitationAcceptRequest{Token: newInv.Token, Password: "NewAccount1234!"}); !apperr.IsConflict(err) {
		t.Fatalf("accept a shared link as a new account with no mailer: err = %v, want conflict", err)
	}
	if _, err := admin.Exec(ctx, `UPDATE company_invitations SET link_shared = false WHERE id = $1`, newInv.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AcceptInvitation(anon, invtypes.InvitationAcceptRequest{Token: newInv.Token, Password: "NewAccount1234!"}); err != nil {
		t.Fatalf("accept an emailed link as a new account: %v", err)
	}
	var verified *bool
	if err := admin.QueryRow(ctx, `SELECT is_verified FROM workspace_members WHERE email = $1`, newAddr).Scan(&verified); err != nil || verified == nil || !*verified {
		t.Fatalf("account from an emailed link verified = %v (err %v), want true", verified, err)
	}
	var newTenant, newRole string
	if err := admin.QueryRow(ctx,
		`SELECT u.tenant_id::text, ur.role_type FROM workspace_members u JOIN user_roles ur ON ur.member_id = u.id AND ur.company_id = $2
		 WHERE u.email = $1 AND ur.deleted_at IS NULL`, newAddr, companyB).Scan(&newTenant, &newRole); err != nil {
		t.Fatalf("new account not provisioned: %v", err)
	}
	if newTenant != tenantB || newRole != "cashier" {
		t.Fatalf("new account in tenant %s with role %s", newTenant, newRole)
	}
}
