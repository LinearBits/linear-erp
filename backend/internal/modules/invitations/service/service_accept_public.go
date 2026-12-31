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
	"github.com/LinearBits/linear-erp/internal/platform/entitlements"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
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
// invitation's tenant. When the link reached only the invitee's mailbox,
// opening it proved the address: the account takes the given password and
// starts confirmed. A link the inviter was handed proves nothing, so the
// account gets no password anyone knows and its password is set from a link
// emailed to the address, as for an account an administrator creates: whoever
// held the invitation link cannot sign in as the invitee. An existing account must
// prove ownership with its current password, and is then granted the company;
// an account belongs to one tenant, so one of another tenant, or of none, is
// refused. The claim and every write run in one transaction scoped to the
// invitation's tenant.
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
		// Whoever holds the link must own the account: a forwarded or leaked
		// link cannot take it over. Account status is checked only after the
		// password so unauthenticated callers cannot probe which accounts exist
		// or are suspended.
		if err := s.userWrite.VerifyPassword(ctx, inv.Email, req.Password); err != nil {
			return nil, err
		}
		if !accountEligibleForInvitation(account.Status) {
			return nil, apperr.Validation("account is not eligible to accept this invitation")
		}
		// An account works in its own tenant only. Said after the password,
		// to the owner only.
		if account.TenantID != "" && account.TenantID != inv.TenantID {
			return nil, apperr.Conflict("this email already has an account in another workspace; ask to be invited with a different email")
		}
		// A tenant-less account granted a company here would be signed in to
		// this workspace and refused on every request (its tokens are good
		// for tenant-less accounts only), so it is refused here instead.
		if account.TenantID == "" {
			return nil, apperr.Conflict("this email's account does not belong to a workspace yet and cannot join one through an invitation link; ask to be invited with a different email")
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

	// A shared link proves nothing about the mailbox: the new account's
	// password is set from an emailed link, so there must be a way to send it.
	confirm := account == nil && inv.LinkShared
	if confirm && s.accountSetup == nil {
		return nil, errCannotConfirmEmail
	}
	tenantCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: inv.TenantID, CompanyID: inv.CompanyID})
	var userID string
	err = s.txMgr.WithTx(tenantCtx, func(txCtx context.Context, _ db.Tx) error {
		at := time.Now()
		if err := s.repo.MarkAccepted(txCtx, inv.ID, at); err != nil {
			return err
		}
		if account == nil {
			name := strings.TrimSpace(req.FullName)
			if name == "" {
				name = localPart(inv.Email)
			}
			input := plugincaps.UserCreateInput{
				Email:     inv.Email,
				Password:  req.Password,
				TenantID:  inv.TenantID,
				CompanyID: inv.CompanyID,
				FullName:  name,
				Roles:     inv.GivenRoles(),
			}
			if confirm {
				input.Password = uuid.New().String() + "A1!"
			} else {
				verified := true
				input.EmailVerified = &verified
			}
			created, err := s.userWrite.CreateUser(txCtx, input)
			if err != nil {
				return err
			}
			userID = created.ID
			if confirm {
				// In the transaction: no set-password email, no account.
				queued, err := s.accountSetup.SendAccountSetupEmail(txCtx, created.ID)
				if err != nil {
					return err
				}
				if !queued {
					return errCannotConfirmEmail
				}
			}
		} else {
			userID = account.ID
			if err := GiveRoles(txCtx, s.userWrite, account.ID, inv); err != nil {
				return err
			}
		}
		return AnnounceAccepted(txCtx, inv, userID, at)
	})
	if entitlements.IsLimit(err) {
		return nil, apperr.Conflict(NoRoomMessage)
	}
	if RuledOut(err) {
		return nil, apperr.Conflict(RuledOutMessage)
	}
	if err != nil {
		return nil, err
	}
	s.auditEvent(tenant.WithScope(ctx, tenant.Scope{TenantID: inv.TenantID, CompanyID: inv.CompanyID, UserID: userID}), inv, "invitation.accepted")
	logging.LogSecurityEvent(ctx, slog.LevelInfo, "invitations.invitation_accepted", "invite_accept_complete",
		slog.String("user_id", userID),
		slog.String("invitation_id", inv.ID),
	)
	if confirm {
		return map[string]any{"success": true, "password_setup_emailed": true}, nil
	}
	return map[string]any{"success": true}, nil
}

// NoRoomMessage is what an invited person reads when the workspace's plan
// covers nobody else: only an administrator there can do something about it.
const NoRoomMessage = "This workspace has no free place for another person right now. Ask the person who invited you to make room, then open this link again."

// RuledOutMessage is what an invited person reads when a rule of the company
// stops them. They do not work there yet: what its rules are called and ask for
// stays with the company.
const RuledOutMessage = "This company cannot take you in with this invitation right now. Ask the person who invited you."

// RuledOut reports an acceptance that a rule of the company stopped.
func RuledOut(err error) bool {
	var app *apperr.AppError
	if !errors.As(err, &app) {
		return false
	}
	named, _ := app.Details.(map[string]any)
	return named[rulehooks.RefusedBy] != nil
}

// GiveRoles gives an existing account the invitation's roles in its company.
func GiveRoles(ctx context.Context, users plugincaps.UserWritePort, userID string, inv *invtypes.Invitation) error {
	for _, role := range inv.GivenRoles() {
		if err := users.AddCompanyAccess(ctx, plugincaps.UserCompanyAccessWrite{
			ID: uuid.New().String(), UserID: userID, CompanyID: inv.CompanyID,
			RoleType: role.RoleType, RoleID: role.RoleID, WarehouseIDs: role.WarehouseIDs,
		}); err != nil {
			return err
		}
	}
	return nil
}

// errCannotConfirmEmail refuses a new account from a shared invitation link
// where no set-password email can be sent: nothing would prove the invitee
// owns the address.
var errCannotConfirmEmail = apperr.Conflict("this invitation link cannot create a new account because no email can be sent to confirm your address; ask an administrator to add you instead")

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
