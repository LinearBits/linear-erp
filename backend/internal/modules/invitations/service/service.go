// Package service owns company invitations: issuing them (with role-rank
// escalation checks), listing and revoking them, and the public accept flow.
package service

import (
	"context"
	"log/slog"
	"strings"
	"time"

	invtypes "github.com/LinearBits/linear-erp/internal/modules/invitations/types"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/entitlements"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/validation"
)

// Service is the business-logic surface for company invitations.
type Service interface {
	// CreateInvitation invites email to a company of the caller's tenant and
	// emails the link.
	CreateInvitation(ctx context.Context, in CreateInvitationInput) (*invtypes.CreatedInvitation, error)
	ListByCompany(ctx context.Context, companyID string, includeExpired bool) ([]invtypes.Invitation, error)
	// ResendInvitation sends a pending invitation again with a new link (the
	// old one stops working) and a new expiry.
	ResendInvitation(ctx context.Context, invitationID, companyID string) (*invtypes.CreatedInvitation, error)
	DeleteInvitation(ctx context.Context, invitationID, companyID string) error
	// ValidateInvitationToken backs the public accept page.
	ValidateInvitationToken(ctx context.Context, token string) (*invtypes.ValidateInvitationResponse, error)
	// AcceptInvitation backs the public accept action.
	AcceptInvitation(ctx context.Context, req invtypes.InvitationAcceptRequest) (any, error)
}

// DefaultService is the production implementation of Service.
type DefaultService struct {
	repo      invtypes.InvitationRepository
	userWrite plugincaps.UserWritePort
	txMgr     db.TxManager
	emailSvc  invtypes.EmailSender
	// appBase is where the app is served: the app origin (APP_BASE_URL,
	// scheme and port included) or a bare domain served over https.
	appBase string
	// workspaces resolves a tenant's own address (<slug>.<base domain>) so
	// links open the workspace the invitation is for, like password reset.
	workspaces    plugincaps.SystemLookupPort
	appBaseURL    string
	appBaseDomain string
	audit         audit.Writer
	// inviters resolves an inviter's current role when an invitation is used.
	inviters plugincaps.AuthorizationPort
	// accountSetup emails an account created from a shared invitation link
	// the set-password link its address's owner chooses the password with.
	accountSetup accountSetupSender
	mailQueue    *mailqueue.Queue
	background   pluginkit.BackgroundTasks
}

const invitationMailKind = "invitation"

// WithMailQueue durably enqueues invitation emails in outbound_emails (with
// Forget so the accept link is erased once settled) instead of sending them
// from a fire-and-forget goroutine.
func (s *DefaultService) WithMailQueue(q *mailqueue.Queue) *DefaultService {
	if q != nil {
		q.Handle(invitationMailKind, mailqueue.Handler{Forget: true})
		s.mailQueue = q
	}
	return s
}

// Drain waits for the invitation emails still being sent.
func (s *DefaultService) Drain(ctx context.Context) error { return s.background.Drain(ctx) }

// accountSetupSender emails a new account its set-password link
// (plugincaps.AuthServicePort); false when no email can be sent.
type accountSetupSender interface {
	SendAccountSetupEmail(ctx context.Context, userID string) (bool, error)
}

// WithAccountSetup lets a shared invitation link create an account whose
// password its address's owner sets from an emailed link. Without it such a
// link cannot create an account.
func (s *DefaultService) WithAccountSetup(sender accountSetupSender) *DefaultService {
	s.accountSetup = sender
	return s
}

// WithAudit records invitation events (sent, resent, revoked, accepted).
func (s *DefaultService) WithAudit(w audit.Writer) *DefaultService {
	s.audit = w
	return s
}

func (s *DefaultService) auditEvent(ctx context.Context, inv *invtypes.Invitation, action string) {
	if s.audit == nil || inv == nil {
		return
	}
	s.audit.Write(ctx, "Invitation", inv.ID, action, map[string]any{
		"email": inv.Email, "role": inv.Role, "roles": inv.GivenRoles(), "company_id": inv.CompanyID,
	})
}

// WithWorkspaceAddresses makes invitation links point at the inviting
// tenant's workspace address instead of the main site.
func (s *DefaultService) WithWorkspaceAddresses(tenants plugincaps.SystemLookupPort, appBaseURL, appBaseDomain string) *DefaultService {
	s.workspaces, s.appBaseURL, s.appBaseDomain = tenants, appBaseURL, appBaseDomain
	return s
}

// NewService constructs the invitations service. emailSvc may be nil, in
// which case no invitation emails are sent.
func NewService(
	repo invtypes.InvitationRepository,
	userWrite plugincaps.UserWritePort,
	txMgr db.TxManager,
	emailSvc invtypes.EmailSender,
	appBase string,
) *DefaultService {
	if repo == nil || userWrite == nil || txMgr == nil {
		panic("invitations: NewService needs a repository, a user write port and a transaction manager")
	}
	return &DefaultService{
		repo:      repo,
		userWrite: userWrite,
		txMgr:     txMgr,
		emailSvc:  emailSvc,
		appBase:   appBase,
	}
}

