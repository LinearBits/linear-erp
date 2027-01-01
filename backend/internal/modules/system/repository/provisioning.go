package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/defaultimage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitlements"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Repository is the system data access: tenants, companies and settings plus
// tenant provisioning. *PostgresRepository implements it.
type Repository interface {
	SystemRepository
	Provisioning
}

// Provisioning groups the data-access operations used by tenant provisioning.
// The service owns orchestration; the repository owns persistence and the
// transaction-scoped concurrency guard.
type Provisioning interface {
	// ProvisioningOwnerAccount returns the account that owns the workspace an
	// operator provisions for email, creating a LinearBits member account
	// when none can (ErrOwnerAccountUnavailable when one is in the way).
	ProvisioningOwnerAccount(ctx context.Context, email string) (string, error)
	// LockProvisioningOwner returns ErrWorkspaceProvisioningInProgress when
	// another transaction owns the account's provisioning lock.
	LockProvisioningOwner(ctx context.Context, userID string) error
	// FindOwnerWorkspace returns the workspace the user already belongs to;
	// TenantID is "" when they have none.
	FindOwnerWorkspace(ctx context.Context, userID string) (OwnerWorkspace, error)
	// CreateWorkspace inserts the tenant and its first company. It returns
	// ErrHostTaken when another workspace holds the host.
	CreateWorkspace(ctx context.Context, w NewWorkspace) error
	// AttachOwnerToTenant retires the account's signup role and fills the
	// user's empty tenant/default fields (idempotent).
	AttachOwnerToTenant(ctx context.Context, userID, tenantID, companyID string) error
	// LinkWorkspaceOwnerProfile records the creator's linked platform profile, if any.
	LinkWorkspaceOwnerProfile(ctx context.Context, userID, tenantID string) error
	// EnsureTenantAdminRoleTenantScope creates the tenant-scoped admin role (idempotent).
	EnsureTenantAdminRoleTenantScope(ctx context.Context, userID, tenantID string, now time.Time) error
	// EnsureCompanyAdminRoleCompanyScope creates the company membership role (idempotent).
	EnsureCompanyAdminRoleCompanyScope(ctx context.Context, userID, tenantID, companyID string, now time.Time) error
	// LoadOwnerAccount reads the account an owner employee record is made
	// from (HR creates the record, through hr.accounts).
	LoadOwnerAccount(ctx context.Context, userID string) (OwnerAccount, error)
	// LinkOwnerEmployee links the account to the employee record HR created
	// for it.
	LinkOwnerEmployee(ctx context.Context, userID, employeeID string) error
	// SeedCoreTenantModules inserts tenant_modules rows for every is_core module (idempotent).
	SeedCoreTenantModules(ctx context.Context, tenantID, createdBy string) error
	// EnableStarterTenantModules activates explicit/industry optional modules at provisioning time (idempotent).
	EnableStarterTenantModules(ctx context.Context, tenantID string, moduleCodes []string, createdBy string) error
	SeedCompanyModules(ctx context.Context, tenantID, companyID, createdBy string) error
	// ApplyPlanModules enables modules listed on a subscription plan's included_modules (idempotent).
	ApplyPlanModules(ctx context.Context, tenantID, planCode, createdBy string) error
}

// NewWorkspace is the tenant and first company a signup creates.
type NewWorkspace struct {
	TenantID  string
	CompanyID string
	Name      string
	Host      string
	Industry  string
	Currency  string
	Timezone  string
	Country   string
	Phone     string
	CreatedBy string
	// PricesIncludeTax is companies.prices_include_tax of the first company.
	PricesIncludeTax bool
}

// OwnerAccount is the account of a workspace owner: its email, trimmed full
// name and the employee record it already links to ("" for none).
type OwnerAccount struct {
	Email      string
	FullName   string
	EmployeeID string
}

// OwnerWorkspace is the workspace a user already belongs to.
type OwnerWorkspace struct {
	TenantID  string
	CompanyID string
	Host      string
}

