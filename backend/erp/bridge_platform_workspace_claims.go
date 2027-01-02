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
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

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
		employeeID, err := r.resolvePlatformWorkspaceEmployeeID(ctx, targetTenantID, selected, memberID, resolvedRole, email, memberName(identity.DisplayName, email))
		if err != nil {
			return nil, apperr.Internal("failed to resolve platform workspace employee", err)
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
			EmployeeID:                employeeID,
			Companies:                 companyClaims,
			PlatformOwner:             identity.IsPlatformOwner,
			DelegatedPlatformOperator: !identity.IsPlatformOwner,
		}, now), nil
	})
}

// resolvePlatformWorkspaceEmployeeID returns the platform workspace member's
// employee ID in companyID. Full workspace administrators (Platform Owner and
// delegated erp-platform:manage admins, mapped to tenant_admin) are ensured an
// active owner employee record via HR's accounts capability so till opening and
// employee-scoped features work across every active company in the workspace;
// view-only delegates remain read-only without provisioning an employee row.
func (r *Runtime) resolvePlatformWorkspaceEmployeeID(ctx context.Context, tenantID, companyID, memberID, roleType, email, fullName string) (string, error) {
	if tenantID == "" || companyID == "" || memberID == "" {
		return "", nil
	}
	if roleType == "tenant_admin" && r != nil && r.app != nil && r.app.ModuleServices() != nil && r.app.ModuleServices().ServiceRegistry != nil {
		hrAccounts, ok, err := pluginkit.ResolveOptional(ctx, r.app.ModuleServices().ServiceRegistry, pluginkit.HRAccountsCapability)
		if err != nil {
			logging.LogInfraWarning(ctx, "erp.bridge.platform_workspace_hr_accounts_unavailable", "erp.Runtime.resolvePlatformWorkspaceEmployeeID", "resolve_hr_accounts", err)
		} else if ok && hrAccounts != nil {
			var ensuredID string
			txErr := r.inBypassTx(ctx, func(txCtx context.Context, tx pgx.Tx) error {
				scopedCtx := tenant.BypassContext(tenant.WithScope(db.ContextWithTx(txCtx, tx), tenant.Scope{
					TenantID:  tenantID,
					CompanyID: companyID,
					UserID:    memberID,
					Role:      roleType,
				}))
				id, _, ensureErr := hrAccounts.EnsureOwnerEmployee(scopedCtx, plugincaps.OwnerEmployee{
					TenantID:  tenantID,
					CompanyID: companyID,
					UserID:    memberID,
					Email:     email,
					FullName:  fullName,
				})
				if ensureErr != nil {
					return ensureErr
				}
				ensuredID = id
				if id != "" {
					if _, linkErr := tx.Exec(txCtx, `
						UPDATE workspace_members
						   SET employee_id = COALESCE(NULLIF(BTRIM(employee_id), ''), $2),
						       updated_at = NOW()
						 WHERE id = $1
						   AND tenant_id = $3::uuid
						   AND deleted_at IS NULL`,
						memberID, id, tenantID,
					); linkErr != nil {
						return fmt.Errorf("link platform workspace owner employee: %w", linkErr)
					}
				}
				return nil
			})
			if txErr != nil {
				return "", txErr
			}
			if ensuredID != "" {
				return ensuredID, nil
			}
		}
	}
	return r.companyEmployeeID(ctx, tenantID, companyID, memberID, "")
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
