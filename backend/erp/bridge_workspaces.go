package erp

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workspacedata"
)

type workspaceCompanyQuery struct {
	TenantID      string
	UserID        string
	WorkspaceRole string
	EveryCompany  bool
}

// ListWorkspacesForEmail lists every active ERP workspace the member with
// this verified email can open: their role there (workspaceRole), the
// companies their account there can open, and the workspace's enabled
// modules. A workspace where their account holds no role is left out, since
// it would not open.
func (r *Runtime) ListWorkspacesForEmail(ctx context.Context, email string) ([]WorkspaceSummary, error) {
	return r.listWorkspaces(ctx, email, nil)
}

// ListWorkspacesForProfile uses the Pad profile link for linked accounts and
// the verified email for legacy accounts that have yet to be linked.
func (r *Runtime) ListWorkspacesForProfile(ctx context.Context, profileID, verifiedEmail string) ([]WorkspaceSummary, error) {
	return r.listWorkspaces(ctx, verifiedEmail, &profileID)
}

func (r *Runtime) listWorkspaces(ctx context.Context, email string, profileID *string) ([]WorkspaceSummary, error) {
	accounts, err := r.workspaceAccounts(ctx, email, "", profileID)
	if err != nil {
		return nil, err
	}
	bctx := tenant.BypassContext(ctx)
	workspaces := make([]WorkspaceSummary, 0, len(accounts))
	companyQueries := make([]workspaceCompanyQuery, 0, len(accounts))
	tenantIDs := make([]string, 0, len(accounts))
	for _, acct := range accounts {
		ws := acct.WorkspaceSummary
		ri, err := r.workspaceRole(ctx, ws.ERPUserID, ws.TenantID, "")
		if err != nil {
			return nil, fmt.Errorf("erp workspace role: %w", err)
		}
		if ri == nil {
			continue
		}
		ws.Role = ri.RoleType
		workspaces = append(workspaces, ws)
		tenantIDs = append(tenantIDs, ws.TenantID)
		companyQueries = append(companyQueries, workspaceCompanyQuery{
			TenantID:      ws.TenantID,
			UserID:        ws.ERPUserID,
			WorkspaceRole: ri.RoleType,
			EveryCompany:  seesEveryCompany(ri),
		})
	}
	if len(workspaces) == 0 {
		return workspaces, nil
	}

	companiesByTenant, err := r.listBatchCompaniesForUsers(bctx, companyQueries)
	if err != nil {
		logging.LogInfraWarning(ctx, "erp.bridge.list_companies_failed", "erp.Runtime.ListWorkspacesForEmail", "list_companies", err)
	}
	modulesByTenant, err := r.listEnabledTenantModulesBatch(bctx, tenantIDs)
	if err != nil {
		logging.LogInfraWarning(ctx, "erp.bridge.list_modules_failed", "erp.Runtime.ListWorkspacesForEmail", "list_modules", err)
	}

	for i := range workspaces {
		ws := &workspaces[i]
		if companies, ok := companiesByTenant[ws.TenantID]; ok {
			ws.Companies = companies
			if ws.DefaultCompanyID == "" && len(companies) > 0 {
				ws.DefaultCompanyID = companies[0].ID
			}
		}
		if mods, ok := modulesByTenant[ws.TenantID]; ok {
			ws.EnabledModules = mods
		}
	}
	return workspaces, nil
}

// workspaceAccount is a member's account in one workspace: what LinearBits
// lists, plus the employee record a session there carries. Role and
// companies are not loaded.
type workspaceAccount struct {
	WorkspaceSummary
	EmployeeID string
}

// workspaceAccounts finds the member's account in each active workspace, or
// in tenantID alone when it is set. A member holds one account per workspace
// (see AcceptInvitationForEmail); an older account without a tenant of its
// own is found through its grants.
func (r *Runtime) workspaceAccounts(ctx context.Context, email, tenantID string, profileID *string) ([]workspaceAccount, error) {
	return r.accountsInWorkspaces(ctx, email, tenantID, profileID, workspaceIsOpen)
}

const (
	workspaceIsOpen = `t.deleted_at IS NULL AND t.is_active = true AND COALESCE(t.archived, false) = false`
	// workspaceCanBeRestored: its owner can still bring it back.
	workspaceCanBeRestored = `t.deleted_at IS NOT NULL AND EXISTS (
			SELECT 1 FROM workspace_deletions d
			 WHERE d.tenant_id = t.id AND d.status = 'deleted' AND d.erase_after > now() AND ` + workspacedata.DeletedByMemberSQL + `)`
)