var (
	ErrOwnerTenantConflict             = errors.New("workspace owner is missing or belongs to another tenant")
	ErrHostTaken                       = errors.New("workspace host is already taken")
	ErrWorkspaceProvisioningInProgress = errors.New("workspace provisioning is in progress")
	ErrOwnerAccountUnavailable         = errors.New("the owner's email holds an account that cannot own a workspace")
)

// ProvisioningOwnerAccount picks, under the same per-email lock as LinearBits
// self-provisioning, the account that will own a workspace a platform
// operator provisions for email: the account that already owns one (so a
// repeated submit replays it, through FindOwnerWorkspace), else a tenant-less
// one that can own one (identity.WorkspaceOwnableSQL), else a new LinearBits
// member account. Platform operator accounts never own a workspace.
func (r *PostgresRepository) ProvisioningOwnerAccount(ctx context.Context, email string) (string, error) {
	q := r.Querier(ctx)
	var locked bool
	if err := q.QueryRow(ctx,
		`SELECT pg_try_advisory_xact_lock(hashtextextended('erp:workspace-member:' || $1::text, 0))`, email,
	).Scan(&locked); err != nil {
		return "", fmt.Errorf("lock workspace owner email: %w", err)
	}
	if !locked {
		return "", ErrWorkspaceProvisioningInProgress
	}
	var userID string
	err := q.QueryRow(ctx, `
		SELECT u.id FROM workspace_members u
		 WHERE lower(u.email) = $1 AND u.deleted_at IS NULL AND NOT u.is_platform_operator
		   AND ((`+identity.WorkspaceOwnableSQL("u", "NULL")+`) OR EXISTS (
		     SELECT 1 FROM tenants t
		      WHERE t.id = u.tenant_id AND t.created_by_id = u.id::text AND t.deleted_at IS NULL))
		 ORDER BY (u.tenant_id IS NOT NULL) DESC, u.created_at ASC
		 LIMIT 1`, email).Scan(&userID)
	if err == nil {
		return userID, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("find workspace owner account: %w", err)
	}
	var blocked bool
	if err := q.QueryRow(ctx, `
		SELECT EXISTS (
		  SELECT 1 FROM workspace_members u
		   WHERE lower(u.email) = $1 AND u.deleted_at IS NULL
		     AND NOT u.is_platform_operator
		     AND ((u.tenant_id IS NULL AND u.linearbits_member)
		          OR EXISTS (SELECT 1 FROM user_roles op
		                      WHERE op.member_id = u.id AND op.tenant_id IS NULL
		                        AND op.role_type = 'platform_admin' AND op.deleted_at IS NULL)))`,
		email).Scan(&blocked); err != nil {
		return "", fmt.Errorf("check workspace owner email: %w", err)
	}
	if blocked {
		return "", ErrOwnerAccountUnavailable
	}
	userID = uuid.NewString()
	name, _, _ := strings.Cut(email, "@")
	if _, err := q.Exec(ctx, `
		INSERT INTO workspace_members (id, tenant_id, email, password_hash, full_name, status, linearbits_member, created_at, updated_at)
		VALUES ($1, NULL, $2, NULL, $3, 'active', true, now(), now())`, userID, email, name); err != nil {
		// users_linearbits_member_unjoined_email_key: a concurrent provisioning
		// created it after this snapshot; the retry finds it.
		if pgerr.IsUniqueViolation(err) {
			return "", ErrWorkspaceProvisioningInProgress
		}
		return "", fmt.Errorf("create workspace owner account: %w", err)
	}
	if tenant.FromContext(ctx).TenantID != "" {
		if err := crud.PublishCreated(rulehooks.Settled(ctx), "User", userID, map[string]any{
			"id": userID, "email": email, "full_name": name, "status": "active",
		}); err != nil {
			return "", fmt.Errorf("announce workspace owner account: %w", err)
		}
	}
	return userID, nil
}

