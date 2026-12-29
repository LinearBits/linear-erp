package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func logUserRepoError(ctx context.Context, event, step string, err error) error {
	level := slog.LevelError
	if logging.IsContextCanceled(err) {
		level = slog.LevelInfo
	}
	logging.InfraEvent(
		ctx, level, event,
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, "auth.user_repo"),
		slog.String(logging.FieldFailureStep, step),
		slog.String(logging.FieldErrorKind, string(logging.ClassifyDBError(err))),
	)
	return err
}

const effectiveUserRolePredicate = `
		  ur.deleted_at IS NULL
		  AND ur.is_active = true
		  AND (ur.status IS NULL OR BTRIM(ur.status) = '' OR LOWER(BTRIM(ur.status)) = 'active')
		  AND (ur.valid_from IS NULL OR ur.valid_from <= NOW())
		  AND (ur.expires_at IS NULL OR ur.expires_at > NOW())`

// openCompanyRolePredicate (appended to the effective-role predicate) keeps
// a company assignment only while its company is open: not deleted, switched
// off or archived. Sign-in, landing, switching and the per-company checks use
// it, so a closed company's roles stop granting access at once; directories
// still list those roles so they can be revoked.
const openCompanyRolePredicate = `
		  AND (ur.company_id IS NULL OR EXISTS (
			SELECT 1 FROM companies oc
			WHERE oc.id = ur.company_id AND oc.tenant_id = ur.tenant_id
			  AND oc.deleted_at IS NULL AND COALESCE(oc.is_active, true) AND NOT COALESCE(oc.archived, false)))`