// checkRoles refuses roles the caller of ctx may not give in companyID, and
// returns them as an invitation stores them.
func checkRoles(ctx context.Context, users plugincaps.UserWritePort, companyID string, roles []plugincaps.CompanyRole) ([]plugincaps.CompanyRole, error) {
	return users.CheckRolesToGive(
		plugincaps.WithGate(ctx, plugincaps.Gate{Resource: "invitation", Action: plugincaps.ActionCreate}), companyID, roles)
}

// inviteURL is the accept link embedded in invitation emails: on the
// tenant's workspace address when it has one, else on the app address.
// Without a configured app address it is a path the client resolves against
// its origin.
func (s *DefaultService) inviteURL(ctx context.Context, tenantID, token string) string {
	if origin := s.workspaceOrigin(ctx, tenantID); origin != "" {
		return origin + "/accept-invite?token=" + token
	}
	base := strings.TrimRight(s.appBase, "/")
	if base == "" {
		return "/accept-invite?token=" + token
	}
	if !strings.Contains(base, "://") {
		base = "https://" + base
	}
	return base + "/accept-invite?token=" + token
}

func (s *DefaultService) workspaceOrigin(ctx context.Context, tenantID string) string {
	if s.workspaces == nil || strings.TrimSpace(tenantID) == "" {
		return ""
	}
	t, err := s.workspaces.GetTenant(ctx, tenantID)
	if err != nil || t == nil {
		return ""
	}
	host, _ := t["host"].(string)
	return platformhttp.WorkspaceOrigin(s.appBaseURL, s.appBaseDomain, host)
}

// CreateInvitationInput is the payload for issuing a company invitation. The
// tenant, inviter and inviter's role come from the caller's scope.
type CreateInvitationInput struct {
	Email string
	// Roles are given on acceptance; Role alone names one built-in role.
	Role      string
	Roles     []plugincaps.CompanyRole
	CompanyID string
}

// CreateInvitation validates the invitation, persists it and emails the link.
// The response carries the link too, and says whether an email was queued.
func (s *DefaultService) CreateInvitation(ctx context.Context, in CreateInvitationInput) (*invtypes.CreatedInvitation, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.CreateInvitation")
	defer span.End()
	scope := tenant.FromContext(ctx)
	if err := s.checkCompany(ctx, in.CompanyID); err != nil {
		return nil, err
	}
	addr := strings.ToLower(strings.TrimSpace(in.Email))
	if addr == "" {
		return nil, apperr.Validation("email is required")
	}
	if err := validation.Email("email", addr); err != nil {
		return nil, err
	}
	roles := in.Roles
	if len(roles) == 0 {
		roles = []plugincaps.CompanyRole{{RoleType: in.Role}}
	}
	roles, err := checkRoles(ctx, s.userWrite, in.CompanyID, roles)
	if err != nil {
		return nil, err
	}
	if err := s.refuseMember(ctx, addr, in.CompanyID); err != nil {
		return nil, err
	}
	inv := &invtypes.Invitation{
		Email:      addr,
		TenantID:   scope.TenantID,
		CompanyID:  in.CompanyID,
		Role:       roles[0].RoleType,
		Roles:      roles,
		InvitedBy:  scope.UserID,
		LinkShared: !s.canEmailInvitations(),
	}
	if err := heldToRule(ctx, inv); err != nil {
		return nil, err
	}
	if err := s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		return entitlements.RoomForPerson(txCtx, scope.TenantID, addr)
	}); err != nil {
		return nil, err
	}
	existing, err := s.repo.GetPendingByEmail(ctx, addr, in.CompanyID)
	if err != nil {
		return nil, apperr.Internal("check for a pending invitation", err)
	}
	if existing != nil {
		// An expired invitation still holds the one-pending-per-email slot;
		// inviting again replaces it.
		if existing.ExpiresAt.After(time.Now()) {
			return nil, apperr.Conflict("a pending invitation already exists for this email")
		}
		if err := s.repo.Delete(ctx, existing.ID, in.CompanyID); err != nil {
			return nil, apperr.Internal("replace an expired invitation", err)
		}
	}
	if err := s.store(ctx, inv); err != nil {
		return nil, apperr.Wrap("create invitation", err)
	}
	s.auditEvent(ctx, inv, "invitation.sent")
	return s.deliverInvitation(ctx, inv, "create")
}