// accountsInWorkspaces is workspaceAccounts for the workspaces that match
// which, a condition on tenants t.
func (r *Runtime) accountsInWorkspaces(ctx context.Context, email, tenantID string, profileID *string, which string) ([]workspaceAccount, error) {
	normalized := normalizeEmail(email)
	if r == nil || r.app == nil || r.app.DBPool() == nil || normalized == "" {
		return nil, nil
	}
	var onlyTenant any
	if tenantID != "" {
		onlyTenant = tenantID
	}
	var padProfile any
	if profileID != nil {
		padProfile = nullableUUID(*profileID)
	}
	rows, err := r.app.DBPool().Query(tenant.BypassContext(ctx), `
		WITH member_accounts AS (
			SELECT u.id AS user_id,
			       u.email,
			       COALESCE(u.tenant_id, ur.tenant_id) AS tenant_id,
			       COALESCE(u.default_company_id, '') AS default_company_id,
			       COALESCE(u.employee_id::text, '') AS employee_id,
			       (u.user_id IS NOT NULL) AS profile_linked,
			       u.created_at
			  FROM workspace_members u
			  LEFT JOIN user_roles ur
			    ON ur.member_id = u.id
			   AND u.tenant_id IS NULL
			   AND ur.deleted_at IS NULL
			   AND COALESCE(ur.is_active, true) = true
			   AND ur.tenant_id IS NOT NULL
			 WHERE (u.user_id = $3::uuid OR (lower(u.email) = $1 AND COALESCE(u.is_verified, true) = true AND (NOT $4 OR u.user_id IS NULL)))
			   AND u.deleted_at IS NULL
			   AND NOT COALESCE(u.pos_only, false)
			   AND COALESCE(u.status, 'active') = 'active'
			   AND COALESCE(u.tenant_id, ur.tenant_id) IS NOT NULL
		)
		SELECT DISTINCT ON (t.id)
		       t.id::text,
		       t.name,
		       COALESCE(t.code, ''),
		       COALESCE(t.tenant_type, 'organization'),
		       COALESCE(t.host, ''),
		       COALESCE(t.industry, ''),
		       COALESCE(t.subscription_plan, ''),
		       ma.user_id,
		       ma.email,
		       ma.default_company_id,
		       ma.employee_id,
		       ma.profile_linked
		  FROM member_accounts ma
		  JOIN tenants t ON t.id = ma.tenant_id
		 WHERE `+which+`
		   AND COALESCE(t.tenant_type, 'organization') <> 'system'
		   AND ($2::uuid IS NULL OR t.id = $2::uuid)
		 ORDER BY t.id, ($4 AND ma.profile_linked) DESC, ma.created_at ASC`, normalized, onlyTenant, padProfile, profileID != nil)
	if err != nil {
		return nil, fmt.Errorf("erp list workspaces: %w", err)
	}
	defer rows.Close()

	var out []workspaceAccount
	for rows.Next() {
		var a workspaceAccount
		if err := rows.Scan(
			&a.TenantID,
			&a.TenantName,
			&a.TenantCode,
			&a.TenantType,
			&a.Host,
			&a.Industry,
			&a.SubscriptionPlan,
			&a.ERPUserID,
			&a.Email,
			&a.DefaultCompanyID,
			&a.EmployeeID,
			&a.ProfileLinked,
		); err != nil {
			return nil, fmt.Errorf("erp scan workspace: %w", err)
		}
		a.Companies = []CompanySummary{}
		a.EnabledModules = []string{}
		a.LaunchPath = "/dashboard"
		out = append(out, a)
	}
	return out, rows.Err()
}

// effectiveGrant limits a user_roles join to the grants in force, as the
// ERP's own sessions read them: a suspended, not yet valid or expired grant
// neither lists its company nor lends it a role.
const effectiveGrant = `ur.deleted_at IS NULL
		   AND COALESCE(ur.is_active, true) = true
		   AND (ur.status IS NULL OR BTRIM(ur.status) = '' OR LOWER(BTRIM(ur.status)) = 'active')
		   AND (ur.valid_from IS NULL OR ur.valid_from <= now())
		   AND (ur.expires_at IS NULL OR ur.expires_at > now())`

// strongestRole is the highest-privilege of an account's grants in a company,
// ranked as the ERP's sessions rank them, else fallback. Role names do not
// sort by privilege: MAX() made a tenant_admin with a viewer grant a viewer.
func strongestRole(roles []string, fallback string) string {
	best, bestLevel := "", 0
	for _, role := range roles {
		role = strings.TrimSpace(role)
		if role == "" {
			continue
		}
		level := authcore.ResolverLevel(role)
		if best == "" || level < bestLevel || (level == bestLevel && role < best) {
			best, bestLevel = role, level
		}
	}
	if best == "" {
		return fallback
	}
	return best
}

