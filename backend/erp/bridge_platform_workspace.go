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

const (
	// ownerWorkspaceTenantCode is the tenant code of the platform owner's
	// operational workspace seeded from the private overlay (holding the owner's
	// shops such as NOOR-SHOP and TOTSY-JOY alongside LB-PLATFORM).
	ownerWorkspaceTenantCode   = "LINEARBITS"
	platformTenantCacheTTL     = 30 * time.Second
	platformMemberSyncCacheTTL = 60 * time.Second
)

// platformWorkspaceTenantID returns the tenant ID that backs the Platform
// Owner and delegated erp-platform admins' default workspace. When the private
// LINEARBITS owner workspace is seeded and active, it is used directly so the
// owner and their admins land with their companies and data; otherwise it falls
// back to tenant.SystemTenantID.
func (r *Runtime) platformWorkspaceTenantID(ctx context.Context) (string, error) {
	if r == nil || r.app == nil || r.app.DBPool() == nil {
		return tenant.SystemTenantID, nil
	}
	now := time.Now()
	r.platformCacheMu.RLock()
	if r.platformTenantIDCache != "" && now.Before(r.platformTenantExp) {
		cached := r.platformTenantIDCache
		r.platformCacheMu.RUnlock()
		return cached, nil
	}
	r.platformCacheMu.RUnlock()

	var ownerTenantID string
	err := r.app.DBPool().QueryRow(tenant.BypassContext(ctx), `
		SELECT t.id::text
		  FROM tenants t
		 WHERE upper(COALESCE(t.code, '')) = $1
		   AND t.deleted_at IS NULL
		   AND COALESCE(t.is_active, true) = true
		   AND COALESCE(t.archived, false) = false
		   AND EXISTS (
		       SELECT 1 FROM companies c
		        WHERE c.tenant_id = t.id
		          AND c.deleted_at IS NULL
		          AND COALESCE(c.is_active, true) = true
		          AND COALESCE(c.archived, false) = false
		   )
		 ORDER BY t.created_at ASC
		 LIMIT 1`, ownerWorkspaceTenantCode).Scan(&ownerTenantID)
	resolved := tenant.SystemTenantID
	if err == nil && ownerTenantID != "" {
		resolved = ownerTenantID
	} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("resolve platform workspace tenant: %w", err)
	}
	r.platformCacheMu.Lock()
	r.platformTenantIDCache = resolved
	r.platformTenantExp = time.Now().Add(platformTenantCacheTTL)
	r.platformCacheMu.Unlock()
	return resolved, nil
}

// isPlatformWorkspaceTenant reports whether tenantID is the active platform
// owner workspace (either SystemTenantID or the seeded LINEARBITS owner tenant).
func (r *Runtime) isPlatformWorkspaceTenant(ctx context.Context, tenantID string) bool {
	if tenantID == "" {
		return false
	}
	if tenant.IsSystemTenant(tenantID) {
		return true
	}
	resolved, err := r.platformWorkspaceTenantID(ctx)
	return err == nil && resolved != "" && resolved == tenantID
}

// defaultPlatformCompanyID picks the initial company for the platform
// workspace, preferring an operational shop company (e.g. NOOR-SHOP) over an
// internal bookkeeping company (LB-PLATFORM / SYSTEM) when multiple exist.
func defaultPlatformCompanyID(companies []CompanySummary, fallback string) string {
	if len(companies) == 0 {
		return fallback
	}
	for _, c := range companies {
		switch c.Code {
		case "LB-PLATFORM", "SYSTEM":
			continue
		default:
			return c.ID
		}
	}
	return companies[0].ID
}

// systemWorkspaceRoleForIdentity maps a LinearBits platform staff identity to
// its effective role inside the platform owner workspace.
func systemWorkspaceRoleForIdentity(id *PadIdentity) string {
	if id == nil || !id.HasPlatformAccess() {
		return ""
	}
	if id.IsPlatformOwner || id.CanManageERPPlatform {
		return "tenant_admin"
	}
	return "viewer"
}

