package erp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	systemtypes "github.com/LinearBits/linear-erp/internal/modules/system/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ProvisionWorkspaceForPadUser ensures a verified Linear Pad member has an ERP
// user account and provisions a complete ERP tenant + company + warehouse + POS
// register + chart of accounts via ERP's native system.Service.ProvisionTenant.
func (r *Runtime) ProvisionWorkspaceForPadUser(ctx context.Context, req ProvisionWorkspaceRequest) (*ProvisionWorkspaceResult, error) {
	if r == nil || r.app == nil || r.app.ModuleServices() == nil {
		return nil, fmt.Errorf("erp runtime is not initialized")
	}
	email := normalizeEmail(req.Email)
	if email == "" {
		return nil, ErrWorkspaceAccessDenied
	}

	rawSvc, ok := r.app.ModuleServices().GetExtension(pluginkit.ModuleServiceSystem)
	if !ok {
		return nil, fmt.Errorf("erp system provisioning service is unavailable")
	}
	sysSvc, ok := rawSvc.(systemtypes.Service)
	if !ok || sysSvc == nil {
		return nil, fmt.Errorf("erp system service does not implement ProvisionTenant")
	}

	erpUserID, err := r.ensureUnscopedUserForProvisioning(ctx, req.ProfileID, email, req.DisplayName, req.Host, req.IsPlatformOwner)
	if err != nil {
		return nil, err
	}

	// ProvisionTenant requires a tenant-less setup_admin scope: IsSuperAdmin()
	// stays false so the Pad member becomes tenant_admin of the new workspace,
	// while IsSetupAdmin() sends its database work to the RLS bypass pool, as
	// the tenant it creates does not exist yet.
	provCtx := tenant.WithScope(ctx, tenant.Scope{
		UserID: erpUserID,
		Role:   "setup_admin",
	})

	resp, err := sysSvc.ProvisionTenant(provCtx, systemtypes.ProvisionTenantRequest{
		StoreName:        req.StoreName,
		Host:             req.Host,
		Currency:         req.Currency,
		Timezone:         req.Timezone,
		Industry:         req.Industry,
		Country:          req.Country,
		Phone:            req.Phone,
		SalesTaxRate:     req.SalesTaxRate,
		PricesIncludeTax: req.PricesIncludeTax,
		OwnerPOSPIN:      req.OwnerPOSPIN,
		EnabledModules:   req.EnabledModules,
	})
	if err != nil {
		if st := apperr.HTTPStatus(err); st >= 400 && st < 500 {
			return nil, &ClientError{Status: st, Message: apperr.ClientMessage(err)}
		}
		return nil, err
	}
	r.sessionCache.forget(email)
	return &ProvisionWorkspaceResult{
		ERPUserID: erpUserID,
		TenantID:  resp.TenantID,
		CompanyID: resp.CompanyID,
		Host:      resp.Host,
		StoreName: strings.TrimSpace(req.StoreName),
		Status:    resp.Status,
	}, nil
}

const defaultMaxOwnedWorkspaces = 5

func (r *Runtime) ownedWorkspaceLimit() int {
	if r != nil && r.maxOwnedWorkspaces > 0 {
		return r.maxOwnedWorkspaces
	}
	return defaultMaxOwnedWorkspaces
}

// SetMaxOwnedWorkspaces overrides the per-account owned workspace cap (used by
// tests and runtime tuning). Values <= 0 restore the default cap.
func (r *Runtime) SetMaxOwnedWorkspaces(limit int) {
	if r == nil {
		return
	}
	r.maxOwnedWorkspaces = limit
}

func (r *Runtime) CanCreateWorkspaceForProfile(ctx context.Context, profileID, email string) (bool, error) {
	quota, err := r.WorkspaceCreationQuotaForProfile(ctx, profileID, email)
	if err != nil {
		return false, err
	}
	return quota.CanCreate, nil
}

func (r *Runtime) WorkspaceCreationQuotaForProfile(ctx context.Context, profileID, email string) (WorkspaceCreationQuota, error) {
	return r.workspaceCreationQuota(ctx, profileID, email, false)
}

// WorkspaceCreationQuotaForIdentity applies identity-aware workspace creation
// rules: Platform Owners are never capped by defaultMaxOwnedWorkspaces.
func (r *Runtime) WorkspaceCreationQuotaForIdentity(ctx context.Context, id *PadIdentity) (WorkspaceCreationQuota, error) {
	if id == nil {
		return WorkspaceCreationQuota{}, nil
	}
	return r.workspaceCreationQuota(ctx, id.ProfileID, id.Email, id.IsPlatformOwner)
}