func (r *PostgresRepository) LockProvisioningOwner(ctx context.Context, userID string) error {
	var locked bool
	if err := r.Querier(ctx).QueryRow(ctx, `
		SELECT pg_try_advisory_xact_lock(
			hashtextextended('system:provision:' || $1::text, 0)
		)`, userID).Scan(&locked); err != nil {
		return fmt.Errorf("lock provisioning owner: %w", err)
	}
	if !locked {
		return ErrWorkspaceProvisioningInProgress
	}
	return nil
}

func (r *PostgresRepository) FindOwnerWorkspace(ctx context.Context, userID string) (OwnerWorkspace, error) {
	var w OwnerWorkspace
	// A repeatable-read snapshot can predate the previous lock holder's commit.
	// Locking the user row lets PostgreSQL reject that stale read and retry.
	err := r.Querier(ctx).QueryRow(ctx, `
		SELECT COALESCE(u.tenant_id::text, ''), COALESCE(BTRIM(u.default_company_id), ''), COALESCE(t.host, '')
		FROM workspace_members u
		LEFT JOIN tenants t ON t.id = u.tenant_id AND t.deleted_at IS NULL
		WHERE u.id = $1 AND u.deleted_at IS NULL
		FOR UPDATE OF u`, userID,
	).Scan(&w.TenantID, &w.CompanyID, &w.Host)
	if errors.Is(err, pgx.ErrNoRows) {
		return OwnerWorkspace{}, ErrOwnerTenantConflict
	}
	if err != nil {
		return OwnerWorkspace{}, fmt.Errorf("find owner workspace: %w", err)
	}
	return w, nil
}

func (r *PostgresRepository) CreateWorkspace(ctx context.Context, w NewWorkspace) error {
	code := workspaceCode(w.Name, w.TenantID)
	// A new workspace starts with a monogram logo picked from its name; the owner can change it.
	logo := defaultimage.LogoForName(w.Name)
	if _, err := r.Querier(ctx).Exec(ctx, `
		INSERT INTO tenants (id, name, code, host, industry, subscription_plan, subscription_status, is_active, created_by_id, logo_url)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), 'trial', 'trial', true, NULLIF($6, ''), $7)`,
		w.TenantID, w.Name, code, w.Host, w.Industry, w.CreatedBy, logo,
	); err != nil {
		if pgerr.IsUniqueViolationOf(err, "idx_tenants_host_unique") {
			return ErrHostTaken
		}
		return fmt.Errorf("create tenant: %w", err)
	}
	if _, err := r.Querier(ctx).Exec(ctx, `
		INSERT INTO companies (id, tenant_id, name, code, currency, timezone, country, phone, is_active, created_by_id, prices_include_tax, logo_url)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), NULLIF($8, ''), true, NULLIF($9, ''), $10, $11)`,
		w.CompanyID, w.TenantID, w.Name, code, w.Currency, w.Timezone, w.Country, w.Phone, w.CreatedBy, w.PricesIncludeTax, logo,
	); err != nil {
		return fmt.Errorf("create company: %w", err)
	}
	wsCtx := tenant.WithScope(rulehooks.Settled(ctx), tenant.Scope{TenantID: w.TenantID, CompanyID: w.CompanyID})
	if err := crud.PublishCreated(wsCtx, "Company", w.CompanyID, map[string]any{
		"id": w.CompanyID, "tenant_id": w.TenantID, "name": w.Name, "code": code,
		"currency": w.Currency, "timezone": w.Timezone, "is_active": true,
	}); err != nil {
		return fmt.Errorf("announce company creation: %w", err)
	}
	return nil
}