// FindByEmail looks up a user by email. When ctx carries no tenant scope this
// is INTENTIONALLY a cross-tenant lookup: it backs pre-authentication flows
// (login without a resolved workspace, password reset, OIDC/OAuth login) that
// must discover which tenant an email belongs to before any tenant can be
// set. users is FORCE ROW LEVEL SECURITY, so this discovery query bypasses
// RLS. Callers re-scope ctx to the found row's own tenant_id (see
// resolveTenantAndRole) before any further reads, so bypassing only this
// initial discovery step does not widen access.
func (r *postgresUserRepository) FindByEmail(ctx context.Context, email string) (*types.User, error) {
	scope := tenant.FromContext(ctx)
	q := `SELECT ` + userColumns + ` FROM workspace_members WHERE email = $1 AND deleted_at IS NULL`
	args := []any{email}
	if scope.TenantID != "" {
		q += ` AND tenant_id = $2`
		args = append(args, scope.TenantID)
	} else {
		// A LinearBits member's accounts share the member's email across
		// workspaces and are signed in to through LinearBits: discovery
		// without a workspace finds the one account the email names among
		// the rest.
		q += ` AND NOT linearbits_member AND NOT COALESCE(pos_only, false)`
		ctx = tenant.BypassContext(ctx)
	}

	u, err := scanUser(r.readQuerier(ctx).QueryRow(ctx, q, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, types.ErrUserNotFound
	}
	if err != nil {
		return nil, logUserRepoError(ctx, "auth.user_repo.find_by_email_failed", "find_by_email", fmt.Errorf("find user by email: %w", err))
	}
	return u, nil
}

// FindByID looks up a user by id. When ctx carries no tenant scope this is
// INTENTIONALLY a cross-tenant lookup, for the same reason as FindByEmail:
// pre-authentication flows (refresh-token exchange before the tenant claim
// is re-applied, password-reset-token confirmation) resolve a trusted id from
// a non-Postgres source (a Redis-backed refresh/reset token record) and must
// look the user up before a tenant is known, so the lookup bypasses the
// FORCE ROW LEVEL SECURITY on users.
func (r *postgresUserRepository) FindByID(ctx context.Context, id string) (*types.User, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, apperr.BadRequest("user_id is required")
	}
	scope := tenant.FromContext(ctx)
	q := `SELECT ` + userColumns + ` FROM workspace_members WHERE id = $1 AND deleted_at IS NULL`
	args := []any{id}
	if scope.TenantID != "" {
		q += ` AND tenant_id = $2`
		args = append(args, scope.TenantID)
	} else {
		ctx = tenant.BypassContext(ctx)
	}

	u, err := scanUser(r.readQuerier(ctx).QueryRow(ctx, q, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, types.ErrUserNotFound
	}
	if err != nil {
		return nil, logUserRepoError(ctx, "auth.user_repo.find_by_id_failed", "find_by_id", fmt.Errorf("find user by id: %w", err))
	}
	return u, nil
}

func (r *postgresUserRepository) FindByEmployeeID(ctx context.Context, employeeID string) (*types.User, error) {
	employeeID = strings.TrimSpace(employeeID)
	if employeeID == "" {
		return nil, apperr.BadRequest("employee_id is required")
	}
	scope := tenant.FromContext(ctx)
	q := `SELECT ` + userColumns + ` FROM workspace_members WHERE employee_id = $1 AND deleted_at IS NULL`
	args := []any{employeeID}
	if scope.TenantID != "" {
		q += ` AND tenant_id = $2`
		args = append(args, scope.TenantID)
	}

	u, err := scanUser(r.readQuerier(ctx).QueryRow(ctx, q, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, types.ErrUserNotFound
	}
	if err != nil {
		return nil, logUserRepoError(ctx, "auth.user_repo.find_user_by_employee_id_failed", "find_user_by_employee_id", fmt.Errorf("find user by employee id: %w", err))
	}
	return u, nil
}

// FindByIDForAuth loads a user by id WITHOUT a tenant_id filter. The id must
// originate from verified auth claims (the caller's own identity), never from
// request-supplied input. Use FindByID for any tenant-scoped lookup of an
// arbitrary user. Audited callers (B-012): RefreshToken, UpdateCurrentUser,
// Logout, TrackSession and GetCurrentUser — all resolve the authenticated principal's own id, so omitting the tenant
// filter is safe.
func (r *postgresUserRepository) FindByIDForAuth(ctx context.Context, id string) (*types.User, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, apperr.BadRequest("user_id is required")
	}
	// Principal lookup by verified auth id is cross-tenant by design. users is
	// FORCE RLS, so an empty request scope would hide the caller's own row.
	ctx = tenant.BypassContext(ctx)
	q := `SELECT ` + userColumns + ` FROM workspace_members WHERE id = $1 AND deleted_at IS NULL`
	u, err := scanUser(r.readQuerier(ctx).QueryRow(ctx, q, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, types.ErrUserNotFound
	}
	if err != nil {
		return nil, logUserRepoError(ctx, "auth.user_repo.find_user_by_id_auth_failed", "find_user_by_id_auth", fmt.Errorf("find user by id (auth): %w", err))
	}
	return u, nil
}

func (r *postgresUserRepository) GetCompanyTenantID(ctx context.Context, companyID string) (string, error) {
	cid := strings.TrimSpace(companyID)
	if cid == "" {
		return "", nil
	}
	var tenantID string
	err := r.readQuerier(ctx).QueryRow(ctx, `
		SELECT COALESCE(tenant_id::text, '') FROM companies
		WHERE id::text = $1 AND deleted_at IS NULL AND COALESCE(is_active, true) AND NOT COALESCE(archived, false)
		LIMIT 1
	`, cid).Scan(&tenantID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", logUserRepoError(ctx, "auth.user_repo.get_company_tenant_id_failed", "get_company_tenant_id", fmt.Errorf("get company tenant_id: %w", err))
	}
	return tenantID, nil
}

// GetCompanyDisplayName returns the company name for invitation emails and UI copy.
func (r *postgresUserRepository) GetCompanyDisplayName(ctx context.Context, companyID string) (string, error) {
	cid := strings.TrimSpace(companyID)
	if cid == "" {
		return "", nil
	}
	var name string
	err := r.readQuerier(ctx).QueryRow(ctx, `
		SELECT COALESCE(name, '') FROM companies WHERE id::text = $1 AND deleted_at IS NULL LIMIT 1
	`, cid).Scan(&name)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", logUserRepoError(ctx, "auth.user_repo.get_company_name_failed", "get_company_name", fmt.Errorf("get company name: %w", err))
	}
	return name, nil
}

// GetTenantMFAEnforcement reads tenants.mfa_enforcement. The system lookup's
// tenant carries no policy columns, so sign-in reads the stored one here.
func (r *postgresUserRepository) GetTenantMFAEnforcement(ctx context.Context, tenantID string) (string, error) {
	tid := strings.TrimSpace(tenantID)
	if tid == "" {
		return "off", nil
	}
	var policy string
	err := r.readQuerier(ctx).QueryRow(ctx, `
		SELECT COALESCE(mfa_enforcement, 'off') FROM tenants WHERE id::text = $1 LIMIT 1
	`, tid).Scan(&policy)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "off", nil
		}
		return "", logUserRepoError(ctx, "auth.user_repo.get_tenant_mfa_enforcement_failed", "get_tenant_mfa_enforcement", fmt.Errorf("get tenant mfa enforcement: %w", err))
	}
	return policy, nil
}