func (r *Runtime) workspaceCreationQuota(ctx context.Context, profileID, email string, isPlatformOwner bool) (WorkspaceCreationQuota, error) {
	limit := r.ownedWorkspaceLimit()
	baseDomain := ""
	if r != nil {
		baseDomain = r.appBaseDomain
	}
	bctx := tenant.BypassContext(ctx)
	normalized := normalizeEmail(email)
	padProfile := nullableUUID(profileID)
	owned, _, err := countOwnedWorkspaces(bctx, r.app.DBPool(), normalized, padProfile, "")
	if err != nil {
		return WorkspaceCreationQuota{Limit: limit, BaseDomain: baseDomain}, err
	}
	if isPlatformOwner {
		return WorkspaceCreationQuota{
			Owned:      owned,
			Limit:      0,
			CanCreate:  true,
			Unlimited:  true,
			BaseDomain: baseDomain,
		}, nil
	}
	canCreate := owned < limit
	if canCreate {
		operator, err := emailHasOperatorAccount(bctx, r.app.DBPool(), normalized)
		if err != nil {
			return WorkspaceCreationQuota{Owned: owned, Limit: limit, BaseDomain: baseDomain}, err
		}
		if operator {
			canCreate = false
		} else {
			unscopedID, err := findUnscopedOwnableUser(bctx, r.app.DBPool(), normalized, padProfile)
			if err != nil {
				return WorkspaceCreationQuota{Owned: owned, Limit: limit, BaseDomain: baseDomain}, err
			}
			if unscopedID == "" {
				blocked, err := unjoinedAccountBlocksNewMember(bctx, r.app.DBPool(), normalized, padProfile)
				if err != nil {
					return WorkspaceCreationQuota{Owned: owned, Limit: limit, BaseDomain: baseDomain}, err
				}
				if blocked {
					canCreate = false
				}
			}
		}
	}
	return WorkspaceCreationQuota{
		Owned:      owned,
		Limit:      limit,
		CanCreate:  canCreate,
		BaseDomain: baseDomain,
	}, nil
}

// countOwnedWorkspaces counts distinct active workspaces owned by this member
// (tenants.created_by_id pointing to one of their non-operator accounts) and,
// when requestedHost is non-empty, returns the owner user_id of an already
// owned workspace with that exact host so retries replay idempotently.
func countOwnedWorkspaces(ctx context.Context, db rowQuerier, email string, padProfile any, requestedHost string) (int, string, error) {
	host := strings.ToLower(strings.TrimSpace(requestedHost))
	var owned int
	var sameHostUserID string
	err := db.QueryRow(ctx, `
		SELECT COUNT(DISTINCT t.id),
		       COALESCE(MAX(CASE WHEN $3 <> '' AND lower(COALESCE(t.host, '')) = $3 THEN u.id::text END), '')
		  FROM workspace_members u
		  JOIN tenants t
		    ON t.id = u.tenant_id
		   AND t.created_by_id = u.id::text
		   AND t.deleted_at IS NULL
		 WHERE (u.user_id = $2::uuid OR (lower(u.email) = $1 AND (u.user_id IS NULL OR $2::uuid IS NULL)))
		   AND u.deleted_at IS NULL
		   AND NOT `+operatorAccountSQL, email, padProfile, host).Scan(&owned, &sameHostUserID)
	if err != nil {
		return 0, "", fmt.Errorf("count owned workspaces: %w", err)
	}
	return owned, sameHostUserID, nil
}

