package erp

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// systemWorkspaceRoleForIdentity maps a LinearBits platform staff identity to
// its effective role inside the internal LinearBits Platform system workspace.
func systemWorkspaceRoleForIdentity(id *PadIdentity) string {
	if id == nil || !id.HasPlatformAccess() {
		return ""
	}
	if id.IsPlatformOwner || id.CanManageERPPlatform {
		return "tenant_admin"
	}
	return "viewer"
}

// ensureSystemWorkspaceMember synchronizes a real, active workspace_members
// row and matching user_roles rows inside tenant.SystemTenantID for a
// LinearBits Platform Owner or delegated erp-platform staff member. Returns
// empty memberID when the system tenant has not been seeded yet.
func (r *Runtime) ensureSystemWorkspaceMember(ctx context.Context, id *PadIdentity) (memberID, roleType string, err error) {
	if r == nil || r.app == nil || r.app.DBPool() == nil || id == nil || !id.HasPlatformAccess() {
		return "", "", nil
	}
	email := normalizeEmail(id.Email)
	if email == "" {
		return "", "", nil
	}
	roleType = systemWorkspaceRoleForIdentity(id)
	if roleType == "" {
		return "", "", nil
	}
	derivedMemberID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("linearbits.system_workspace.member:"+email)).String()
	tenantRoleID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("linearbits.system_workspace.tenant_role:"+email)).String()
	companyRoleID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("linearbits.system_workspace.company_role:"+email)).String()
	padProfile := nullableUUID(id.ProfileID)
	name := memberName(id.DisplayName, email)

	err = r.inBypassTx(ctx, func(txCtx context.Context, tx pgx.Tx) error {
		var systemReady bool
		if err := tx.QueryRow(txCtx, `
			SELECT EXISTS (
				SELECT 1 FROM tenants t
				 JOIN companies c ON c.id = $1 AND c.tenant_id = t.id
				WHERE t.id = $1::uuid
				  AND t.deleted_at IS NULL
				  AND COALESCE(t.is_active, true) = true
				  AND c.deleted_at IS NULL
				  AND COALESCE(c.is_active, true) = true
			)`, tenant.SystemTenantID).Scan(&systemReady); err != nil {
			return fmt.Errorf("check system workspace: %w", err)
		}
		if !systemReady {
			return nil
		}
		if _, err := tx.Exec(txCtx, `SELECT pg_advisory_xact_lock(hashtextextended('erp:system_workspace_member:' || $1::text, 0))`, email); err != nil {
			return fmt.Errorf("lock system workspace member: %w", err)
		}

		now := time.Now().UTC()
		var existingID string
		qErr := tx.QueryRow(txCtx, `
			SELECT u.id
			  FROM workspace_members u
			 WHERE u.tenant_id = $1::uuid
			   AND u.deleted_at IS NULL
			   AND (($3::uuid IS NOT NULL AND u.user_id = $3::uuid) OR lower(u.email) = $2)
			 ORDER BY (u.user_id IS NOT NULL) DESC, u.created_at ASC
			 LIMIT 1`, tenant.SystemTenantID, email, padProfile).Scan(&existingID)
		if qErr != nil && !errors.Is(qErr, pgx.ErrNoRows) {
			return fmt.Errorf("find system workspace member: %w", qErr)
		}

		if existingID != "" {
			memberID = existingID
			if _, err := tx.Exec(txCtx, `
				UPDATE workspace_members
				   SET email = $2,
				       full_name = CASE WHEN $3 <> '' THEN $3 ELSE full_name END,
				       user_id = COALESCE(user_id, $4::uuid),
				       default_tenant_id = COALESCE(default_tenant_id, $5::uuid),
				       default_company_id = COALESCE(NULLIF(BTRIM(default_company_id), ''), $6::text),
				       status = 'active',
				       is_active = true,
				       linearbits_member = true,
				       updated_at = $7
				 WHERE id = $1`, memberID, email, name, padProfile, tenant.SystemTenantID, tenant.SystemTenantID, now); err != nil {
				return fmt.Errorf("update system workspace member: %w", err)
			}
		} else {
			memberID = derivedMemberID
			if _, err := tx.Exec(txCtx, `
				INSERT INTO workspace_members (
					id, tenant_id, default_tenant_id, default_company_id,
					email, password_hash, full_name, status, is_active,
					linearbits_member, is_platform_operator, user_id, created_at, updated_at
				) VALUES ($1, $2::uuid, $2::uuid, $3::text, $4, NULL, $5, 'active', true, true, false, $6::uuid, $7, $7)
				ON CONFLICT (id) DO UPDATE SET
					email = EXCLUDED.email,
					full_name = EXCLUDED.full_name,
					default_tenant_id = EXCLUDED.default_tenant_id,
					default_company_id = EXCLUDED.default_company_id,
					status = 'active',
					is_active = true,
					linearbits_member = true,
					user_id = COALESCE(workspace_members.user_id, EXCLUDED.user_id),
					deleted_at = NULL,
					updated_at = EXCLUDED.updated_at`,
				memberID, tenant.SystemTenantID, tenant.SystemTenantID, email, name, padProfile, now); err != nil {
				return fmt.Errorf("insert system workspace member: %w", err)
			}
		}

		if roleType == "tenant_admin" {
			// Enforce idx_user_roles_default_auth_user_tenant_unique: only the
			// tenant_admin role row carries is_default = true; company_admin
			// grants explicit company scope with is_default = false.
			if _, err := tx.Exec(txCtx, `
				UPDATE user_roles
				   SET is_default = false, updated_at = $4
				 WHERE member_id = $1
				   AND tenant_id = $2::uuid
				   AND id <> $3
				   AND is_default = true
				   AND deleted_at IS NULL`,
				memberID, tenant.SystemTenantID, tenantRoleID, now); err != nil {
				return fmt.Errorf("clear prior system workspace default role: %w", err)
			}
			if _, err := tx.Exec(txCtx, `
				INSERT INTO user_roles (
					id, member_id, tenant_id, company_id, role_type, base_role_type,
					role_name, is_default, is_active, status, assigned_date, created_at, updated_at
				) VALUES ($1, $2, $3::uuid, NULL, 'tenant_admin', 'tenant_admin', 'Tenant Admin', true, true, 'active', $4, $4, $4)
				ON CONFLICT (id) DO UPDATE SET
					member_id = EXCLUDED.member_id,
					role_type = 'tenant_admin',
					base_role_type = 'tenant_admin',
					role_name = 'Tenant Admin',
					is_default = EXCLUDED.is_default,
					is_active = true,
					status = 'active',
					deleted_at = NULL,
					updated_at = EXCLUDED.updated_at`,
				tenantRoleID, memberID, tenant.SystemTenantID, now); err != nil {
				return fmt.Errorf("upsert system workspace tenant_admin role: %w", err)
			}
			if _, err := tx.Exec(txCtx, `
				INSERT INTO user_roles (
					id, member_id, tenant_id, company_id, role_type, base_role_type,
					role_name, is_default, is_active, status, assigned_date, created_at, updated_at
				) VALUES ($1, $2, $3::uuid, $4::text, 'company_admin', 'company_admin', 'Company Admin', false, true, 'active', $5, $5, $5)
				ON CONFLICT (id) DO UPDATE SET
					member_id = EXCLUDED.member_id,
					role_type = 'company_admin',
					base_role_type = 'company_admin',
					role_name = 'Company Admin',
					is_default = EXCLUDED.is_default,
					is_active = true,
					status = 'active',
					deleted_at = NULL,
					updated_at = EXCLUDED.updated_at`,
				companyRoleID, memberID, tenant.SystemTenantID, tenant.SystemTenantID, now); err != nil {
				return fmt.Errorf("upsert system workspace company_admin role: %w", err)
			}
		} else {
			// Downgraded from manage to view-only: remove any managed tenant_admin role
			// previously granted by this sync and keep viewer on the system company.
			if _, err := tx.Exec(txCtx, `
				DELETE FROM user_roles
				 WHERE id = $1 AND member_id = $2 AND tenant_id = $3::uuid`,
				tenantRoleID, memberID, tenant.SystemTenantID); err != nil {
				return fmt.Errorf("remove downgraded system workspace admin role: %w", err)
			}
			if _, err := tx.Exec(txCtx, `
				UPDATE user_roles
				   SET is_default = false, updated_at = $4
				 WHERE member_id = $1
				   AND tenant_id = $2::uuid
				   AND id <> $3
				   AND is_default = true
				   AND deleted_at IS NULL`,
				memberID, tenant.SystemTenantID, companyRoleID, now); err != nil {
				return fmt.Errorf("clear prior system workspace viewer default role: %w", err)
			}
			if _, err := tx.Exec(txCtx, `
				INSERT INTO user_roles (
					id, member_id, tenant_id, company_id, role_type, base_role_type,
					role_name, is_default, is_active, status, assigned_date, created_at, updated_at
				) VALUES ($1, $2, $3::uuid, $4::text, 'viewer', 'viewer', 'Viewer', true, true, 'active', $5, $5, $5)
				ON CONFLICT (id) DO UPDATE SET
					member_id = EXCLUDED.member_id,
					role_type = 'viewer',
					base_role_type = 'viewer',
					role_name = 'Viewer',
					is_default = EXCLUDED.is_default,
					is_active = true,
					status = 'active',
					deleted_at = NULL,
					updated_at = EXCLUDED.updated_at`,
				companyRoleID, memberID, tenant.SystemTenantID, tenant.SystemTenantID, now); err != nil {
				return fmt.Errorf("upsert system workspace viewer role: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return "", "", err
	}
	return memberID, roleType, nil
}

// EnsurePlatformWorkspace ensures the signed-in Platform Owner or delegated
// erp-platform staff member can open the internal LinearBits Platform system
// workspace and returns its WorkspaceSummary.
func (r *Runtime) EnsurePlatformWorkspace(ctx context.Context, id *PadIdentity) (*WorkspaceSummary, error) {
	if r == nil || r.app == nil || r.app.DBPool() == nil || id == nil || !id.HasPlatformAccess() {
		return nil, nil
	}
	memberID, roleType, err := r.ensureSystemWorkspaceMember(ctx, id)
	if err != nil || memberID == "" {
		return nil, err
	}
	bctx := tenant.BypassContext(ctx)
	var ws WorkspaceSummary
	err = r.app.DBPool().QueryRow(bctx, `
		SELECT t.id::text,
		       t.name,
		       COALESCE(t.code, ''),
		       COALESCE(t.tenant_type, 'system'),
		       COALESCE(t.host, ''),
		       COALESCE(t.industry, '')
		  FROM tenants t
		 WHERE t.id = $1::uuid
		   AND t.deleted_at IS NULL
		   AND COALESCE(t.is_active, true) = true`, tenant.SystemTenantID).Scan(
		&ws.TenantID,
		&ws.TenantName,
		&ws.TenantCode,
		&ws.TenantType,
		&ws.Host,
		&ws.Industry,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load system workspace: %w", err)
	}
	ws.ERPUserID = memberID
	ws.Email = normalizeEmail(id.Email)
	ws.Role = roleType
	ws.ProfileLinked = true
	ws.LaunchPath = "/dashboard"

	everyCompany := id.IsPlatformOwner || id.CanManageERPPlatform
	companies, err := r.listTenantCompaniesForUser(bctx, ws.TenantID, memberID, roleType, everyCompany)
	if err != nil {
		return nil, fmt.Errorf("load system workspace companies: %w", err)
	}
	ws.Companies = companies
	if len(companies) > 0 {
		ws.DefaultCompanyID = companies[0].ID
	} else {
		ws.DefaultCompanyID = tenant.SystemTenantID
	}
	modsByTenant, err := r.listEnabledTenantModulesBatch(bctx, []string{ws.TenantID})
	if err != nil {
		logging.LogInfraWarning(ctx, "erp.bridge.system_workspace_modules_failed", "erp.Runtime.EnsurePlatformWorkspace", "list_modules", err)
	} else {
		ws.EnabledModules = modsByTenant[ws.TenantID]
	}
	if ws.EnabledModules == nil {
		ws.EnabledModules = []string{}
	}
	return &ws, nil
}

func (r *Runtime) resolveSystemWorkspaceSessionClaims(ctx context.Context, identity *PadIdentity, companyID string) (*claims.Claims, error) {
	email := normalizeEmail(identity.Email)
	roleHint := systemWorkspaceRoleForIdentity(identity)
	key := sessionKey{
		kind:          sessionWorkspace,
		email:         email,
		profileID:     identity.ProfileID,
		tenantID:      tenant.SystemTenantID,
		companyID:     companyID,
		delegated:     !identity.IsPlatformOwner,
		platformOwner: identity.IsPlatformOwner,
		roleHint:      roleHint,
	}
	return r.cachedClaims(key, func(now time.Time) (*claims.Claims, error) {
		memberID, resolvedRole, err := r.ensureSystemWorkspaceMember(ctx, identity)
		if err != nil {
			return nil, apperr.Internal("failed to resolve platform workspace membership", err)
		}
		if memberID == "" {
			return nil, apperr.Forbidden("platform workspace is unavailable")
		}
		everyCompany := identity.IsPlatformOwner || identity.CanManageERPPlatform
		companies, err := r.listTenantCompaniesForUser(tenant.BypassContext(ctx), tenant.SystemTenantID, memberID, resolvedRole, everyCompany)
		if err != nil {
			return nil, apperr.Internal("failed to load platform workspace companies", err)
		}
		selected := companyID
		if selected == "" && len(companies) > 0 {
			selected = companies[0].ID
		}
		if selected != "" && !slices.ContainsFunc(companies, func(c CompanySummary) bool { return c.ID == selected }) {
			return nil, companyScopeMismatch()
		}
		companyClaims := make([]claims.CompanyClaim, 0, len(companies))
		for _, c := range companies {
			companyClaims = append(companyClaims, claims.CompanyClaim{ID: c.ID, Name: c.Name, TenantID: tenant.SystemTenantID, Role: c.Role})
		}
		return sessionClaims(claims.Claims{
			UserID:                    memberID,
			TenantID:                  tenant.SystemTenantID,
			CompanyID:                 selected,
			Email:                     email,
			Role:                      resolvedRole,
			BaseRoleType:              resolvedRole,
			Companies:                 companyClaims,
			PlatformOwner:             identity.IsPlatformOwner,
			DelegatedPlatformOperator: !identity.IsPlatformOwner,
		}, now), nil
	})
}

func (r *Runtime) resolveOwnerCrossTenantClaims(ctx context.Context, profileID, email, displayName, tenantID, companyID string, signedInAt time.Time) (*claims.Claims, error) {
	var active bool
	if err := r.app.DBPool().QueryRow(tenant.BypassContext(ctx), `
		SELECT EXISTS (
			SELECT 1 FROM tenants t
			 WHERE t.id = $1::uuid AND `+workspaceIsOpen+`
		)`, tenantID).Scan(&active); err != nil {
		return nil, apperr.Internal("failed to verify ERP workspace", err)
	}
	if !active {
		return nil, apperr.Forbidden("no active membership in requested ERP workspace")
	}
	cl, err := r.resolvePlatformAdminClaims(ctx, profileID, email, displayName, false)
	if err != nil || cl == nil {
		return cl, err
	}
	out := operatorClaimsIssuedAtSignIn(cl.Clone(), signedInAt)
	companies, err := r.listTenantCompaniesForUser(tenant.BypassContext(ctx), tenantID, out.UserID, "platform_admin", true)
	if err != nil {
		return nil, apperr.Internal("failed to load ERP workspace companies", err)
	}
	selected := companyID
	if selected == "" && len(companies) > 0 {
		selected = companies[0].ID
	}
	if selected != "" && len(companies) > 0 && !slices.ContainsFunc(companies, func(c CompanySummary) bool { return c.ID == selected }) {
		return nil, companyScopeMismatch()
	}
	out.CompanyID = selected
	if len(companies) > 0 {
		out.Companies = make([]claims.CompanyClaim, 0, len(companies))
		for _, c := range companies {
			out.Companies = append(out.Companies, claims.CompanyClaim{ID: c.ID, Name: c.Name, TenantID: tenantID, Role: c.Role})
		}
	}
	return out, nil
}

// ensurePlatformAdminUser returns the ERP platform operator account of the
// LinearBits platform owner with this email, creating it on first use with their
// real email and Pad profile ID (no synthetic address or dummy password hash).
func (r *Runtime) ensurePlatformAdminUser(ctx context.Context, profileID, email, displayName string) (userID, operatorEmail string, err error) {
	derivedID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("linearbits.pad_owner_erp_operator.user:"+email)).String()
	roleID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("linearbits.pad_owner_erp_operator.role:"+email)).String()
	padProfile := nullableUUID(profileID)
	err = r.inBypassTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('erp:platform_admin:' || lower($1), 0))`, email); err != nil {
			return fmt.Errorf("lock platform operator sync: %w", err)
		}
		err := tx.QueryRow(ctx, `
			SELECT u.id, u.email
			  FROM workspace_members u
			 WHERE (u.id = $1 OR (lower(u.email) = $2 AND u.is_platform_operator))
			   AND u.tenant_id IS NULL
			   AND u.deleted_at IS NULL
			   AND `+operatorAccountSQL+`
			 ORDER BY (u.id = $1) DESC
			 LIMIT 1`, derivedID, email).Scan(&userID, &operatorEmail)
		if err == nil {
			if operatorEmail != email || padProfile != nil {
				if _, err := tx.Exec(ctx, `
					UPDATE workspace_members
					   SET email = $2,
					       user_id = COALESCE($3::uuid, user_id),
					       is_platform_operator = true,
					       linearbits_member = true,
					       password_hash = NULL,
					       updated_at = $4
					 WHERE id = $1`, userID, email, padProfile, time.Now().UTC()); err != nil {
					return fmt.Errorf("sync platform operator account: %w", err)
				}
				operatorEmail = email
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		operatorEmail = email
		userID = derivedID
		name := memberName(displayName, email)
		if displayName == "" {
			name = "Platform Owner"
		}
		now := time.Now().UTC()
		if _, err := tx.Exec(ctx, `
			INSERT INTO workspace_members (
				id, tenant_id, email, password_hash, full_name, status,
				linearbits_member, is_platform_operator, user_id, created_at, updated_at
			) VALUES ($1, NULL, $2, NULL, $3, 'active', true, true, $4::uuid, $5, $5)
			ON CONFLICT (id) DO UPDATE SET
				email = EXCLUDED.email,
				password_hash = NULL,
				full_name = EXCLUDED.full_name,
				status = 'active',
				linearbits_member = true,
				is_platform_operator = true,
				user_id = COALESCE(EXCLUDED.user_id, workspace_members.user_id),
				deleted_at = NULL,
				updated_at = EXCLUDED.updated_at`,
			userID, operatorEmail, name, padProfile, now); err != nil {
			return fmt.Errorf("erp ensure platform admin user: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_roles (
				id, member_id, tenant_id, company_id, role_type, is_default, is_active, status, created_at, updated_at
			) VALUES ($1, $2, NULL, NULL, 'platform_admin', true, true, 'active', $3, $3)
			ON CONFLICT (id) DO UPDATE SET
				role_type = 'platform_admin',
				is_active = true,
				is_default = true,
				status = 'active',
				deleted_at = NULL,
				updated_at = EXCLUDED.updated_at`,
			roleID, userID, now); err != nil {
			return fmt.Errorf("erp ensure platform admin role: %w", err)
		}
		return nil
	})
	if err != nil {
		return "", "", err
	}
	return userID, operatorEmail, nil
}