// GetTenantLifecycle reads whether a tenant is live. Sign-in runs before a
// tenant scope exists, so the read bypasses RLS (it is keyed by id). An
// archived tenant is closed like a deactivated one.
func (r *postgresUserRepository) GetTenantLifecycle(ctx context.Context, tenantID string) (string, error) {
	tid := strings.TrimSpace(tenantID)
	if tid == "" {
		return "", nil
	}
	var deleted, active bool
	bctx := tenant.BypassContext(ctx)
	err := r.readQuerier(bctx).QueryRow(bctx, `
		SELECT deleted_at IS NOT NULL, COALESCE(is_active, TRUE) AND NOT COALESCE(archived, FALSE)
		  FROM tenants WHERE id::text = $1 LIMIT 1
	`, tid).Scan(&deleted, &active)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", logUserRepoError(ctx, "auth.user_repo.get_tenant_lifecycle_failed", "get_tenant_lifecycle", fmt.Errorf("get tenant lifecycle: %w", err))
	}
	switch {
	case deleted:
		return "deleted", nil
	case !active:
		return "suspended", nil
	}
	return "active", nil
}

// SetDeveloperMode toggles developer_mode on the users row.
func (r *postgresUserRepository) SetDeveloperMode(ctx context.Context, userID string, enabled bool) error {
	uid := strings.TrimSpace(userID)
	if uid == "" {
		return fmt.Errorf("user id is required")
	}
	_, err := r.querier(ctx).Exec(ctx, `
		UPDATE workspace_members SET developer_mode = $1, updated_at = NOW() WHERE id = $2
	`, enabled, uid)
	if err != nil {
		return err
	}
	return crud.PublishUpdated(rulehooks.Settled(ctx), "User", uid, nil, map[string]any{
		"id": uid, "developer_mode": enabled,
	})
}

// ResolveTenantForUser returns the tenant_id from the user's most recently created
// active user_roles record. Used as a fallback when the user row itself has NULL tenant_id.
func (r *postgresUserRepository) ResolveTenantForUser(ctx context.Context, userID string) (string, error) {
	var tenantID string
	err := r.readQuerier(ctx).QueryRow(ctx, `
		SELECT COALESCE(tenant_id::text, '')
		FROM user_roles ur
		WHERE ur.member_id = $1
		  AND ur.tenant_id IS NOT NULL
		  AND `+effectiveUserRolePredicate+openCompanyRolePredicate+`
		ORDER BY ur.created_at DESC
		LIMIT 1
	`, userID).Scan(&tenantID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil // no rows is not an error; caller handles empty string
		}
		return "", logUserRepoError(ctx, "auth.user_repo.resolve_tenant_failed", "resolve_tenant", fmt.Errorf("resolve tenant for user: %w", err))
	}
	return tenantID, nil
}

func nullJSONB(b json.RawMessage) any {
	return conv.NullIfEmptyBytes(b)
}

// nullString returns nil for empty s so the DB column gets NULL (e.g. platform user tenant_id).
func nullString(s string) any {
	return conv.NullIfEmpty(s)
}

func (r *postgresUserRepository) ListByTenant(
	ctx context.Context,
	tenantID string,
	limit, offset int,
) ([]types.User, int64, error) {
	if limit <= 0 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	var total int64
	if err := r.readQuerier(ctx).QueryRow(ctx, `SELECT count(*) FROM workspace_members WHERE tenant_id = $1 AND deleted_at IS NULL`, tenantID).Scan(&total); err != nil {
		return nil, 0, logUserRepoError(ctx, "auth.user_repo.count_by_tenant_failed", "count_by_tenant", fmt.Errorf("count users by tenant: %w", err))
	}
	listQ := `SELECT ` + userColumns + ` FROM workspace_members WHERE tenant_id = $1 AND deleted_at IS NULL ORDER BY created_at DESC LIMIT $2 OFFSET $3`
	rows, err := r.readQuerier(ctx).Query(ctx, listQ, tenantID, limit, offset)
	if err != nil {
		return nil, 0, logUserRepoError(ctx, "auth.user_repo.list_by_tenant_failed", "list_by_tenant", fmt.Errorf("list users by tenant: %w", err))
	}
	defer rows.Close()

	users, err := scanUsers(rows)
	if err != nil {
		return nil, 0, logUserRepoError(ctx, "auth.user_repo.scan_user_row_failed", "scan_user_row", fmt.Errorf("scan user row: %w", err))
	}
	return users, total, nil
}

