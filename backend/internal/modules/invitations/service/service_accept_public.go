package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	invtypes "github.com/LinearBits/linear-erp/internal/modules/invitations/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// openInvitation returns the invitation of token, or why it cannot be used:
// reason is set, and the invitation nil, when the token is unknown, used or
// expired.
func (s *DefaultService) openInvitation(ctx context.Context, token string) (inv *invtypes.Invitation, reason string, err error) {
	if strings.TrimSpace(token) == "" {
		return nil, "invalid invitation", nil
	}
	inv, err = s.repo.GetByToken(ctx, token)
	if err != nil {
		return nil, "", apperr.Internal("look up invitation", err)
	}
	switch {
	case inv == nil:
		return nil, "invalid invitation", nil
	case inv.Status != "pending":
		return nil, "invitation is no longer pending", nil
	case !time.Now().Before(inv.ExpiresAt):
		return nil, "invitation has expired", nil
	}
	// The link is opened on the inviting workspace's own address. On another
	// workspace's address the page would show that workspace's name around
	// this company's invitation and send the new member to the wrong sign-in.
	if s.onAnotherWorkspace(ctx, inv.TenantID) {
		return nil, "this invitation is for another workspace; open the link from your invitation email", nil
	}
	if !s.inviterMayStillGrant(ctx, inv) {
		return nil, inviterCannotGrantReason, nil
	}
	return inv, "", nil
}

// onAnotherWorkspace reports a request made from the page of a workspace
// other than tenantID: the request host names that workspace, or (the API on
// its own host) the page names it in X-Tenant-Hint. A request that names no
// workspace, or one that cannot be resolved, is not refused: the token is
// the credential.
func (s *DefaultService) onAnotherWorkspace(ctx context.Context, tenantID string) bool {
	if host := strings.TrimSpace(tenant.FromContext(ctx).TenantID); host != "" {
		return host != tenantID
	}
	hint := workspaceLabel(tenant.SignupHintFromContext(ctx))
	if hint == "" || s.workspaces == nil {
		return false
	}
	t, err := s.workspaces.GetTenant(tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID}), tenantID)
	if err != nil || t == nil {
		return false
	}
	host, _ := t["host"].(string)
	own := workspaceLabel(host)
	return own != "" && own != hint
}

// workspaceLabel is the workspace name of a host or hint: its first label,
// lower-case, without a port.
func workspaceLabel(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if i := strings.IndexAny(host, ":/"); i >= 0 {
		host = host[:i]
	}
	if i := strings.IndexByte(host, '.'); i > 0 {
		host = host[:i]
	}
	return host
}

// findAccount returns the account registered to email in any tenant (emails
// are unique across tenants), or nil. A lookup failure is an error, never
// "no account".
func (s *DefaultService) findAccount(ctx context.Context, addr string) (*plugincaps.UserWriteInfo, error) {
	// A cleared scope makes the lookup global even on a tenant's own host.
	user, err := s.userWrite.FindByEmail(tenant.WithScope(ctx, tenant.Scope{}), addr)
	if err != nil {
		if errors.Is(err, plugincaps.ErrUserNotFound) {
			return nil, nil
		}
		return nil, apperr.Internal("look up account", err)
	}
	return user, nil
}

// ValidateInvitationToken describes a usable invitation for the accept page,
// or why it cannot be used.
func (s *DefaultService) ValidateInvitationToken(ctx context.Context, token string) (*invtypes.ValidateInvitationResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ValidateInvitationToken")
	defer span.End()
	inv, reason, err := s.openInvitation(ctx, token)
	if err != nil {
		return nil, err
	}
	if inv == nil {
		return &invtypes.ValidateInvitationResponse{Valid: false, Error: reason}, nil
	}
	account, err := s.findAccount(ctx, inv.Email)
	if err != nil {
		return nil, err
	}
	tenantCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: inv.TenantID})
	companyName, err := s.userWrite.GetCompanyDisplayName(tenantCtx, inv.CompanyID)
	if err != nil || companyName == "" {
		companyName = "Company"
	}
	// Emails are unique across workspaces, and whoever sent the invitation
	// holds its link: an account of another workspace is not confirmed (nor
	// named) here, or inviting an address would tell whether it is registered
	// anywhere. Accept refuses it after the password.
	sameWorkspace := account != nil && account.TenantID == inv.TenantID
	user := invtypes.InvitationUser{Email: inv.Email, Exists: sameWorkspace, FullName: localPart(inv.Email)}
	if sameWorkspace && account.FullName != "" {
		user.FullName = account.FullName
	}
	return &invtypes.ValidateInvitationResponse{
		Valid:   true,
		User:    &user,
		Company: &invtypes.InvitationCompany{ID: inv.CompanyID, Name: companyName},
	}, nil
}

