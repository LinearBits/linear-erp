package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// roleStoringPool records the statements QueryRow runs and answers each with
// the assignment it stored.
type roleStoringPool struct {
	dbpkg.Pool
	sql []string
}

func (p *roleStoringPool) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	p.sql = append(p.sql, sql)
	return storedRole{"id": "a0", "member_id": "u1", "tenant_id": "t1", "company_id": "c1", "role_type": "cashier", "status": "active"}
}

type storedRole map[string]any

func (r storedRole) Scan(dest ...any) error {
	*dest[0].(*map[string]any) = r
	return nil
}

// RecordAnnouncements collects what is told to workflows and the company's
// rules, for the tests of this package and of repository_test.
func RecordAnnouncements(t *testing.T) *testutil.EventRecorder {
	t.Helper()
	recorder := testutil.NewEventRecorder()
	registry, previous := crud.NewServiceRegistry(), crud.DefaultRegistry()
	registry.SetOutbox(testutil.BusOutbox{Bus: recorder.Bus})
	crud.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	return recorder
}

// An accepted invitation that meets a lapsed (expired or scheduled)
// assignment of the same company replaces its role: a custom role it named
// must not keep granting its permissions under the invited role.
func TestAddCompanyAccessReplacesTheLapsedAssignmentsCustomRole(t *testing.T) {
	pool := &roleStoringPool{}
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

// A role given with an account, or by accepting an invitation, is announced
// with the row it became: under the id of the assignment it renewed, if any.
func TestAddCompanyAccessAnnouncesTheRole(t *testing.T) {
	recorder := RecordAnnouncements(t)
	repo := &postgresUserRepository{db: &roleStoringPool{}}
	if err := repo.AddCompanyAccess(context.Background(), &types.UserCompanyAccess{ID: "a1", UserID: "u1", CompanyID: "c1", RoleType: "cashier"}); err != nil {
		t.Fatal(err)
	}
	told := recorder.Events()
	if len(told) != 1 {
		t.Fatalf("announced %+v, want one new role", told)
	}
	event := told[0]
	change, _ := events.RecordChangeOf(event)
	if event.Type != events.EntityCreated || change != events.RecordCreated || event.EntityID != "a0" || event.TenantID != "t1" || event.CompanyID != "c1" ||
		event.Payload["entity_type"] != "UserRole" || event.Payload["member_id"] != "u1" || event.Payload["role_type"] != "cashier" {
		t.Fatalf("announced %+v", event)
	}
}