// workspaceCode is the short code of a workspace and its first company: the
// first ten ASCII letters and digits of the name, upper-cased. Non-ASCII names
// (for example Arabic-only store names) get a short tenant-derived suffix so
// distinct shops do not all collapse to "SHOP".
func workspaceCode(name, tenantID string) string {
	var b strings.Builder
	for _, c := range strings.ToUpper(name) {
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			b.WriteRune(c)
			if b.Len() == 10 {
				break
			}
		}
	}
	if b.Len() == 0 {
		var suffix strings.Builder
		for _, c := range strings.ToUpper(tenantID) {
			if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
				suffix.WriteRune(c)
				if suffix.Len() == 4 {
					break
				}
			}
		}
		if suffix.Len() > 0 {
			return "SHOP-" + suffix.String()
		}
		return "SHOP"
	}
	return b.String()
}

func (r *PostgresRepository) LinkWorkspaceOwnerProfile(ctx context.Context, userID, tenantID string) error {
	if _, err := r.Querier(ctx).Exec(ctx, `
		UPDATE tenants t SET owner_profile_id = u.user_id
		FROM workspace_members u
		WHERE t.id = $1::uuid AND t.owner_profile_id IS NULL
		  AND t.created_by_id = u.id::text AND u.id = $2 AND u.tenant_id = t.id
		  AND u.user_id IS NOT NULL`, tenantID, userID); err != nil {
		return fmt.Errorf("link workspace owner profile: %w", err)
	}
	return nil
}

