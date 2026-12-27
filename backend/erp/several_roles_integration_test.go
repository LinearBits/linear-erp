//go:build integration

package erp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

// rolesShop is one workspace of the running app, with the people of it who
// sign in through LinearBits.
type rolesShop struct {
	t         *testing.T
	ctx       context.Context
	rt        *Runtime
	pool      *pgxpool.Pool
	tenantID  string
	companyID string
	owner     string
	// ownerProfile is set when the owner signs in through a profile of the host.
	ownerProfile string
}

// useOwnRecordServices gives the test's app record services of its own: the
// registry of them is one per process, and keeps the first runtime's. The next
// test finds the registry as it was.
func useOwnRecordServices(t *testing.T) {
	t.Helper()
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(nil)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
}

func openRolesRuntime(ctx context.Context, t *testing.T) (*Runtime, *pgxpool.Pool) {
	t.Helper()
	useOwnRecordServices(t)
	return openIntegrationRuntime(ctx, t)
}

func openRolesShop(ctx context.Context, t *testing.T, rt *Runtime, pool *pgxpool.Pool, name string) *rolesShop {
	t.Helper()
	owner := uniqueEmail("owner")
	ws, err := provision(ctx, rt, owner, name)
	require.NoError(t, err)
	return &rolesShop{t: t, ctx: ctx, rt: rt, pool: pool, tenantID: ws.TenantID, companyID: ws.CompanyID, owner: owner}
}

// person adds somebody with no role to the workspace.
func (s *rolesShop) person(name string) (email, id string) {
	s.t.Helper()
	email, id = uniqueEmail(name), uuid.NewString()
	_, err := s.pool.Exec(s.ctx, `
		INSERT INTO workspace_members (id, tenant_id, email, password_hash, full_name, status, linearbits_member, default_tenant_id, default_company_id, created_at, updated_at)
		VALUES ($1, $2, $3, 'x', $4, 'active', true, $2, $5, now(), now())`, id, s.tenantID, email, name, s.companyID)
	require.NoError(s.t, err)
	return email, id
}

// secondCompany adds another company to the workspace.
func (s *rolesShop) secondCompany() string {
	s.t.Helper()
	id := uuid.NewString()
	_, err := s.pool.Exec(s.ctx, `INSERT INTO companies (id, tenant_id, name, currency, is_active, created_at, updated_at)
		VALUES ($1, $2, $3, 'USD', true, now(), now())`, id, s.tenantID, "Second "+id[:8])
	require.NoError(s.t, err)
	return id
}

func (s *rolesShop) callIn(companyID, email, method, path string, body any) (int, map[string]any) {
	raw, err := json.Marshal(body)
	require.NoError(s.t, err)
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", testOrigin)
	req.Header.Set("X-Test-Pad-Email", email)
	if email == s.owner && s.ownerProfile != "" {
		req.Header.Set("X-Test-Pad-Profile", s.ownerProfile)
	}
	req.Header.Set("X-Tenant-ID", s.tenantID)
	req.Header.Set("X-Company-ID", companyID)
	rec := httptest.NewRecorder()
	s.rt.Handler().ServeHTTP(rec, req)
	var parsed map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &parsed)
	return rec.Code, parsed
}

func (s *rolesShop) fn(email, name string, body any) (int, map[string]any) {
	return s.callIn(s.companyID, email, http.MethodPost, "/api/v1/functions/"+name, body)
}

// give has the owner give somebody a role and returns the assignment's id.
func (s *rolesShop) give(userID, role string, extra ...map[string]any) string {
	s.t.Helper()
	body := map[string]any{"user_id": userID, "role_type": role, "company_id": s.companyID, "scope": "company"}
	for _, more := range extra {
		for k, v := range more {
			body[k] = v
		}
	}
	code, resp := s.fn(s.owner, "assignUserRole", body)
	require.Equal(s.t, http.StatusOK, code, "give %s: %+v", role, resp)
	id := deepString(resp, "assignment_id")
	require.NotEmpty(s.t, id, "assignment id in %+v", resp)
	return id
}

