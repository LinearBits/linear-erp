//go:build integration

package auth

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/tenant/erpsecurity"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// suspendingUsers suspends the account right after a save has read it, as an
// administrator working at the same moment would.
type suspendingUsers struct {
	authrepo.UserRepository
	pool *pgxpool.Pool
	on   bool
}

func (r *suspendingUsers) FindByID(ctx context.Context, id string) (*types.User, error) {
	u, err := r.UserRepository.FindByID(ctx, id)
	if err == nil && r.on {
		_, err = r.pool.Exec(ctx, `UPDATE workspace_members SET status = 'suspended' WHERE id = $1`, id)
	}
	return u, err
}

func TestSavingAProfileDoesNotUndoASuspension(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, userID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Status race", "Status race")
	t.Cleanup(func() {
		for _, q := range []string{`DELETE FROM workspace_members WHERE tenant_id::text = $1`, `DELETE FROM companies WHERE tenant_id::text = $1`, `DELETE FROM tenants WHERE id::text = $1`} {
			_, _ = pool.Exec(context.Background(), q, tenantID)
		}
	})
	_, err := pool.Exec(ctx, `
		INSERT INTO workspace_members (id, tenant_id, email, password_hash, full_name, status, default_tenant_id, default_company_id, created_at, updated_at)
		VALUES ($1, $2, $3, 'x', 'Clerk', 'active', $2, $4, now(), now())`, userID, tenantID, userID+"@example.com", companyID)
	require.NoError(t, err)

	users := &suspendingUsers{UserRepository: authrepo.NewUserRepository(pool), pool: pool, on: true}
	deps := testDeps(crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool)), users, nil)
	deps.DB, deps.ReadPool, deps.TxMgr = pool, pool, postgres.NewTxManager(pool)
	deps.Config.EncryptionKey = []byte("0123456789abcdef0123456789abcdef")
	svc := NewServices(deps, users)
	admin := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "status-admin", Role: "tenant_admin"})
	saved := func(req types.UpdateUserRequest) (name, status string) {
		t.Helper()
		_, err := svc.Users.UpdateUser(admin, userID, req)
		require.NoError(t, err)
		require.NoError(t, pool.QueryRow(ctx, `SELECT full_name, status FROM workspace_members WHERE id = $1`, userID).Scan(&name, &status))
		return name, status
	}

	name, status := saved(types.UpdateUserRequest{FullName: "Clerk Two", Status: "active"})
	require.Equal(t, "Clerk Two", name)
	require.Equal(t, "suspended", status)

	users.on = false
	checker := platformauth.NewDBUserStatusChecker(platformauth.NewPoolDBTX(testutil.OpenIntegrationRLSDBPool(t, ctx)))
	t.Cleanup(func() { platformauth.ForgetUserStatus(userID) })
	checkAccess := func(want bool) {
		t.Helper()
		active, err := checker.IsUserActive(ctx, userID, tenantID)
		require.NoError(t, err)
		require.Equal(t, want, active)
	}
	checkAccess(false)
	security := erpsecurity.NewStore(testutil.OpenIntegrationRLSDBPool(t, ctx))
	security.UseHostSignIn(nil)
	oldSignIn := erpsecurity.SignIn{UserID: userID, Method: "password", At: time.Now().Add(-time.Hour)}
	_, status = saved(types.UpdateUserRequest{Status: "active"})
	require.Equal(t, "active", status, "an administrator can open the account again")
	checkAccess(true)
	_, err = security.CheckSignIn(ctx, tenantID, oldSignIn, time.Now())
	require.True(t, apperr.IsForbidden(err), "a suspended session must not revive on reactivation")
	oldSignIn.At = time.Now()
	_, err = security.CheckSignIn(ctx, tenantID, oldSignIn, time.Now())
	require.NoError(t, err)
	_, status = saved(types.UpdateUserRequest{Status: "inactive"})
	require.Equal(t, "inactive", status)
	checkAccess(false)
}