func (r *PostgresRepository) AttachOwnerToTenant(ctx context.Context, userID, tenantID, companyID string) error {
	wsCtx := tenant.WithScope(rulehooks.Settled(ctx), tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	// The signup role goes first: an account cannot join a tenant while a role
	// row still names it (users_role_assignment_scope_trg), and the owner is a
	// tenant_admin from here on.
	retireTag, err := r.Querier(ctx).Exec(ctx,
		`DELETE FROM user_roles WHERE member_id = $1 AND tenant_id IS NULL AND role_type = 'setup_admin'`,
		userID,
	)
	if err != nil {
		return fmt.Errorf("retire signup role: %w", err)
	}
	if retireTag.RowsAffected() > 0 {
		if err := crud.PublishDeleted(wsCtx, "UserRole", userID, map[string]any{
			"member_id": userID, "role_type": "setup_admin",
		}); err != nil {
			return fmt.Errorf("announce retired signup role: %w", err)
		}
	}
	tag, err := r.Querier(ctx).Exec(ctx, `
		UPDATE workspace_members SET
			tenant_id          = COALESCE(tenant_id, $2::uuid),
			default_tenant_id  = COALESCE(default_tenant_id, $2::uuid),
			default_company_id = COALESCE(NULLIF(BTRIM(default_company_id), ''), $3::text),
			updated_at         = NOW()
		WHERE id = $1
		  AND (tenant_id IS NULL OR tenant_id = $2::uuid)
		  AND (default_tenant_id IS NULL OR default_tenant_id = $2::uuid)
		  AND (NULLIF(BTRIM(default_company_id), '') IS NULL OR default_company_id = $3::text)`,
		userID, tenantID, companyID,
	)
	if err != nil {
		return fmt.Errorf("attach owner to tenant: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("attach owner to tenant: %w", ErrOwnerTenantConflict)
	}
	if err := crud.PublishUpdated(wsCtx, "User", userID, nil, map[string]any{
		"id": userID, "tenant_id": tenantID, "default_tenant_id": tenantID, "default_company_id": companyID,
	}); err != nil {
		return fmt.Errorf("announce owner tenant attachment: %w", err)
	}
	return nil
}

func (r *PostgresRepository) EnsureTenantAdminRoleTenantScope(ctx context.Context, userID, tenantID string, now time.Time) error {
	roleID := uuid.New().String()
	tag, err := r.Querier(ctx).Exec(ctx, `
		INSERT INTO user_roles (id, member_id, tenant_id, company_id, role_type, base_role_type, role_name, is_active, status, assigned_date, created_at, updated_at)
		SELECT $1, $2, $3, NULL, 'tenant_admin', 'tenant_admin', 'Tenant Admin', true, 'active', $4, $4, $4
		WHERE NOT EXISTS (
			SELECT 1 FROM user_roles
			WHERE member_id = $2 AND tenant_id = $3 AND company_id IS NULL
			  AND role_type = 'tenant_admin' AND deleted_at IS NULL AND COALESCE(is_active, true) = true
		)`,
		roleID, userID, tenantID, now,
	)
	if err != nil {
		return fmt.Errorf("create tenant-scoped admin role: %w", err)
	}
	if tag.RowsAffected() == 1 {
		wsCtx := tenant.WithScope(rulehooks.Settled(ctx), tenant.Scope{TenantID: tenantID})
		if err := crud.PublishCreated(wsCtx, "UserRole", roleID, map[string]any{
			"id": roleID, "member_id": userID, "tenant_id": tenantID, "role_type": "tenant_admin", "is_active": true, "status": "active",
		}); err != nil {
			return fmt.Errorf("announce tenant-scoped admin role: %w", err)
		}
	}
	return nil
}

func (r *PostgresRepository) EnsureCompanyAdminRoleCompanyScope(ctx context.Context, userID, tenantID, companyID string, now time.Time) error {
	roleID := uuid.New().String()
	tag, err := r.Querier(ctx).Exec(ctx, `
		INSERT INTO user_roles (id, member_id, tenant_id, company_id, role_type, base_role_type, role_name, is_active, status, assigned_date, created_at, updated_at)
		SELECT $1, $2, $3, $4, 'company_admin', 'company_admin', 'Company Admin', true, 'active', $5, $5, $5
		WHERE NOT EXISTS (
			SELECT 1 FROM user_roles
			WHERE member_id = $2 AND company_id = $4
			  AND deleted_at IS NULL AND COALESCE(is_active, true) = true
		)`,
		roleID, userID, tenantID, companyID, now,
	)
	if err != nil {
		return fmt.Errorf("create company membership role: %w", err)
	}
	if tag.RowsAffected() == 1 {
		wsCtx := tenant.WithScope(rulehooks.Settled(ctx), tenant.Scope{TenantID: tenantID, CompanyID: companyID})
		if err := crud.PublishCreated(wsCtx, "UserRole", roleID, map[string]any{
			"id": roleID, "member_id": userID, "tenant_id": tenantID, "company_id": companyID, "role_type": "company_admin", "is_active": true, "status": "active",
		}); err != nil {
			return fmt.Errorf("announce company membership role: %w", err)
		}
	}
	return nil
}

func (r *PostgresRepository) LoadOwnerAccount(ctx context.Context, userID string) (OwnerAccount, error) {
	var a OwnerAccount
	err := r.Querier(ctx).QueryRow(ctx, `
		SELECT u.email, BTRIM(COALESCE(u.full_name, '')),
			COALESCE(NULLIF(BTRIM(u.employee_id), ''), '')
		FROM workspace_members u WHERE u.id = $1`, userID,
	).Scan(&a.Email, &a.FullName, &a.EmployeeID)
	if err != nil {
		return OwnerAccount{}, fmt.Errorf("load owner for employee record: %w", err)
	}
	return a, nil
}

func (r *PostgresRepository) LinkOwnerEmployee(ctx context.Context, userID, employeeID string) error {
	if _, err := r.Querier(ctx).Exec(ctx,
		`UPDATE workspace_members SET employee_id = $2, updated_at = NOW() WHERE id = $1`, userID, employeeID,
	); err != nil {
		return fmt.Errorf("link owner employee: %w", err)
	}
	if tenant.FromContext(ctx).TenantID != "" {
		if err := crud.PublishUpdated(rulehooks.Settled(ctx), "User", userID, nil, map[string]any{
			"id": userID, "employee_id": employeeID,
		}); err != nil {
			return fmt.Errorf("announce owner employee link: %w", err)
		}
	}
	return nil
}

func (r *PostgresRepository) SeedCompanyModules(ctx context.Context, tenantID, companyID, createdBy string) error {
	_, err := r.Querier(ctx).Exec(ctx, `
		INSERT INTO tenant_modules (id, tenant_id, company_id, module_id, module_code,
			enabled, status, subscription_type, created_by_id, raw_payload)
		SELECT gen_random_uuid()::text, $1, $2, m.id, m.code,
			m.code = ANY($4::text[]), 'active',
			'included', NULLIF($3, ''), '{}'
		FROM modules m
		WHERE m.deleted_at IS NULL AND COALESCE(m.is_active, true) = true
		  AND m.code = ANY($4::text[]) AND NOT EXISTS (
			SELECT 1 FROM tenant_modules tm WHERE tm.tenant_id=$1 AND tm.company_id=$2
			AND tm.module_id=m.id AND tm.deleted_at IS NULL)`, tenantID, companyID, createdBy, pluginkit.ShopCompanySeedEnabledModuleCodes())
	return err
}

// SeedCoreTenantModules writes the tenant-wide rows for every core module.
// Optional shop apps get a disabled row: a company has no row of its own for
// them, so they stay off until a tenant-wide toggle turns them on.
func (r *PostgresRepository) SeedCoreTenantModules(ctx context.Context, tenantID, createdBy string) error {
	q := r.Querier(ctx)
	rows, err := q.Query(ctx, `SELECT code FROM modules WHERE is_core = true AND deleted_at IS NULL`)
	if err != nil {
		return fmt.Errorf("seed core tenant modules: list: %w", err)
	}
	offCodes := []string{}
	if rows != nil {
		for rows.Next() {
			var code string
			if err := rows.Scan(&code); err != nil {
				rows.Close()
				return fmt.Errorf("seed core tenant modules: scan: %w", err)
			}
			if !pluginkit.ShopTenantModuleSeedEnabled(code) {
				offCodes = append(offCodes, code)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("seed core tenant modules: list: %w", err)
		}
	}
	_, err = q.Exec(ctx, insertNullCompanyTenantModulesSQL(
		`m.is_core = true
		  AND m.deleted_at IS NULL`,
		false,
	), tenantID, createdBy, offCodes)
	if err != nil {
		return fmt.Errorf("seed core tenant modules: %w", err)
	}
	return nil
}

// EnableStarterTenantModules turns on the chosen optional modules (from the
// selected industry preset or workspace creation picker) before core seeding
// writes disabled rows for remaining optional apps.
func (r *PostgresRepository) EnableStarterTenantModules(ctx context.Context, tenantID string, moduleCodes []string, createdBy string) error {
	if len(moduleCodes) == 0 {
		return nil
	}
	_, err := r.Querier(ctx).Exec(ctx, `
		INSERT INTO tenant_modules (
			id, tenant_id, company_id, module_id, module_code,
			enabled, status, subscription_type, activated_date,
			created_by_id, created_at, updated_at, raw_payload
		)
		SELECT gen_random_uuid()::text, $1, NULL, m.id, m.code,
		       true, 'active', 'included', NOW(),
		       NULLIF($2, ''), NOW(), NOW(), '{}'
		  FROM modules m
		 WHERE m.deleted_at IS NULL
		   AND COALESCE(m.is_active, true)
		   AND m.code = ANY($3::text[])
		   AND NOT EXISTS (
		     SELECT 1 FROM tenant_modules tm
		      WHERE tm.tenant_id = $1 AND tm.module_id = m.id
		        AND tm.company_id IS NULL AND tm.deleted_at IS NULL)`,
		tenantID, createdBy, moduleCodes)
	if err != nil {
		return fmt.Errorf("enable starter tenant modules: %w", err)
	}
	return nil
}

// ApplyPlanModules enables the modules the tenant's platform plan includes.
func (r *PostgresRepository) ApplyPlanModules(ctx context.Context, tenantID, planCode, createdBy string) error {
	return entitlements.ApplyPlanModules(ctx, r.Querier(ctx), tenantID, planCode, createdBy)
}

var _ Provisioning = (*PostgresRepository)(nil)