// listTenantCompaniesForUser lists the workspace's active companies the
// account can open: those it holds a grant in, or all of them when its role
// administers the whole workspace. A company's role is the account's
// strongest there, else workspaceRole.
func (r *Runtime) listTenantCompaniesForUser(ctx context.Context, tenantID, userID, workspaceRole string, everyCompany bool) ([]CompanySummary, error) {
	rows, err := r.app.DBPool().Query(ctx, `
		SELECT c.id,
		       c.name,
		       COALESCE(c.code, ''),
		       COALESCE(NULLIF(lower(btrim(c.settings->>'host')), ''), ''),
		       COALESCE(c.currency, ''),
		       COALESCE(array_agg(ur.role_type) FILTER (WHERE COALESCE(ur.role_type, '') <> ''), '{}') AS role_types
		  FROM companies c
		  LEFT JOIN user_roles ur
		    ON ur.member_id = $2
		   AND ur.tenant_id = $1::uuid
		   AND `+effectiveGrant+`
		   AND (ur.company_id = c.id OR ur.company_id IS NULL)
		 WHERE c.tenant_id = $1::uuid
		   AND c.deleted_at IS NULL
		   AND c.is_active = true
		   AND COALESCE(c.archived, false) = false
		   AND (ur.id IS NOT NULL OR $3)
		 GROUP BY c.id, c.name, c.code, c.settings, c.currency
		 ORDER BY c.name ASC`, tenantID, userID, everyCompany)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]CompanySummary, 0)
	for rows.Next() {
		var c CompanySummary
		var roles []string
		if err := rows.Scan(&c.ID, &c.Name, &c.Code, &c.Host, &c.Currency, &roles); err != nil {
			return nil, err
		}
		c.Role = strongestRole(roles, workspaceRole)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *Runtime) listBatchCompaniesForUsers(ctx context.Context, queries []workspaceCompanyQuery) (map[string][]CompanySummary, error) {
	out := make(map[string][]CompanySummary, len(queries))
	if len(queries) == 0 {
		return out, nil
	}
	tenantIDs := make([]string, len(queries))
	userIDs := make([]string, len(queries))
	workspaceRoles := make([]string, len(queries))
	everyCompanies := make([]bool, len(queries))
	for i, q := range queries {
		tenantIDs[i] = q.TenantID
		userIDs[i] = q.UserID
		workspaceRoles[i] = q.WorkspaceRole
		everyCompanies[i] = q.EveryCompany
		out[q.TenantID] = []CompanySummary{}
	}
	rows, err := r.app.DBPool().Query(ctx, `
		SELECT inp.tenant_id::text,
		       c.id,
		       c.name,
		       COALESCE(c.code, ''),
		       COALESCE(NULLIF(lower(btrim(c.settings->>'host')), ''), ''),
		       COALESCE(c.currency, ''),
		       inp.workspace_role,
		       COALESCE(array_agg(ur.role_type) FILTER (WHERE COALESCE(ur.role_type, '') <> ''), '{}') AS role_types
		  FROM UNNEST($1::uuid[], $2::uuid[], $3::text[], $4::boolean[])
		       AS inp(tenant_id, user_id, workspace_role, every_company)
		  JOIN companies c
		    ON c.tenant_id = inp.tenant_id
		   AND c.deleted_at IS NULL
		   AND c.is_active = true
		   AND COALESCE(c.archived, false) = false
		  LEFT JOIN user_roles ur
		    ON ur.member_id = inp.user_id
		   AND ur.tenant_id = inp.tenant_id
		   AND `+effectiveGrant+`
		   AND (ur.company_id = c.id OR ur.company_id IS NULL)
		 WHERE (ur.id IS NOT NULL OR inp.every_company)
		 GROUP BY inp.tenant_id, inp.workspace_role, c.id, c.name, c.code, c.settings, c.currency
		 ORDER BY inp.tenant_id, c.name ASC`, tenantIDs, userIDs, workspaceRoles, everyCompanies)
	if err != nil {
		return out, err
	}
	defer rows.Close()

	for rows.Next() {
		var tid, workspaceRole string
		var c CompanySummary
		var roles []string
		if err := rows.Scan(&tid, &c.ID, &c.Name, &c.Code, &c.Host, &c.Currency, &workspaceRole, &roles); err != nil {
			return out, err
		}
		c.Role = strongestRole(roles, workspaceRole)
		out[tid] = append(out[tid], c)
	}
	return out, rows.Err()
}