// findUnscopedOwnableUser returns an existing tenant-less account that can own
// a new workspace for this member, or "" when none exists.
func findUnscopedOwnableUser(ctx context.Context, db rowQuerier, email string, padProfile any) (string, error) {
	var userID string
	err := db.QueryRow(ctx, `
		SELECT u.id
		  FROM workspace_members u
		 WHERE (u.user_id = $2::uuid OR (lower(u.email) = $1 AND (u.user_id IS NULL OR $2::uuid IS NULL)))
		   AND u.deleted_at IS NULL
		   AND u.tenant_id IS NULL
		   AND NOT `+operatorAccountSQL+`
		   AND (`+identity.WorkspaceOwnableSQL("u", "$2")+`)
		 ORDER BY u.created_at ASC
		 LIMIT 1`, email, padProfile).Scan(&userID)
	if err == nil {
		return userID, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return "", fmt.Errorf("find unscoped workspace user: %w", err)
}

func workspaceLimitConflict(limit int) *ClientError {
	return &ClientError{
		Status:  http.StatusConflict,
		Message: fmt.Sprintf("workspace limit reached: your account can own up to %d workspaces", limit),
	}
}

// unjoinedAccountBlocksNewMember reports whether a tenant-less account that
// cannot own a workspace still holds the member's profile or LinearBits email
// (users_pad_profile_tenant_key, users_linearbits_member_unjoined_email_key),
// so no new member account can be created beside it.
func unjoinedAccountBlocksNewMember(ctx context.Context, db rowQuerier, email string, padProfile any) (bool, error) {
	var blocked bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (
		  SELECT 1 FROM workspace_members u
		   WHERE u.tenant_id IS NULL AND u.deleted_at IS NULL AND NOT u.is_platform_operator
		     AND (u.user_id = $2::uuid OR (u.linearbits_member AND lower(u.email) = $1)))`,
		email, padProfile).Scan(&blocked)
	if err != nil {
		return false, fmt.Errorf("check unjoined member accounts: %w", err)
	}
	return blocked, nil
}

func unownableAccountConflict() *ClientError {
	return &ClientError{Status: http.StatusConflict, Message: "An older ERP account with your email cannot own a new workspace. Ask an ERP platform administrator to close it, then try again."}
}

func (r *Runtime) ensureUnscopedUserForProvisioning(ctx context.Context, profileID, email, displayName, requestedHost string, isPlatformOwner bool) (string, error) {
	var userID string
	padProfile := nullableUUID(profileID)
	limit := r.ownedWorkspaceLimit()
	// Take a fresh snapshot after acquiring the lock, including on pools that
	// normally use repeatable read.
	err := r.inBypassTxWithOptions(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(ctx context.Context, tx pgx.Tx) error {
		// An unscoped email has no uniqueness constraint. Select or create the
		// account under one lock before ProvisionTenant starts locking by user ID.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('erp:workspace-member:' || $1::text, 0))`, email); err != nil {
			return fmt.Errorf("lock workspace member: %w", err)
		}
		owned, sameHostUserID, err := countOwnedWorkspaces(ctx, tx, email, padProfile, requestedHost)
		if err != nil {
			return err
		}
		// Retrying or concurrently submitting the exact same workspace host
		// replays idempotently against the owning user account.
		if sameHostUserID != "" {
			userID = sameHostUserID
			if padProfile != nil {
				if _, err := tx.Exec(ctx, `
					UPDATE workspace_members
					   SET user_id = COALESCE(user_id, $2::uuid)
					 WHERE id = $1`, userID, padProfile); err != nil {
					return fmt.Errorf("link pad profile to erp user: %w", err)
				}
			}
			return nil
		}
		if !isPlatformOwner {
			operator, err := emailHasOperatorAccount(ctx, tx, email)
			if err != nil {
				return err
			}
			if operator {
				return operatorEmailConflict()
			}
			if owned >= limit {
				return workspaceLimitConflict(limit)
			}
		}
		candidateID, err := findUnscopedOwnableUser(ctx, tx, email, padProfile)
		if err != nil {
			return err
		}
		if candidateID != "" {
			userID = candidateID
			if padProfile != nil {
				if _, err := tx.Exec(ctx, `
					UPDATE workspace_members
					   SET user_id = COALESCE(user_id, $2::uuid)
					 WHERE id = $1`, userID, padProfile); err != nil {
					return fmt.Errorf("link pad profile to erp user: %w", err)
				}
			}
			return nil
		}
		blocked, err := unjoinedAccountBlocksNewMember(ctx, tx, email, padProfile)
		if err != nil {
			return err
		}
		if blocked {
			return unownableAccountConflict()
		}
		now := time.Now().UTC()
		userID = uuid.NewString()
		if _, err := tx.Exec(ctx, `
			INSERT INTO workspace_members (
				id, tenant_id, email, password_hash, full_name, status, linearbits_member, user_id, created_at, updated_at
			) VALUES ($1, NULL, $2, NULL, $3, 'active', true, $4::uuid, $5, $5)`,
			userID, email, memberName(displayName, email), padProfile, now); err != nil {
			return fmt.Errorf("erp create member account: %w", err)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return userID, nil
}