// canEmailInvitations reports whether invitation emails can be sent: mail
// delivery and an absolute app address (for the link) are configured.
func (s *DefaultService) canEmailInvitations() bool {
	if s.appBase == "" {
		return false
	}
	return (s.mailQueue != nil && s.mailQueue.Available()) || (s.emailSvc != nil && s.emailSvc.Available())
}

// deliverInvitation emails inv's accept link, or, when no email can be sent
// (inv.LinkShared), returns the link for the inviter to share. An emailed link
// is never returned: only the invitee's mailbox holds it, so opening it
// proves the invitee owns the address, and the inviter cannot use it to pick
// the new account's password.
func (s *DefaultService) deliverInvitation(ctx context.Context, inv *invtypes.Invitation, eventKind string) (*invtypes.CreatedInvitation, error) {
	if inv.LinkShared {
		return &invtypes.CreatedInvitation{Invitation: *inv, InviteURL: s.inviteURL(ctx, invitationTenant(ctx, inv), inv.Token)}, nil
	}
	if s.mailQueue != nil && s.mailQueue.Available() {
		if err := s.enqueueInvitationEmail(ctx, inv, eventKind); err != nil {
			return nil, err
		}
		return &invtypes.CreatedInvitation{Invitation: *inv, EmailQueued: true}, nil
	}
	detached := tenant.DetachedScopeContext(ctx, "invitations", "send_email", tenant.FromContext(ctx))
	s.background.Go(func() {
		defer logging.Recover(detached, "erp.invitations.send_email")
		s.sendInvitationEmail(detached, inv)
	})
	return &invtypes.CreatedInvitation{Invitation: *inv, EmailQueued: true}, nil
}

func (s *DefaultService) enqueueInvitationEmail(ctx context.Context, inv *invtypes.Invitation, eventKind string) error {
	inviterName := ""
	if inviter, err := s.userWrite.FindByIDForAuth(ctx, inv.InvitedBy); err == nil && inviter != nil {
		inviterName = inviter.FullName
	}
	companyName, err := s.userWrite.GetCompanyDisplayName(ctx, inv.CompanyID)
	if err != nil || companyName == "" {
		companyName = inv.CompanyID
	}
	inviteURL := s.inviteURL(ctx, invitationTenant(ctx, inv), inv.Token)
	html, err := email.NewRenderer().RenderInvitation(email.InvitationData{
		CompanyName: companyName,
		InviterName: inviterName,
		InviteURL:   inviteURL,
	})
	if err != nil {
		return apperr.Internal("render invitation email", err)
	}
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" {
		scope.TenantID = invitationTenant(ctx, inv)
	}
	if scope.CompanyID == "" {
		scope.CompanyID = inv.CompanyID
	}
	dedupeKey := "invitation:" + inv.ID + ":" + eventKind
	if eventKind == "resend" {
		// Reissue generates a fresh token, so suffix with its last 8 chars or
		// ExpiresAt unix nano so multiple resends enqueue distinct emails.
		dedupeKey += ":" + inv.ExpiresAt.UTC().Format("20060102150405.000000")
	}
	if _, err := s.mailQueue.Enqueue(tenant.WithScope(ctx, scope), mailqueue.Mail{
		DedupeKey:  dedupeKey,
		Kind:       invitationMailKind,
		EntityType: "Invitation",
		EntityID:   inv.ID,
		To:         inv.Email,
		Subject:    "Join " + companyName + " on " + email.ProductName,
		HTML:       html,
		ExpiresAt:  inv.ExpiresAt,
	}); err != nil {
		return apperr.Internal("queue invitation email", err)
	}
	return nil
}

// ResendInvitation sends a pending invitation again: a new link (the earlier
// one stops working, so a lost or forwarded email is cut off) valid for a full
// invitation lifetime. Only a caller who may grant the invitation's role may
// hand out a working link for it; it is theirs from then on, as the first
// inviter may have left.
func (s *DefaultService) ResendInvitation(ctx context.Context, invitationID, companyID string) (*invtypes.CreatedInvitation, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ResendInvitation")
	defer span.End()
	if strings.TrimSpace(invitationID) == "" {
		return nil, apperr.Validation("invitation id is required")
	}
	if err := s.checkCompany(ctx, companyID); err != nil {
		return nil, err
	}
	current, err := s.repo.GetByID(ctx, invitationID, companyID)
	if err != nil {
		return nil, apperr.Wrap("load invitation", err)
	}
	if current == nil || current.Status != "pending" {
		return nil, apperr.NotFoundMsg("this invitation was accepted or revoked; send a new one")
	}
	if _, err := checkRoles(ctx, s.userWrite, companyID, current.GivenRoles()); err != nil {
		return nil, err
	}
	if err := heldToRule(ctx, current); err != nil {
		return nil, err
	}
	inv, err := s.repo.Reissue(ctx, invitationID, companyID, tenant.FromContext(ctx).UserID, !s.canEmailInvitations())
	if err != nil {
		return nil, apperr.Wrap("resend invitation", err)
	}
	if inv == nil {
		return nil, apperr.NotFoundMsg("this invitation was accepted or revoked; send a new one")
	}
	s.auditEvent(ctx, inv, "invitation.resent")
	return s.deliverInvitation(ctx, inv, "resend")
}