// listEnabledTenantModulesBatch lists the module codes that are on for each
// workspace as a whole. Most apps have no stored row (they are always on, or on
// by default), so the stored switches are laid over the shop's defaults the way
// Host.IsModuleEnabled reads them.
func (r *Runtime) listEnabledTenantModulesBatch(ctx context.Context, tenantIDs []string) (map[string][]string, error) {
	out := make(map[string][]string, len(tenantIDs))
	if len(tenantIDs) == 0 {
		return out, nil
	}
	stored := make(map[string]map[string]bool, len(tenantIDs))
	for _, tid := range tenantIDs {
		out[tid] = []string{}
		stored[tid] = map[string]bool{}
	}
	rows, err := r.app.DBPool().Query(ctx, `
		SELECT tm.tenant_id::text, m.code,
		       bool_or(tm.enabled AND COALESCE(tm.status, 'active') = 'active'
		         AND (tm.subscription_type IS DISTINCT FROM 'trial' OR tm.trial_ends_at IS NULL OR tm.trial_ends_at > now()))
		  FROM tenant_modules tm
		  JOIN modules m ON m.id = tm.module_id
		 WHERE tm.tenant_id = ANY($1::uuid[])
		   AND tm.deleted_at IS NULL
		   AND tm.company_id IS NULL
		   AND m.deleted_at IS NULL
		   AND COALESCE(m.code, '') <> ''
		 GROUP BY tm.tenant_id, m.code`, tenantIDs)
	if err != nil {
		return out, err
	}
	defer rows.Close()

	for rows.Next() {
		var tid, code string
		var on bool
		if err := rows.Scan(&tid, &code, &on); err != nil {
			return out, err
		}
		stored[tid][pluginkit.PluginIDForModuleCode(code)] = on
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	manifests := pluginkit.DefaultRegistry().All()
	for tid, switches := range stored {
		isSystem := tenant.IsSystemTenant(tid)
		for _, m := range manifests {
			on, found := switches[m.ID]
			if !found {
				if isSystem {
					on = true
				} else {
					on = pluginkit.ShopModuleEnabledByDefault(m)
				}
			}
			if on || pluginkit.IsEssentialShopModule(m) || pluginkit.IsShopProvider(m) {
				out[tid] = append(out[tid], pluginkit.ModuleCodeFor(m.ID))
			}
		}
		slices.Sort(out[tid])
		out[tid] = slices.Compact(out[tid])
	}
	return out, nil
}

// ListAllTenants returns a cross-tenant overview for the Pad Platform Owner's
// ERP control plane.
func (r *Runtime) ListAllTenants(ctx context.Context, limit int) ([]TenantOverview, error) {
	if r == nil || r.app == nil || r.app.DBPool() == nil {
		return []TenantOverview{}, nil
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	bctx := tenant.BypassContext(ctx)
	rows, err := r.app.DBPool().Query(bctx, `
		SELECT t.id::text,
		       t.name,
		       COALESCE(t.code, ''),
		       COALESCE(t.tenant_type, 'organization'),
		       COALESCE(t.owner_profile_id::text, ''),
		       COALESCE(t.host, ''),
		       COALESCE(t.industry, ''),
		       COALESCE(t.subscription_plan, ''),
		       t.is_active,
		       (SELECT count(*) FROM companies c WHERE c.tenant_id = t.id AND c.deleted_at IS NULL AND c.is_active = true),
		       (SELECT count(*) FROM workspace_members u WHERE u.tenant_id = t.id AND u.deleted_at IS NULL AND COALESCE(u.status, 'active') = 'active'),
		       t.created_at
		  FROM tenants t
		 WHERE t.deleted_at IS NULL
		 ORDER BY CASE COALESCE(t.tenant_type, 'organization')
		            WHEN 'organization' THEN 0
		            WHEN 'personal' THEN 1
		            ELSE 2
		          END, t.created_at DESC
		 LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("erp list tenants: %w", err)
	}
	defer rows.Close()

	out := make([]TenantOverview, 0)
	for rows.Next() {
		var row TenantOverview
		if err := rows.Scan(
			&row.TenantID,
			&row.Name,
			&row.Code,
			&row.TenantType,
			&row.OwnerProfileID,
			&row.Host,
			&row.Industry,
			&row.SubscriptionPlan,
			&row.IsActive,
			&row.CompanyCount,
			&row.UserCount,
			&row.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	tenantIDs := make([]string, len(out))
	for i := range out {
		tenantIDs[i] = out[i].TenantID
	}
	modules, err := r.listEnabledTenantModulesBatch(bctx, tenantIDs)
	if err != nil {
		return nil, fmt.Errorf("erp list tenant modules: %w", err)
	}
	for i := range out {
		out[i].EnabledModules = len(modules[out[i].TenantID])
	}
	return out, nil
}
