package erp

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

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