// ListUsers lists the tenant's users: members of filter.CompanyID when set
// (an effective role there, or a tenant-wide one), whose email or name
// contains filter.Query, with filter.Status, newest first.
func (r *postgresUserRepository) ListUsers(ctx context.Context, filter types.UserListFilter) ([]types.User, int64, error) {
	ctx = postgres.ReadQueryCtx(ctx, r.db)
	limit, offset := filter.Limit, filter.Offset
	if limit <= 0 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	args := []any{strings.TrimSpace(filter.TenantID)}
	where := `tenant_id = $1 AND deleted_at IS NULL`
	if companyID := strings.TrimSpace(filter.CompanyID); companyID != "" {
		args = append(args, companyID)
		where += fmt.Sprintf(` AND EXISTS (
		SELECT 1 FROM user_roles ur
		WHERE ur.member_id = workspace_members.id
			AND ur.tenant_id = workspace_members.tenant_id
			AND `+effectiveUserRolePredicate+`
			AND (ur.company_id::text = $%d OR ur.company_id IS NULL OR ur.company_id = '')
	)`, len(args))
	}
	if query := strings.TrimSpace(filter.Query); query != "" {
		args = append(args, "%"+escapeLike(query)+"%")
		where += fmt.Sprintf(` AND (email ILIKE $%d ESCAPE '\' OR full_name ILIKE $%d ESCAPE '\')`, len(args), len(args))
	}
	if status := strings.ToLower(strings.TrimSpace(filter.Status)); status != "" {
		args = append(args, status)
		where += fmt.Sprintf(` AND lower(COALESCE(status, '')) = $%d`, len(args))
	}
	var total int64
	if err := r.readQuerier(ctx).QueryRow(ctx, `SELECT count(*) FROM workspace_members WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, logUserRepoError(ctx, "auth.user_repo.count_users_failed", "count_users", fmt.Errorf("count users: %w", err))
	}
	pageArgs := append(append([]any{}, args...), limit, offset)
	listQ := fmt.Sprintf(`SELECT `+userColumns+` FROM workspace_members WHERE `+where+` ORDER BY created_at DESC, id LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2)
	rows, err := r.readQuerier(ctx).Query(ctx, listQ, pageArgs...)
	if err != nil {
		return nil, 0, logUserRepoError(ctx, "auth.user_repo.list_users_failed", "list_users", fmt.Errorf("list users: %w", err))
	}
	defer rows.Close()
	users, err := scanUsers(rows)
	if err != nil {
		return nil, 0, logUserRepoError(ctx, "auth.user_repo.scan_user_row_failed", "scan_user_row", fmt.Errorf("scan user row: %w", err))
	}
	return users, total, nil
}

// escapeLike makes a search term literal inside a LIKE pattern.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// ListByTenantForCompany returns users in the tenant that belong to the given company
// (an effective role there, or a tenant-wide role). When companyID is empty,
// delegates to ListByTenant.
func (r *postgresUserRepository) ListByTenantForCompany(
	ctx context.Context,
	tenantID, companyID string,
	limit, offset int,
) ([]types.User, int64, error) {
	ctx = postgres.ReadQueryCtx(ctx, r.db)
	if strings.TrimSpace(companyID) == "" {
		return r.ListByTenant(ctx, tenantID, limit, offset)
	}
	if limit <= 0 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	companyID = strings.TrimSpace(companyID)
	// A member holds an effective role in the company, or a tenant-wide one
	// (tenant administrators belong to every company of the tenant).
	member := `tenant_id = $1 AND deleted_at IS NULL AND EXISTS (
		SELECT 1 FROM user_roles ur
		WHERE ur.member_id = workspace_members.id
			AND ur.tenant_id = workspace_members.tenant_id
			AND ` + effectiveUserRolePredicate + `
			AND (ur.company_id::text = $2 OR ur.company_id IS NULL OR ur.company_id = '')
	)`
	var total int64
	if err := r.readQuerier(ctx).QueryRow(ctx, `SELECT count(*) FROM workspace_members WHERE `+member, tenantID, companyID).Scan(&total); err != nil {
		return nil, 0, logUserRepoError(ctx, "auth.user_repo.count_users_by_tenant_company_failed", "count_users_by_tenant_company", fmt.Errorf("count users by tenant/company: %w", err))
	}
	listQ := `SELECT ` + userColumns + ` FROM workspace_members WHERE ` + member + ` ORDER BY created_at DESC LIMIT $3 OFFSET $4`
	rows, err := r.readQuerier(ctx).Query(ctx, listQ, tenantID, companyID, limit, offset)
	if err != nil {
		return nil, 0, logUserRepoError(ctx, "auth.user_repo.list_users_by_tenant_company_failed", "list_users_by_tenant_company", fmt.Errorf("list users by tenant/company: %w", err))
	}
	defer rows.Close()

	users, err := scanUsers(rows)
	if err != nil {
		return nil, 0, logUserRepoError(ctx, "auth.user_repo.scan_user_row_failed", "scan_user_row", fmt.Errorf("scan user row: %w", err))
	}
	return users, total, nil
}