// may is what the person's own requests say they can open: one record type
// per job.
func (s *rolesShop) may(companyID, email string, entities ...string) []string {
	s.t.Helper()
	var open []string
	for _, entity := range entities {
		code, body := s.callIn(companyID, email, http.MethodPost, "/api/v1/entities/"+entity+"/filter", map[string]any{"filters": map[string]any{}, "limit": 1})
		switch code {
		case http.StatusOK:
			open = append(open, entity)
		case http.StatusForbidden:
		default:
			s.t.Fatalf("%s for %s: %d %+v", entity, email, code, body)
		}
	}
	return open
}

func deepString(v any, key string) string {
	switch v := v.(type) {
	case map[string]any:
		if s, ok := v[key].(string); ok && s != "" {
			return s
		}
		for _, child := range v {
			if s := deepString(child, key); s != "" {
				return s
			}
		}
	case []any:
		for _, child := range v {
			if s := deepString(child, key); s != "" {
				return s
			}
		}
	}
	return ""
}

func (s *rolesShop) activeRoles(userID, companyID string) []string {
	s.t.Helper()
	rows, err := s.pool.Query(s.ctx, `SELECT role_type FROM user_roles
		WHERE member_id = $1 AND tenant_id = $2 AND company_id = $3 AND is_active AND deleted_at IS NULL ORDER BY role_type`, userID, s.tenantID, companyID)
	require.NoError(s.t, err)
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var role string
		require.NoError(s.t, rows.Scan(&role))
		out = append(out, role)
	}
	require.NoError(s.t, rows.Err())
	return out
}

// A shop where one person keeps the books and works the till: each job is
// given on its own, they add up at once, and taking one away takes only that
// one away, on the very next request.
func TestOnePersonHoldsSeveralRolesInACompany(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "Corner Shop")
	email, userID := shop.person("nadia")

	const tillOnly, booksOnly, stockOnly = "Sale", "JournalEntry", "StockMovement"
	may := func() []string { return shop.may(shop.companyID, email, tillOnly, booksOnly, stockOnly) }

	till := shop.give(userID, "cashier")
	require.Equal(t, []string{tillOnly}, may())
	books := shop.give(userID, "accountant")
	require.ElementsMatch(t, []string{"accountant", "cashier"}, shop.activeRoles(userID, shop.companyID))
	require.Contains(t, may(), tillOnly)
	require.Contains(t, may(), booksOnly)

	t.Run("the session tells the screens every role", func(t *testing.T) {
		code, body := shop.callIn(shop.companyID, email, http.MethodGet, "/api/v1/bootstrap/context?surface=tenant", nil)
		require.Equal(t, http.StatusOK, code)
		if data, ok := body["data"].(map[string]any); ok {
			body = data
		}
		raw, _ := json.Marshal(body["roles"])
		require.Contains(t, string(raw), "cashier")
		require.Contains(t, string(raw), "accountant")
	})

	t.Run("the same role twice is one assignment", func(t *testing.T) {
		require.Equal(t, till, shop.give(userID, "cashier"))
		require.Equal(t, []string{"accountant", "cashier"}, shop.activeRoles(userID, shop.companyID))
	})

	t.Run("two people giving the same role at once leave one assignment", func(t *testing.T) {
		_, busy := shop.person("busy")
		shop.give(busy, "cashier")
		var wg sync.WaitGroup
		codes := make([]int, 6)
		for i := range codes {
			wg.Add(1)
			go func() {
				defer wg.Done()
				codes[i], _ = shop.fn(shop.owner, "assignUserRole", map[string]any{
					"user_id": busy, "role_type": []string{"accountant", "inventory_staff"}[i%2], "company_id": shop.companyID, "scope": "company",
				})
			}()
		}
		wg.Wait()
		for _, code := range codes {
			require.Less(t, code, http.StatusInternalServerError)
		}
		require.Equal(t, []string{"accountant", "cashier", "inventory_staff"}, shop.activeRoles(busy, shop.companyID))
	})

	t.Run("revoking one role ends only its permissions, on the next request", func(t *testing.T) {
		require.Contains(t, may(), booksOnly)
		code, body := shop.fn(shop.owner, "revokeUserRole", map[string]any{"assignment_id": books})
		require.Equal(t, http.StatusOK, code, "%+v", body)
		require.Equal(t, []string{tillOnly}, may())
		code, _ = shop.fn(shop.owner, "revokeUserRole", map[string]any{"assignment_id": till})
		require.Equal(t, http.StatusOK, code)
		require.Empty(t, may())
	})

	t.Run("a role past its end date stops counting", func(t *testing.T) {
		shop.give(userID, "cashier")
		stand := shop.give(userID, "accountant")
		require.Contains(t, may(), booksOnly)
		_, err := pool.Exec(ctx, `UPDATE user_roles SET expires_at = now() - interval '1 minute' WHERE id = $1`, stand)
		require.NoError(t, err)
		rt.InvalidateSessionForEmail(email)
		require.Equal(t, []string{tillOnly}, may())
	})

	t.Run("a role to become starts on its day, not before", func(t *testing.T) {
		later, laterID := shop.person("later")
		shop.give(laterID, "cashier")
		shop.give(laterID, "accountant", map[string]any{"valid_from": time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)})
		require.Equal(t, []string{tillOnly}, shop.may(shop.companyID, later, tillOnly, booksOnly))
	})
}

