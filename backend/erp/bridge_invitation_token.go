package erp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/erpcontract"

	invrepo "github.com/LinearBits/linear-erp/internal/modules/invitations/repository"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// States an emailed invitation link can be in for the member who opened it.
const (
	InvitationStatusPending  = erpcontract.InvitationStatusPending
	InvitationStatusAccepted = erpcontract.InvitationStatusAccepted
	InvitationStatusExpired  = erpcontract.InvitationStatusExpired
)

var (
	// ErrInvitationExpired is a pending invitation whose link ran out.
	ErrInvitationExpired = erpcontract.ErrInvitationExpired
	// ErrInvitationAccepted is an invitation that was already accepted.
	ErrInvitationAccepted = erpcontract.ErrInvitationAccepted
	// ErrInvitationEmailMismatch is an invitation sent to an address other
	// than the member's verified LinearBits email.
	ErrInvitationEmailMismatch = erpcontract.ErrInvitationEmailMismatch
)

type (
	TokenInvitation                = erpcontract.TokenInvitation
	AcceptInvitationByTokenRequest = erpcontract.AcceptInvitationByTokenRequest
)

// InvitationForToken describes the invitation token names to the member
// signed in as email. A token that names no invitation, a revoked one, or one
// in a closed workspace is ErrInvitationNotFound.
func (r *Runtime) InvitationForToken(ctx context.Context, token, email string) (*TokenInvitation, error) {
	if r == nil || r.app == nil || r.app.DBPool() == nil {
		return nil, fmt.Errorf("erp runtime is not initialized")
	}
	return invitationForToken(tenant.BypassContext(ctx), r.app.DBPool(), token, email)
}

// AcceptInvitationByTokenForEmail accepts the invitation token names when it
// is still pending and was sent to the member's verified email. Acceptance
// itself is AcceptInvitationForEmail, which checks all of it again under lock.
func (r *Runtime) AcceptInvitationByTokenForEmail(ctx context.Context, req AcceptInvitationByTokenRequest) (*AcceptInvitationResult, error) {
	inv, err := r.InvitationForToken(ctx, req.Token, req.Email)
	if err != nil {
		return nil, err
	}
	if err := inv.AcceptError(); err != nil {
		return nil, err
	}
	return r.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{
		ProfileID:    req.ProfileID,
		Email:        req.Email,
		DisplayName:  req.DisplayName,
		InvitationID: inv.InvitationID,
	})
}

func invitationForToken(ctx context.Context, db rowQuerier, token, email string) (*TokenInvitation, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, ErrInvitationNotFound
	}
	var (
		inv    TokenInvitation
		status string
		live   bool
	)
	err := db.QueryRow(ctx, `
		SELECT ci.id,
		       t.id::text,
		       t.name,
		       ci.company_id,
		       COALESCE(c.name, ''),
		       ci.email,
		       COALESCE(ci.role, ''),
		       COALESCE(ci.status, ''),
		       ci.expires_at,
		       ci.expires_at > now()
		  FROM company_invitations ci
		  JOIN tenants t ON t.id = ci.tenant_id
		  LEFT JOIN companies c ON c.id = ci.company_id
		 WHERE ci.token_hash = $1
		   AND ci.deleted_at IS NULL
		   AND t.deleted_at IS NULL
		   AND t.is_active = true
		   AND COALESCE(t.archived, false) = false`, invrepo.TokenHash(token)).Scan(
		&inv.InvitationID, &inv.TenantID, &inv.TenantName, &inv.CompanyID, &inv.CompanyName,
		&inv.InvitedEmail, &inv.Role, &status, &inv.ExpiresAt, &live)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInvitationNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("erp load invitation by token: %w", err)
	}
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "accepted":
		inv.Status = InvitationStatusAccepted
	case "pending":
		inv.Status = InvitationStatusExpired
		if live {
			inv.Status = InvitationStatusPending
		}
	default:
		return nil, ErrInvitationNotFound
	}
	member := normalizeEmail(email)
	inv.EmailMatches = member != "" && member == normalizeEmail(inv.InvitedEmail)
	return &inv, nil
}