// AcceptInvitation accepts an invitation. A new email gets an account in the
// invitation's tenant with the given password. An existing account must
// prove ownership with its current password, and is then granted the company;
// an account belongs to one tenant, so one of another tenant is refused. The
// claim and every write run in one transaction scoped to the invitation's
// tenant.
func (s *DefaultService) AcceptInvitation(ctx context.Context, req invtypes.InvitationAcceptRequest) (any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.AcceptInvitation")
	defer span.End()
	if err := req.Validate(); err != nil {
		return nil, err
	}
	inv, reason, err := s.openInvitation(ctx, req.Token)
	if err != nil {
		return nil, err
	}
	if inv == nil {
		return nil, apperr.Validation(reason)
	}
	account, err := s.findAccount(ctx, inv.Email)
	if err != nil {
		return nil, err
	}
	if account != nil {
		if !accountEligibleForInvitation(account.Status) {
			return nil, apperr.Validation("account is not eligible to accept this invitation")
		}
		// Whoever holds the link must own the account: a forwarded or leaked
		// link cannot take it over.
		if err := s.userWrite.VerifyPassword(ctx, inv.Email, req.Password); err != nil {
			return nil, err
		}
		// Only a tenant-less account can be granted a company of a tenant
		// that is not its own. Said after the password, to the owner only.
		if account.TenantID != "" && account.TenantID != inv.TenantID {
			return nil, apperr.Conflict("this email already has an account in another workspace; ask to be invited with a different email")
		}
		// They may have been added to the company since the invitation went out.
		member, err := s.userWrite.IsCompanyMember(tenant.WithScope(ctx, tenant.Scope{TenantID: inv.TenantID}), account.ID, inv.CompanyID)
		if err != nil {
			return nil, apperr.Internal("check company membership", err)
		}
		if member {
			return nil, apperr.Conflict("you are already a member of this company; sign in instead")
		}
	}

	tenantCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: inv.TenantID, CompanyID: inv.CompanyID})
	var userID string
	err = s.txMgr.WithTx(tenantCtx, func(txCtx context.Context, _ db.Tx) error {
		if err := s.repo.MarkAccepted(txCtx, inv.ID, time.Now()); err != nil {
			return err
		}
		if account == nil {
			name := strings.TrimSpace(req.FullName)
			if name == "" {
				name = localPart(inv.Email)
			}
			created, err := s.userWrite.CreateUser(txCtx, plugincaps.UserCreateInput{
				Email:     inv.Email,
				Password:  req.Password,
				TenantID:  inv.TenantID,
				CompanyID: inv.CompanyID,
				FullName:  name,
				Role:      inv.Role,
			})
			if err != nil {
				return err
			}
			userID = created.ID
			return nil
		}
		userID = account.ID
		return s.userWrite.AddCompanyAccess(txCtx, plugincaps.UserCompanyAccessWrite{
			ID:        uuid.New().String(),
			UserID:    account.ID,
			CompanyID: inv.CompanyID,
			RoleType:  inv.Role,
		})
	})
	if err != nil {
		return nil, err
	}
	s.auditEvent(tenant.WithScope(ctx, tenant.Scope{TenantID: inv.TenantID, CompanyID: inv.CompanyID, UserID: userID}), inv, "invitation.accepted")
	logging.LogSecurityEvent(ctx, slog.LevelInfo, "invitations.invitation_accepted", "invite_accept_complete",
		slog.String("user_id", userID),
		slog.String("invitation_id", inv.ID),
	)
	return map[string]any{"success": true}, nil
}

func localPart(addr string) string {
	name, _, _ := strings.Cut(addr, "@")
	return name
}

// accountEligibleForInvitation refuses accounts an administrator has shut:
// accepting an invite must never reactivate them.
func accountEligibleForInvitation(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "suspended", "disabled", "deleted", "banned", "inactive", "locked", "terminated", "deactivated":
		return false
	default:
		return true
	}
}
