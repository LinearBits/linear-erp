package erp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/erpcontract"

	invservice "github.com/LinearBits/linear-erp/internal/modules/invitations/service"
	invtypes "github.com/LinearBits/linear-erp/internal/modules/invitations/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitlements"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ErrInvitationNotFound covers an invitation that does not exist, is not
// pending, has expired, or was sent to another address: the caller learns
// nothing about which.
var ErrInvitationNotFound = erpcontract.ErrInvitationNotFound

type (
	WorkspaceInvitation     = erpcontract.WorkspaceInvitation
	AcceptInvitationRequest = erpcontract.AcceptInvitationRequest
	AcceptInvitationResult  = erpcontract.AcceptInvitationResult
)

// ListInvitationsForEmail returns the pending, unexpired invitations sent to
// email in active workspaces, newest first.
func (r *Runtime) ListInvitationsForEmail(ctx context.Context, email string) ([]WorkspaceInvitation, error) {
	if r == nil || r.app == nil || r.app.DBPool() == nil {
		return []WorkspaceInvitation{}, nil
	}
	normalized := normalizeEmail(email)
	if normalized == "" {
		return []WorkspaceInvitation{}, nil
	}
	return listInvitationsForEmail(tenant.BypassContext(ctx), r.app.DBPool(), normalized)
}

type invitationQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func listInvitationsForEmail(ctx context.Context, db invitationQuerier, normalized string) ([]WorkspaceInvitation, error) {
	rows, err := db.Query(ctx, `
		SELECT ci.id,
		       t.id::text,
		       t.name,
		       COALESCE(t.host, ''),
		       ci.company_id,
		       COALESCE(c.name, ''),
		       COALESCE(ci.role, ''),
		       COALESCE(NULLIF(inviter.full_name, ''), inviter.email, ''),
		       ci.expires_at
		  FROM company_invitations ci
		  JOIN tenants t ON t.id = ci.tenant_id
		  LEFT JOIN companies c ON c.id = ci.company_id
		  LEFT JOIN workspace_members inviter ON inviter.id = ci.invited_by
		 WHERE lower(ci.email) = $1
		   AND ci.status = 'pending'
		   AND ci.deleted_at IS NULL
		   AND ci.expires_at > now()
		   AND t.deleted_at IS NULL
		   AND t.is_active = true
		   AND COALESCE(t.archived, false) = false
		 ORDER BY ci.created_at DESC`, normalized)
	if err != nil {
		return nil, fmt.Errorf("erp list invitations: %w", err)
	}
	defer rows.Close()
	out := make([]WorkspaceInvitation, 0)
	for rows.Next() {
		var inv WorkspaceInvitation
		if err := rows.Scan(&inv.InvitationID, &inv.TenantID, &inv.TenantName, &inv.Host,
			&inv.CompanyID, &inv.CompanyName, &inv.Role, &inv.InvitedBy, &inv.ExpiresAt); err != nil {
			return nil, fmt.Errorf("erp scan invitation: %w", err)
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

// AcceptInvitationForEmail accepts a pending invitation for the LinearBits
// member it was sent to.
//
// An ERP account works in one workspace (its tokens are accepted in its own
// tenant only), so a member holds one account in each workspace they belong
// to. The member's account in the invited workspace is granted the company;
// a member without one gets one there, created as the invitations module
// creates an invitee's (role, employee record, user.created) and marked as a
// LinearBits member's account, which is signed in to through LinearBits. The
// member's accounts in other workspaces, including one they own, are not
// touched. A shut account is refused, and so is the email of an ERP platform
// administrator. The grant and the acceptance land in one transaction.
func (r *Runtime) AcceptInvitationForEmail(ctx context.Context, req AcceptInvitationRequest) (*AcceptInvitationResult, error) {
	if r == nil || r.app == nil || r.app.DBPool() == nil || r.app.ModuleServices() == nil {
		return nil, fmt.Errorf("erp runtime is not initialized")
	}
	deps := r.app.ModuleServices().Deps
	if deps.TxMgr == nil || deps.Registry == nil {
		return nil, fmt.Errorf("erp runtime is not initialized")
	}
	res, err := invitationAcceptance{
		db:       r.app.DBPool(),
		txMgr:    deps.TxMgr,
		users:    pluginkit.UserWriteFromRegistry(deps.Registry),
		inviters: pluginkit.AuthorizationFromRegistry(deps.Registry),
	}.accept(ctx, req)
	if err != nil {
		return nil, err
	}
	// The member's next request in that workspace sees the new company.
	r.sessionCache.forget(normalizeEmail(req.Email))
	return res, nil
}

type invitationAcceptance struct {
	db    rowQuerier
	txMgr db.TxManager
	users plugincaps.UserWritePort
	// inviters resolves the inviter's current role, re-checked under the
	// invitation's lock as the invitations module's own accept does.
	inviters plugincaps.AuthorizationPort
}

func (a invitationAcceptance) accept(ctx context.Context, req AcceptInvitationRequest) (*AcceptInvitationResult, error) {
	email := normalizeEmail(req.Email)
	invitationID := strings.TrimSpace(req.InvitationID)
	if email == "" || invitationID == "" {
		return nil, ErrInvitationNotFound
	}

	// Which workspace the invitation is for decides the transaction's scope,
	// so it is read first; the transaction locks and checks it again.
	bctx := tenant.BypassContext(ctx)
	var tenantID, companyID string
	err := a.db.QueryRow(bctx, `
		SELECT ci.tenant_id::text, ci.company_id
		  FROM company_invitations ci
		  JOIN tenants t ON t.id = ci.tenant_id
		 WHERE ci.id = $1
		   AND lower(ci.email) = $2
		   AND ci.status = 'pending'
		   AND ci.deleted_at IS NULL
		   AND ci.expires_at > now()
		   AND t.deleted_at IS NULL
		   AND t.is_active = true
		   AND COALESCE(t.archived, false) = false`, invitationID, email).Scan(&tenantID, &companyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInvitationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("erp load invitation: %w", err)
	}

	operator, err := emailHasOperatorAccount(bctx, a.db, email)
	if err != nil {
		return nil, err
	}
	if operator {
		return nil, operatorEmailConflict()
	}

	var res AcceptInvitationResult
	tctx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	err = a.txMgr.WithTx(tctx, func(txCtx context.Context, _ db.Tx) error {
		q := db.TxFromContext(txCtx)
		if q == nil {
			return fmt.Errorf("erp accept invitation: no transaction")
		}
		inv := invtypes.Invitation{ID: invitationID, TenantID: tenantID, CompanyID: companyID, Email: email}
		var roles []byte
		err := q.QueryRow(txCtx, `
			SELECT COALESCE(role, ''), COALESCE(invited_by::text, ''), roles, expires_at
			  FROM company_invitations
			 WHERE id = $1 AND tenant_id = $2::uuid AND lower(email) = $3
			   AND status = 'pending' AND deleted_at IS NULL AND expires_at > now()
			 FOR UPDATE`, invitationID, tenantID, email).Scan(&inv.Role, &inv.InvitedBy, &roles, &inv.ExpiresAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvitationNotFound
		}
		if err != nil {
			return fmt.Errorf("erp lock invitation: %w", err)
		}
		if err := json.Unmarshal(roles, &inv.Roles); err != nil {
			return fmt.Errorf("erp read invitation roles: %w", err)
		}
		// An inviter demoted or removed since cannot have an earlier
		// invitation grant what they no longer could.
		if !invservice.InviterMayStillGrant(txCtx, a.inviters, a.users, &inv) {
			return &ClientError{Status: http.StatusForbidden, Message: "The person who invited you can no longer grant this role. Ask for a new invitation."}
		}

		// The member's account there: the one linked to their LinearBits
		// profile (whatever email it was made with), else the one under the
		// invited email.
		padProfile := nullableUUID(req.ProfileID)
		var userID, status, linkedProfile string
		err = q.QueryRow(txCtx, `
			SELECT id, COALESCE(status, 'active'), COALESCE(user_id::text, '')
			  FROM workspace_members
			 WHERE tenant_id = $1::uuid AND deleted_at IS NULL
			   AND (lower(email) = $2 OR ($3::uuid IS NOT NULL AND user_id = $3::uuid))
			 ORDER BY (user_id = $3::uuid) IS TRUE DESC, created_at ASC
			 LIMIT 1`, tenantID, email, padProfile).Scan(&userID, &status, &linkedProfile)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			created, err := a.users.CreateUser(txCtx, plugincaps.UserCreateInput{
				Email:            email,
				TenantID:         tenantID,
				CompanyID:        companyID,
				FullName:         memberName(req.DisplayName, email),
				Roles:            inv.GivenRoles(),
				LinearBitsMember: true,
			})
			if err != nil {
				return err
			}
			userID = created.ID
		case err != nil:
			return fmt.Errorf("erp find workspace account: %w", err)
		default:
			// Accepting an invitation never reopens an account an
			// administrator has shut.
			if !accountEligibleForInvitation(status) {
				return &ClientError{Status: http.StatusForbidden, Message: "Your account in this workspace is not active. Ask the workspace owner to restore it."}
			}
			if accountOfAnotherMember(linkedProfile, padProfile) {
				return &ClientError{Status: http.StatusConflict, Message: "This email's account in the workspace belongs to another LinearBits account. Ask the workspace owner to invite the email you sign in with."}
			}
			// They may have been added to the company since the invitation
			// went out: their roles are then changed under People, not added to
			// by an old invitation, as the invitations module's own accept refuses to.
			member, err := a.users.IsCompanyMember(txCtx, userID, companyID)
			if err != nil {
				return fmt.Errorf("erp check company membership: %w", err)
			}
			if member {
				return &ClientError{Status: http.StatusConflict, Message: "You are already a member of this company. Open it from your workspaces."}
			}
			if err := invservice.GiveRoles(txCtx, a.users, userID, &inv); err != nil {
				return err
			}
		}
		if padProfile != nil {
			if _, err := q.Exec(txCtx, `
				UPDATE workspace_members
				   SET user_id = COALESCE(user_id, $2::uuid),
				       linearbits_member = true,
				       updated_at = now()
				 WHERE id = $1`, userID, padProfile); err != nil {
				return fmt.Errorf("erp link accepted workspace user: %w", err)
			}
		}
		at := time.Now()
		if _, err := q.Exec(txCtx, `
			UPDATE company_invitations
			   SET status = 'accepted', accepted_at = $2, updated_at = now()
			 WHERE id = $1`, invitationID, at); err != nil {
			return fmt.Errorf("erp mark invitation accepted: %w", err)
		}
		if err := invservice.AnnounceAccepted(txCtx, &inv, userID, at); err != nil {
			return err
		}
		res = AcceptInvitationResult{ERPUserID: userID, TenantID: tenantID, CompanyID: companyID}
		return nil
	})
	if entitlements.IsLimit(err) {
		return nil, &ClientError{Status: http.StatusConflict, Message: invservice.NoRoomMessage}
	}
	if invservice.RuledOut(err) {
		return nil, &ClientError{Status: http.StatusConflict, Message: invservice.RuledOutMessage}
	}
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// accountEligibleForInvitation mirrors the invitations module: accepting an
// invitation must never reactivate an account an administrator has shut.
func accountEligibleForInvitation(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "suspended", "disabled", "deleted", "banned", "inactive", "locked", "terminated", "deactivated":
		return false
	default:
		return true
	}
}

// accountOfAnotherMember reports whether a workspace account is linked to a
// LinearBits profile other than the accepting member's (padProfile, nil when
// unknown): its email moved to someone else, and the grant is not theirs.
func accountOfAnotherMember(linkedProfile string, padProfile any) bool {
	member, ok := padProfile.(string)
	return ok && linkedProfile != "" && !strings.EqualFold(linkedProfile, member)
}