// invitationTenant is the tenant an invitation belongs to.
func invitationTenant(ctx context.Context, inv *invtypes.Invitation) string {
	if inv.TenantID != "" {
		return inv.TenantID
	}
	return tenant.FromContext(ctx).TenantID
}

// errAlreadyMember refuses an invitation for someone who already works in
// the company: accepting it would replace their role.
var errAlreadyMember = apperr.Conflict("this person is already a member of this company; change their role from Users instead")

// refuseMember refuses to invite addr to companyID when its account of the
// caller's tenant already holds an active role there.
func (s *DefaultService) refuseMember(ctx context.Context, addr, companyID string) error {
	account, err := s.findAccount(ctx, addr)
	if err != nil || account == nil || account.TenantID != tenant.FromContext(ctx).TenantID {
		return err
	}
	member, err := s.userWrite.IsCompanyMember(ctx, account.ID, companyID)
	if err != nil {
		return apperr.Internal("check company membership", err)
	}
	if member {
		return errAlreadyMember
	}
	return nil
}

// sendInvitationEmail sends the invitation link; failures are logged.
func (s *DefaultService) sendInvitationEmail(ctx context.Context, inv *invtypes.Invitation) {
	defer logging.Recover(ctx, "invitations.send_email")
	inviterName := ""
	if inviter, err := s.userWrite.FindByIDForAuth(ctx, inv.InvitedBy); err == nil && inviter != nil {
		inviterName = inviter.FullName
	}
	companyName, err := s.userWrite.GetCompanyDisplayName(ctx, inv.CompanyID)
	if err != nil || companyName == "" {
		companyName = inv.CompanyID
	}
	if err := s.emailSvc.SendInvitation(ctx, inv.Email, email.InvitationData{
		CompanyName: companyName,
		InviterName: inviterName,
		InviteURL:   s.inviteURL(ctx, invitationTenant(ctx, inv), inv.Token),
	}); err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "invitations.email.send_failed",
			logging.ErrorAttr(err),
			slog.String("invitation_id", inv.ID),
		)
	}
}

// ListByCompany returns a company's pending invitations.
func (s *DefaultService) ListByCompany(ctx context.Context, companyID string, includeExpired bool) ([]invtypes.Invitation, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ListByCompany")
	defer span.End()
	if err := s.checkCompany(ctx, companyID); err != nil {
		return nil, err
	}
	invitations, err := s.repo.ListByCompany(ctx, companyID, includeExpired)
	if err != nil {
		return nil, apperr.Wrap("list invitations", err)
	}
	if invitations == nil {
		invitations = []invtypes.Invitation{}
	}
	return invitations, nil
}

// DeleteInvitation revokes an invitation of the company.
func (s *DefaultService) DeleteInvitation(ctx context.Context, invitationID, companyID string) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.DeleteInvitation")
	defer span.End()
	if strings.TrimSpace(invitationID) == "" {
		return apperr.Validation("invitation id is required")
	}
	if err := s.checkCompany(ctx, companyID); err != nil {
		return err
	}
	current, err := s.repo.GetByID(ctx, invitationID, companyID)
	if err != nil {
		return apperr.Wrap("load invitation", err)
	}
	if current == nil {
		return apperr.NotFound("invitation", invitationID)
	}
	if current.Status != "pending" {
		return apperr.Conflict("only pending invitations can be revoked")
	}
	if err := authorizeRevoke(ctx, s.inviters, current); err != nil {
		return err
	}
	if err := s.revoke(ctx, current); err != nil {
		return err
	}
	s.auditEvent(ctx, current, "invitation.revoked")
	return nil
}

// checkCompany requires companyID to be a company of the caller's tenant and,
// for a company-scoped session, the session's company.
func (s *DefaultService) checkCompany(ctx context.Context, companyID string) error {
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(companyID) == "" {
		return apperr.Validation("company_id is required")
	}
	if scope.TenantID == "" {
		return tenant.MissingTenantScopeError("invitation")
	}
	if scope.CompanyID != "" && scope.CompanyID != companyID {
		return apperr.Forbidden("company scope mismatch")
	}
	owner, err := s.userWrite.GetCompanyTenantID(ctx, companyID)
	if err != nil {
		return apperr.Internal("look up the invitation's company", err)
	}
	if owner != scope.TenantID {
		return apperr.Forbidden("company does not belong to your tenant")
	}
	return nil
}

var _ Service = (*DefaultService)(nil)
