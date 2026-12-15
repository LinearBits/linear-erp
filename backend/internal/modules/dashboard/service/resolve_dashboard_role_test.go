package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// argsPool records the SQL and arguments of the one query a test runs.
type argsPool struct {
	errStubPool
	sql  string
	args []any
}

func (p *argsPool) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	p.sql, p.args = sql, args
	return nil, errors.New("stop after recording")
}

// The dashboard resolves for the session's role: a role id in the request
// would show another role's widgets.
func TestResolveDashboardForUser_UsesSessionRole(t *testing.T) {
	for _, c := range []struct {
		name, sessionRole string
	}{
		{"session role", "role-cashier"},
		{"no role in session", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			pool := &argsPool{}
			svc := newConfigTestService(t, pool, nil, nil)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{
				TenantID: "tenant-test", CompanyID: "company-test", UserID: "u-1", Role: "staff", RoleID: c.sessionRole,
			})
			_, _ = svc.ResolveDashboardForUser(ctx, types.ResolveDashboardRequest{
				TenantID: "tenant-test", CompanyID: "company-test", DashboardKey: "home", RoleID: "role-owner",
			})
			if !strings.Contains(pool.sql, "dd.role_id = NULLIF($4,'')") {
				t.Fatalf("the role filter is not always applied:\n%s", pool.sql)
			}
			if len(pool.args) < 4 || pool.args[3] != c.sessionRole {
				t.Fatalf("role argument = %v, want the session's %q", pool.args, c.sessionRole)
			}
		})
	}
}