// Roles add up inside one company of one workspace and nowhere else.
func TestSeveralRolesStayInTheirCompanyAndWorkspace(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "Two Shops")
	other := shop.secondCompany()
	email, userID := shop.person("omar")
	shop.give(userID, "cashier")
	shop.give(userID, "accountant", map[string]any{"company_id": other})

	require.Equal(t, []string{"Sale"}, shop.may(shop.companyID, email, "Sale", "JournalEntry"))
	require.Contains(t, shop.may(other, email, "Sale", "JournalEntry"), "JournalEntry")
	require.NotContains(t, shop.may(other, email, "StockMovement", "JournalEntry"), "StockMovement")

	t.Run("a role of another workspace gives nothing here", func(t *testing.T) {
		away := openRolesShop(ctx, t, rt, pool, "Far Away")
		_, err := pool.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, password_hash, full_name, status, linearbits_member, created_at, updated_at)
			VALUES ($1, $2, $3, 'x', 'Omar', 'active', true, now(), now())`, uuid.NewString(), away.tenantID, email)
		require.NoError(t, err)
		var awayID string
		require.NoError(t, pool.QueryRow(ctx, `SELECT id FROM workspace_members WHERE tenant_id = $1 AND email = $2`, away.tenantID, email).Scan(&awayID))
		away.give(awayID, "company_admin")
		require.Contains(t, away.may(away.companyID, email, "JournalEntry"), "JournalEntry")
		require.Equal(t, []string{"Sale"}, shop.may(shop.companyID, email, "Sale", "JournalEntry"))
		code, _ := away.fn(away.owner, "assignUserRole", map[string]any{
			"user_id": userID, "role_type": "accountant", "company_id": away.companyID, "scope": "company",
		})
		require.GreaterOrEqual(t, code, http.StatusBadRequest, "the owner of one workspace gave a role to a person of another")
		require.Less(t, code, http.StatusInternalServerError)
	})

	t.Run("a manager here cannot give roles in the other company", func(t *testing.T) {
		boss, bossID := shop.person("boss")
		shop.give(bossID, "manager")
		_, someone := shop.person("someone")
		for _, companyID := range []string{other, ""} {
			body := map[string]any{"user_id": someone, "role_type": "cashier", "company_id": companyID}
			if companyID == "" {
				body["scope"], body["role_type"] = "tenant", "tenant_admin"
			}
			code, resp := shop.fn(boss, "assignUserRole", body)
			require.Contains(t, []int{http.StatusForbidden, http.StatusUnprocessableEntity, http.StatusNotFound}, code, "%+v", resp)
		}
		require.Empty(t, shop.activeRoles(someone, other))
	})
}

// A second role never lets somebody hand out, or take, more than the role
// that may manage roles allows.
func TestASecondRoleDoesNotRaiseWhatACallerMayGive(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "Rank Rules")
	_, target := shop.person("target")

	refused := func(caller, role string) {
		t.Helper()
		code, resp := shop.fn(caller, "assignUserRole", map[string]any{
			"user_id": target, "role_type": role, "company_id": shop.companyID, "scope": "company",
		})
		require.Equal(t, http.StatusForbidden, code, "%s gave %s: %+v", caller, role, resp)
	}

	till, tillID := shop.person("till-and-books")
	shop.give(tillID, "cashier")
	shop.give(tillID, "accountant")
	for _, role := range []string{"cashier", "employee", "manager", "company_admin"} {
		refused(till, role)
	}

	boss, bossID := shop.person("manager-too")
	shop.give(bossID, "manager")
	shop.give(bossID, "accountant")
	for _, role := range []string{"company_admin", "manager"} {
		refused(boss, role)
	}
	code, resp := shop.fn(boss, "assignUserRole", map[string]any{
		"user_id": target, "role_type": "cashier", "company_id": shop.companyID, "scope": "company",
	})
	require.Equal(t, http.StatusOK, code, "%+v", resp)

	t.Run("nobody gives themselves a role", func(t *testing.T) {
		waiting := shop.give(bossID, "inventory_staff", map[string]any{"is_active": false, "status": "pending"})
		for name, body := range map[string]map[string]any{
			"assignUserRole":           {"user_id": bossID, "role_type": "cashier", "company_id": shop.companyID, "scope": "company"},
			"updateUserRoleAssignment": {"assignment_id": waiting, "is_active": true, "status": "active"},
			"approveRoleChange":        {"user_id": bossID, "from_role": "accountant", "to_role": "cashier"},
		} {
			code, resp := shop.fn(boss, name, body)
			require.Equal(t, http.StatusForbidden, code, "%s: %+v", name, resp)
		}
		code, resp := shop.fn(boss, "bulkUpdateUserRoles", map[string]any{"updates": []map[string]any{{"user_id": bossID, "role": "cashier"}}})
		require.NotContains(t, deepString(resp, "status"), "active")
		require.Less(t, code, http.StatusInternalServerError)
		require.Equal(t, []string{"accountant", "manager"}, shop.activeRoles(bossID, shop.companyID))
	})

	t.Run("the generic record routes are no way round", func(t *testing.T) {
		for _, caller := range []string{till, boss} {
			code, _ := shop.callIn(shop.companyID, caller, http.MethodPost, "/api/v1/entities/UserRole", map[string]any{
				"member_id": target, "role_type": "company_admin", "company_id": shop.companyID, "is_active": true,
			})
			require.GreaterOrEqual(t, code, http.StatusBadRequest)
			require.Less(t, code, http.StatusInternalServerError)
		}
		require.Equal(t, []string{"cashier"}, shop.activeRoles(target, shop.companyID))
	})

	t.Run("a person holds ten roles at most", func(t *testing.T) {
		_, many := shop.person("many")
		for i := range 10 {
			shop.give(many, "cashier", map[string]any{"role_id": shop.customRole("Job "+string(rune('A'+i)), "cashier", "sale:view")})
		}
		code, resp := shop.fn(shop.owner, "assignUserRole", map[string]any{
			"user_id": many, "role_type": "accountant", "company_id": shop.companyID, "scope": "company",
		})
		require.Equal(t, http.StatusUnprocessableEntity, code, "%+v", resp)
		require.Len(t, shop.activeRoles(many, shop.companyID), 10)
	})
}

func permissionList(grants ...string) []map[string]any {
	perms := []map[string]any{}
	for _, grant := range grants {
		resource, action, _ := strings.Cut(grant, ":")
		perms = append(perms, map[string]any{"resource": resource, "action": action, "granted": true})
	}
	return perms
}

// customRole has the owner make a role of resource:action grants.
func (s *rolesShop) customRole(name, base string, grants ...string) string {
	s.t.Helper()
	code, body := s.fn(s.owner, "createCustomRole", map[string]any{"name": name, "base_role_type": base, "permissions": permissionList(grants...)})
	require.Equal(s.t, http.StatusOK, code, "%+v", body)
	id := deepString(body, "role_id")
	require.NotEmpty(s.t, id)
	return id
}

// A custom role is held beside a built-in one, and losing the custom role, or
// the custom role losing a permission, shows on the next request.
func TestCustomRolesAddUpWithBuiltInOnes(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "Custom Jobs")
	email, userID := shop.person("lina")
	shop.give(userID, "cashier")
	keeper := shop.customRole("Stock keeper", "employee", "stockmovement:view")
	held := shop.give(userID, "employee", map[string]any{"role_id": keeper})
	may := func() []string {
		return shop.may(shop.companyID, email, "Sale", "StockMovement", "JournalEntry")
	}
	require.Equal(t, []string{"Sale", "StockMovement"}, may())

	t.Run("screens name it by its own name", func(t *testing.T) {
		_, session := shop.callIn(shop.companyID, email, http.MethodGet, "/api/v1/bootstrap/context?surface=tenant", nil)
		_, held := shop.fn(shop.owner, "getUserRoles", map[string]any{"user_id": userID})
		_, people := shop.fn(shop.owner, "listUserAccessSummaries", map[string]any{"user_ids": []string{userID}})
		_, assignments := shop.fn(shop.owner, "listRoleAssignments", map[string]any{"search": email})
		for where, body := range map[string]any{"session": session, "held": held, "people": people, "assignments": assignments} {
			raw, _ := json.Marshal(body)
			require.Contains(t, string(raw), "Stock keeper", where)
		}
	})

	code, body := shop.fn(shop.owner, "updateCustomRolePermissions", map[string]any{
		"role_id": keeper, "permissions": []map[string]any{{"resource": "journalentry", "action": "view", "granted": true}},
	})
	require.Equal(t, http.StatusOK, code, "%+v", body)
	require.Equal(t, []string{"Sale", "JournalEntry"}, may())

	t.Run("a manager cannot give a role that grants what they lack", func(t *testing.T) {
		boss, bossID := shop.person("boss")
		shop.give(bossID, "manager")
		_, someone := shop.person("someone")
		strong := shop.customRole("Keys", "cashier", "company:edit", "accesscontrol:manage", "tenant:edit")
		code, resp := shop.fn(boss, "assignUserRole", map[string]any{
			"user_id": someone, "role_type": "cashier", "role_id": strong, "company_id": shop.companyID, "scope": "company",
		})
		require.Equal(t, http.StatusForbidden, code, "%+v", resp)
	})

	t.Run("a manager cannot switch such a role back on", func(t *testing.T) {
		boss, bossID := shop.person("boss-two")
		shop.give(bossID, "manager")
		_, someone := shop.person("someone-two")
		strong := shop.give(someone, "cashier", map[string]any{"role_id": shop.customRole("Keys again", "cashier", "company:edit", "accesscontrol:manage")})
		plain := shop.give(someone, "employee")
		off := map[string]any{"is_active": false, "status": "inactive"}
		on := map[string]any{"is_active": true, "status": "active"}
		set := func(caller, assignment string, patch map[string]any) (int, map[string]any) {
			body := map[string]any{"assignment_id": assignment}
			for key, value := range patch {
				body[key] = value
			}
			return shop.fn(caller, "updateUserRoleAssignment", body)
		}
		for _, assignment := range []string{strong, plain} {
			code, resp := set(shop.owner, assignment, off)
			require.Equal(t, http.StatusOK, code, "%+v", resp)
		}

		code, resp := set(boss, strong, on)
		require.Equal(t, http.StatusForbidden, code, "%+v", resp)
		code, resp = set(boss, plain, on)
		require.Equal(t, http.StatusOK, code, "%+v", resp)
		require.Equal(t, []string{"employee"}, shop.activeRoles(someone, shop.companyID))

		code, resp = set(shop.owner, strong, on)
		require.Equal(t, http.StatusOK, code, "%+v", resp)
		_, err := pool.Exec(ctx, `UPDATE user_roles SET expires_at = now() - interval '1 minute' WHERE id = $1`, strong)
		require.NoError(t, err)
		code, resp = set(boss, strong, map[string]any{"expires_at": time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)})
		require.Equal(t, http.StatusForbidden, code, "a manager extended a role past what they may give: %+v", resp)
	})

	t.Run("a deleted role does not come back with an old assignment", func(t *testing.T) {
		_, someone := shop.person("someone-three")
		gone := shop.customRole("Gone", "cashier", "sale:view")
		assignment := shop.give(someone, "cashier", map[string]any{"role_id": gone})
		code, resp := shop.fn(shop.owner, "revokeUserRole", map[string]any{"assignment_id": assignment})
		require.Equal(t, http.StatusOK, code, "%+v", resp)
		code, resp = shop.fn(shop.owner, "deleteCustomRole", map[string]any{"role_id": gone})
		require.Equal(t, http.StatusOK, code, "%+v", resp)
		code, resp = shop.fn(shop.owner, "updateUserRoleAssignment", map[string]any{"assignment_id": assignment, "is_active": true, "status": "active"})
		require.Equal(t, http.StatusNotFound, code, "%+v", resp)
	})

	t.Run("deleting the custom role leaves the built-in one", func(t *testing.T) {
		code, _ := shop.fn(shop.owner, "deleteCustomRole", map[string]any{"role_id": keeper})
		require.Equal(t, http.StatusConflict, code, "a role somebody holds is taken from them first")
		code, body := shop.fn(shop.owner, "revokeUserRole", map[string]any{"assignment_id": held})
		require.Equal(t, http.StatusOK, code, "%+v", body)
		require.Equal(t, []string{"Sale"}, may())
		code, body = shop.fn(shop.owner, "deleteCustomRole", map[string]any{"role_id": keeper})
		require.Equal(t, http.StatusOK, code, "%+v", body)
		require.Equal(t, []string{"Sale"}, may())
	})
}

// A role limited to some branches lets its holder manage people in those
// branches only.
func TestABranchLimitedCallerManagesOnlyThoseBranches(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "Branch Rules")
	north, south := shop.branch("North"), shop.branch("South")
	boss, bossID := shop.person("north-boss")
	shop.give(bossID, "manager", map[string]any{"warehouse_ids": []string{north}})
	_, staff := shop.person("staff")

	give := func(branches []string) (int, map[string]any) {
		return shop.fn(boss, "assignUserRole", map[string]any{
			"user_id": staff, "role_type": "cashier", "company_id": shop.companyID, "scope": "company", "warehouse_ids": branches,
		})
	}
	for name, branches := range map[string][]string{"every branch": {}, "another branch": {south}, "one more branch": {north, south}} {
		code, resp := give(branches)
		require.Equal(t, http.StatusForbidden, code, "%s: %+v", name, resp)
	}
	code, resp := give([]string{north})
	require.Equal(t, http.StatusOK, code, "%+v", resp)

	t.Run("nor change or revoke a role that covers more", func(t *testing.T) {
		_, wide := shop.person("wide")
		id := shop.give(wide, "cashier")
		for name, body := range map[string]map[string]any{
			"updateUserRoleAssignment": {"assignment_id": id, "warehouse_ids": []string{north}},
			"revokeUserRole":           {"assignment_id": id},
		} {
			code, resp := shop.fn(boss, name, body)
			require.Equal(t, http.StatusForbidden, code, "%s: %+v", name, resp)
		}
		require.Equal(t, []string{"cashier"}, shop.activeRoles(wide, shop.companyID))
	})

	t.Run("a branch that is not the company's is refused", func(t *testing.T) {
		away := openRolesShop(ctx, t, rt, pool, "Branch Away")
		for _, branch := range []string{uuid.NewString(), away.branch("Theirs")} {
			code, resp := shop.fn(shop.owner, "assignUserRole", map[string]any{
				"user_id": staff, "role_type": "accountant", "company_id": shop.companyID, "scope": "company", "warehouse_ids": []string{branch},
			})
			require.Equal(t, http.StatusUnprocessableEntity, code, "%+v", resp)
		}
	})
}

func (s *rolesShop) branch(name string) string {
	s.t.Helper()
	id := uuid.NewString()
	_, err := s.pool.Exec(s.ctx, `INSERT INTO warehouses (id, tenant_id, company_id, name, code, is_active, created_at, updated_at)
		VALUES ($1, $2::uuid, $3, $4, $5, true, now(), now())`, id, s.tenantID, s.companyID, name, name+id[:6])
	require.NoError(s.t, err)
	return id
}

// Adding somebody by hand and inviting somebody both give several jobs at
// once, all or none.
func TestPeopleJoinWithSeveralRoles(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "Joining")
	north := shop.branch("North")
	keeper := shop.customRole("Stock keeper", "employee", "stockmovement:view")
	jobs := []map[string]any{
		{"role_type": "cashier"},
		{"role_type": "accountant"},
		{"role_type": "employee", "role_id": keeper, "warehouse_ids": []string{north}},
	}
	all := []string{"Sale", "JournalEntry", "StockMovement"}

	create := func(caller, email string, roles []map[string]any) (int, map[string]any) {
		return shop.fn(caller, "createUserWithDetails", map[string]any{
			"email": email, "full_name": "Rami", "password": "Correct-Horse-9", "company_id": shop.companyID, "roles": roles,
		})
	}
	accounts := func(email string) (n int) {
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM workspace_members WHERE tenant_id = $1 AND email = $2`, shop.tenantID, email).Scan(&n))
		return n
	}

	t.Run("by hand", func(t *testing.T) {
		email := uniqueEmail("rami")
		code, resp := create(shop.owner, email, jobs)
		require.Equal(t, http.StatusOK, code, "%+v", resp)
		require.ElementsMatch(t, all, shop.may(shop.companyID, email, all...))
		var branches []string
		require.NoError(t, pool.QueryRow(ctx, `SELECT ur.warehouse_ids FROM user_roles ur JOIN workspace_members u ON u.id = ur.member_id
			WHERE u.email = $1 AND ur.role_id = $2`, email, keeper).Scan(&branches))
		require.Equal(t, []string{north}, branches)
	})

	t.Run("a manager's list with one role above them adds nobody", func(t *testing.T) {
		boss, bossID := shop.person("boss")
		shop.give(bossID, "manager")
		email := uniqueEmail("sneaky")
		code, resp := create(boss, email, []map[string]any{{"role_type": "cashier"}, {"role_type": "company_admin"}})
		require.Equal(t, http.StatusForbidden, code, "%+v", resp)
		require.Zero(t, accounts(email))
	})

	invite := func(caller, email string, roles []map[string]any) (int, map[string]any) {
		return shop.callIn(shop.companyID, caller, http.MethodPost, "/api/v1/companies/"+shop.companyID+"/invitations", map[string]any{"email": email, "roles": roles})
	}
	accept := func(email string) error {
		var id string
		require.NoError(t, pool.QueryRow(ctx, `SELECT id FROM company_invitations WHERE email = $1 AND status = 'pending'`, email).Scan(&id))
		_, err := rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{InvitationID: id, Email: email, DisplayName: "Invited"})
		return err
	}

	t.Run("by invitation", func(t *testing.T) {
		email := uniqueEmail("invited")
		code, resp := invite(shop.owner, email, jobs)
		require.Equal(t, http.StatusCreated, code, "%+v", resp)
		require.NoError(t, accept(email))
		require.ElementsMatch(t, all, shop.may(shop.companyID, email, all...))
	})

	t.Run("an invitation with a role above the sender is refused", func(t *testing.T) {
		boss, bossID := shop.person("inviter")
		shop.give(bossID, "company_admin")
		code, resp := invite(boss, uniqueEmail("up"), []map[string]any{{"role_type": "cashier"}, {"role_type": "company_admin"}})
		require.Equal(t, http.StatusForbidden, code, "%+v", resp)
	})

	t.Run("a sender who lost the right since is checked again", func(t *testing.T) {
		boss, bossID := shop.person("was-boss")
		keys := shop.give(bossID, "company_admin")
		email := uniqueEmail("late")
		code, resp := invite(boss, email, []map[string]any{{"role_type": "cashier"}, {"role_type": "employee"}})
		require.Equal(t, http.StatusCreated, code, "%+v", resp)
		code, _ = shop.fn(shop.owner, "revokeUserRole", map[string]any{"assignment_id": keys})
		require.Equal(t, http.StatusOK, code)
		require.Error(t, accept(email))
		require.Zero(t, accounts(email))
	})

	t.Run("a role deleted since the invitation is not given", func(t *testing.T) {
		gone := shop.customRole("Short lived", "employee", "stockmovement:view")
		email := uniqueEmail("gone")
		code, resp := invite(shop.owner, email, []map[string]any{{"role_type": "cashier"}, {"role_type": "employee", "role_id": gone}})
		require.Equal(t, http.StatusCreated, code, "%+v", resp)
		code, resp = shop.fn(shop.owner, "deleteCustomRole", map[string]any{"role_id": gone})
		require.Equal(t, http.StatusOK, code, "%+v", resp)
		if err := accept(email); err == nil {
			require.False(t, slices.Contains(shop.may(shop.companyID, email, "StockMovement"), "StockMovement"))
		}
	})
}
