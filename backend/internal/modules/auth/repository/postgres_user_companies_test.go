package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
)

// execCapturingPool records the statements Exec runs.
type execCapturingPool struct {
	dbpkg.Pool
	sql []string
}

func (p *execCapturingPool) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	p.sql = append(p.sql, sql)
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

// An accepted invitation that meets a lapsed (expired or scheduled)
// assignment of the same company replaces its role: a custom role it named
// must not keep granting its permissions under the invited role.
func TestAddCompanyAccessReplacesTheLapsedAssignmentsCustomRole(t *testing.T) {
	pool := &execCapturingPool{}
	repo := &postgresUserRepository{db: pool}
	if err := repo.AddCompanyAccess(context.Background(), &types.UserCompanyAccess{
		ID: "a1", UserID: "u1", CompanyID: "c1", RoleType: "cashier",
	}); err != nil {
		t.Fatal(err)
	}
	if len(pool.sql) != 1 {
		t.Fatalf("statements = %d, want 1", len(pool.sql))
	}
	sql := strings.Join(strings.Fields(pool.sql[0]), " ")
	if !strings.Contains(sql, "role_id = EXCLUDED.role_id,") || strings.Contains(sql, "user_roles.role_id") {
		t.Fatalf("the upsert keeps the stored role_id: %s", sql)
	}
}