// ensurePlatformWorkspaceMember synchronizes a real, active workspace_members
// row and matching user_roles row inside targetTenantID for a LinearBits
// Platform Owner or delegated erp-platform staff member. Returns empty memberID
// when targetTenantID has not been seeded yet.
func (r *Runtime) ensurePlatformWorkspaceMember(ctx context.Context, id *PadIdentity, targetTenantID string) (memberID, roleType string, err error) {
	if r == nil || r.app == nil || r.app.DBPool() == nil || id == nil || !id.HasPlatformAccess() {
		return "", "", nil
	}
	email := normalizeEmail(id.Email)
	if email == "" || targetTenantID == "" {
		return "", "", nil
	}
	roleType = systemWorkspaceRoleForIdentity(id)
	if roleType == "" {
		return "", "", nil
	}
	cacheKey := targetTenantID + "\x00" + email + "\x00" + roleType + "\x00" + id.ProfileID
	r.platformCacheMu.RLock()
	if entry, ok := r.platformMemberCache[cacheKey]; ok && time.Now().Before(entry.expiresAt) {
		r.platformCacheMu.RUnlock()
		return entry.memberID, entry.roleType, nil
	}
	r.platformCacheMu.RUnlock()
	derivedMemberID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("linearbits.platform_workspace.member:"+targetTenantID+":"+email)).String()
	tenantRoleID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("linearbits.platform_workspace.tenant_role:"+targetTenantID+":"+email)).String()
	viewerRoleID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("linearbits.platform_workspace.viewer_role:"+targetTenantID+":"+email)).String()
	padProfile := nullableUUID(id.ProfileID)
	name := memberName(id.DisplayName, email)

	err = r.inBypassTx(ctx, func(txCtx context.Context, tx pgx.Tx) error {
		var defaultCompanyID string
		qReadyErr := tx.QueryRow(txCtx, `
			SELECT c.id::text
			  FROM tenants t
			  JOIN companies c ON c.tenant_id = t.id
			 WHERE t.id = $1::uuid
			   AND t.deleted_at IS NULL
			   AND COALESCE(t.is_active, true) = true
			   AND COALESCE(t.archived, false) = false
			   AND c.deleted_at IS NULL
			   AND COALESCE(c.is_active, true) = true
			   AND COALESCE(c.archived, false) = false
			 ORDER BY (COALESCE(c.code, '') IN ('LB-PLATFORM', 'SYSTEM')) ASC, c.name ASC
			 LIMIT 1`, targetTenantID).Scan(&defaultCompanyID)
		if errors.Is(qReadyErr, pgx.ErrNoRows) {
			return nil
		}
		if qReadyErr != nil {
			return fmt.Errorf("check platform workspace: %w", qReadyErr)
		}
		if _, err := tx.Exec(txCtx, `SELECT pg_advisory_xact_lock(hashtextextended('erp:platform_workspace_member:' || $1::text || ':' || $2::text, 0))`, targetTenantID, email); err != nil {
			return fmt.Errorf("lock platform workspace member: %w", err)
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
			 LIMIT 1`, targetTenantID, email, padProfile).Scan(&existingID)
		if qErr != nil && !errors.Is(qErr, pgx.ErrNoRows) {
			return fmt.Errorf("find platform workspace member: %w", qErr)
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
				 WHERE id = $1`, memberID, email, name, padProfile, targetTenantID, defaultCompanyID, now); err != nil {
				return fmt.Errorf("update platform workspace member: %w", err)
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
				memberID, targetTenantID, defaultCompanyID, email, name, padProfile, now); err != nil {
				return fmt.Errorf("insert platform workspace member: %w", err)
			}
		}

		// Reuse an existing active tenant-wide role row when present so we never
		// collide with idx_user_roles_active_role_unique on seeded owner accounts.
		if roleType == "tenant_admin" {
			// Remove any managed viewer roles from an earlier view-only grant.
			if _, err := tx.Exec(txCtx, `
				DELETE FROM user_roles
				 WHERE member_id = $1
				   AND tenant_id = $2::uuid
				   AND id = $3`,
				memberID, targetTenantID, viewerRoleID); err != nil {
				return fmt.Errorf("remove superseded platform workspace viewer role: %w", err)
			}
			targetRoleID := tenantRoleID
			var existingRoleID string
			rErr := tx.QueryRow(txCtx, `
				SELECT id
				  FROM user_roles
				 WHERE member_id = $1
				   AND tenant_id = $2::uuid
				   AND company_id IS NULL
				   AND lower(role_type) = 'tenant_admin'
				   AND deleted_at IS NULL
				   AND COALESCE(is_active, true) = true
				 LIMIT 1`, memberID, targetTenantID).Scan(&existingRoleID)
			if rErr != nil && !errors.Is(rErr, pgx.ErrNoRows) {
				return fmt.Errorf("find platform workspace role: %w", rErr)
			}
			if existingRoleID != "" {
				targetRoleID = existingRoleID
			}
			if _, err := tx.Exec(txCtx, `
				UPDATE user_roles
				   SET is_default = false, updated_at = $4
				 WHERE member_id = $1
				   AND tenant_id = $2::uuid
				   AND id <> $3
				   AND is_default = true
				   AND deleted_at IS NULL`,
				memberID, targetTenantID, targetRoleID, now); err != nil {
				return fmt.Errorf("clear prior platform workspace default role: %w", err)
			}
			if existingRoleID != "" {
				if _, err := tx.Exec(txCtx, `
					UPDATE user_roles
					   SET is_default = true,
					       is_active = true,
					       status = 'active',
					       updated_at = $2
					 WHERE id = $1`, existingRoleID, now); err != nil {
					return fmt.Errorf("activate platform workspace role: %w", err)
				}
			} else {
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
					targetRoleID, memberID, targetTenantID, now); err != nil {
					return fmt.Errorf("upsert platform workspace role: %w", err)
				}
			}
		} else {
			// View-only delegated admin: remove any managed tenant_admin role and
			// grant an explicit viewer role on every active company in the
			// workspace so CheckUserCompanyAccess permits read access to each
			// company (NOOR-SHOP, TOTSY-JOY, LB-PLATFORM) while RBAC blocks writes.
			if _, err := tx.Exec(txCtx, `
				DELETE FROM user_roles
				 WHERE id = $1 AND member_id = $2 AND tenant_id = $3::uuid`,
				tenantRoleID, memberID, targetTenantID); err != nil {
				return fmt.Errorf("remove downgraded platform workspace admin role: %w", err)
			}
			cRows, err := tx.Query(txCtx, `
				SELECT c.id::text
				  FROM companies c
				 WHERE c.tenant_id = $1::uuid
				   AND c.deleted_at IS NULL
				   AND COALESCE(c.is_active, true) = true
				   AND COALESCE(c.archived, false) = false
				 ORDER BY c.name ASC`, targetTenantID)
			if err != nil {
				return fmt.Errorf("list platform workspace companies for viewer: %w", err)
			}
			var companyIDs []string
			for cRows.Next() {
				var cid string
				if err := cRows.Scan(&cid); err != nil {
					cRows.Close()
					return fmt.Errorf("scan platform workspace company: %w", err)
				}
				companyIDs = append(companyIDs, cid)
			}
			cRows.Close()
			if err := cRows.Err(); err != nil {
				return fmt.Errorf("iterate platform workspace companies: %w", err)
			}

			defaultViewerRoleID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("linearbits.platform_workspace.viewer_role:"+targetTenantID+":"+defaultCompanyID+":"+email)).String()
			if _, err := tx.Exec(txCtx, `
				UPDATE user_roles
				   SET is_default = false, updated_at = $4
				 WHERE member_id = $1
				   AND tenant_id = $2::uuid
				   AND id <> $3
				   AND is_default = true
				   AND deleted_at IS NULL`,
				memberID, targetTenantID, defaultViewerRoleID, now); err != nil {
				return fmt.Errorf("clear prior platform workspace viewer default role: %w", err)
			}
			// Remove any legacy tenant-wide viewer row if present.
			if _, err := tx.Exec(txCtx, `
				DELETE FROM user_roles
				 WHERE id = $1 AND member_id = $2 AND tenant_id = $3::uuid`,
				viewerRoleID, memberID, targetTenantID); err != nil {
				return fmt.Errorf("remove legacy platform workspace viewer role: %w", err)
			}
			for _, cid := range companyIDs {
				coRoleID := uuid.NewSHA1(uuid.NameSpaceOID, []byte("linearbits.platform_workspace.viewer_role:"+targetTenantID+":"+cid+":"+email)).String()
				isDef := cid == defaultCompanyID
				var existingCoRoleID string
				rErr := tx.QueryRow(txCtx, `
					SELECT id
					  FROM user_roles
					 WHERE member_id = $1
					   AND tenant_id = $2::uuid
					   AND company_id = $3::text
					   AND lower(role_type) = 'viewer'
					   AND deleted_at IS NULL
					   AND COALESCE(is_active, true) = true
					 LIMIT 1`, memberID, targetTenantID, cid).Scan(&existingCoRoleID)
				if rErr != nil && !errors.Is(rErr, pgx.ErrNoRows) {
					return fmt.Errorf("find platform workspace viewer role: %w", rErr)
				}
				if existingCoRoleID != "" {
					if _, err := tx.Exec(txCtx, `
						UPDATE user_roles
						   SET is_default = $2,
						       is_active = true,
						       status = 'active',
						       updated_at = $3
						 WHERE id = $1`, existingCoRoleID, isDef, now); err != nil {
						return fmt.Errorf("activate platform workspace viewer role: %w", err)
					}
					continue
				}
				if _, err := tx.Exec(txCtx, `
					INSERT INTO user_roles (
						id, member_id, tenant_id, company_id, role_type, base_role_type,
						role_name, is_default, is_active, status, assigned_date, created_at, updated_at
					) VALUES ($1, $2, $3::uuid, $4::text, 'viewer', 'viewer', 'Viewer', $5, true, 'active', $6, $6, $6)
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
					coRoleID, memberID, targetTenantID, cid, isDef, now); err != nil {
					return fmt.Errorf("upsert platform workspace viewer role: %w", err)
				}
			}
		}
		return nil
	})
	if err != nil {
		return "", "", err
	}
	if memberID != "" {
		r.platformCacheMu.Lock()
		if r.platformMemberCache == nil {
			r.platformMemberCache = make(map[string]platformMemberCacheEntry)
		}
		r.platformMemberCache[cacheKey] = platformMemberCacheEntry{
			memberID:  memberID,
			roleType:  roleType,
			expiresAt: time.Now().Add(platformMemberSyncCacheTTL),
		}
		r.platformCacheMu.Unlock()
	}
	return memberID, roleType, nil
}

// EnsurePlatformWorkspace ensures the signed-in Platform Owner or delegated
// erp-platform staff member can open the platform owner workspace (the seeded
// LINEARBITS workspace with its companies when present, or SystemTenantID
// otherwise) and returns its WorkspaceSummary.
func (r *Runtime) EnsurePlatformWorkspace(ctx context.Context, id *PadIdentity) (*WorkspaceSummary, error) {
	if r == nil || r.app == nil || r.app.DBPool() == nil || id == nil || !id.HasPlatformAccess() {
		return nil, nil
	}
	targetTenantID, err := r.platformWorkspaceTenantID(ctx)
	if err != nil {
		return nil, err
	}
	memberID, roleType, err := r.ensurePlatformWorkspaceMember(ctx, id, targetTenantID)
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
		   AND COALESCE(t.is_active, true) = true`, targetTenantID).Scan(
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
		return nil, fmt.Errorf("load platform workspace: %w", err)
	}
	ws.ERPUserID = memberID
	ws.Email = normalizeEmail(id.Email)
	ws.Role = roleType
	ws.ProfileLinked = true
	ws.LaunchPath = "/dashboard"

	companies, err := r.listTenantCompaniesForUser(bctx, ws.TenantID, memberID, roleType, true)
	if err != nil {
		return nil, fmt.Errorf("load platform workspace companies: %w", err)
	}
	ws.Companies = companies
	ws.DefaultCompanyID = defaultPlatformCompanyID(companies, targetTenantID)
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

func (r *Runtime) resolvePlatformWorkspaceSessionClaims(ctx context.Context, identity *PadIdentity, targetTenantID, companyID string) (*claims.Claims, error) {
	email := normalizeEmail(identity.Email)
	roleHint := systemWorkspaceRoleForIdentity(identity)
	key := sessionKey{
		kind:          sessionWorkspace,
		email:         email,
		profileID:     identity.ProfileID,
		tenantID:      targetTenantID,
		companyID:     companyID,
		delegated:     !identity.IsPlatformOwner,
		platformOwner: identity.IsPlatformOwner,
		roleHint:      roleHint,
	}
	return r.cachedClaims(key, func(now time.Time) (*claims.Claims, error) {
		memberID, resolvedRole, err := r.ensurePlatformWorkspaceMember(ctx, identity, targetTenantID)
		if err != nil {
			return nil, apperr.Internal("failed to resolve platform workspace membership", err)
		}
		if memberID == "" {
			return nil, apperr.Forbidden("platform workspace is unavailable")
		}
		companies, err := r.listTenantCompaniesForUser(tenant.BypassContext(ctx), targetTenantID, memberID, resolvedRole, true)
		if err != nil {
			return nil, apperr.Internal("failed to load platform workspace companies", err)
		}
		selected := companyID
		if selected == "" {
			selected = defaultPlatformCompanyID(companies, "")
		}
		if selected != "" && !slices.ContainsFunc(companies, func(c CompanySummary) bool { return c.ID == selected }) {
			return nil, companyScopeMismatch()
		}
		companyClaims := make([]claims.CompanyClaim, 0, len(companies))
		for _, c := range companies {
			companyClaims = append(companyClaims, claims.CompanyClaim{ID: c.ID, Name: c.Name, TenantID: targetTenantID, Role: c.Role})
		}
		return sessionClaims(claims.Claims{
			UserID:                    memberID,
			TenantID:                  targetTenantID,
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
		var existingUserID string
		err := tx.QueryRow(ctx, `
			SELECT u.id, u.email, COALESCE(u.user_id::text, '')
			  FROM workspace_members u
			 WHERE (u.id = $1 OR (lower(u.email) = $2 AND u.is_platform_operator))
			   AND u.tenant_id IS NULL
			   AND u.deleted_at IS NULL
			   AND `+operatorAccountSQL+`
			 ORDER BY (u.id = $1) DESC
			 LIMIT 1`, derivedID, email).Scan(&userID, &operatorEmail, &existingUserID)
		if err == nil {
			if operatorEmail != email || (padProfile != nil && existingUserID != profileID) {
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
