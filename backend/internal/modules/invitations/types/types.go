package types

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Invitation is a company_invitations row.
type Invitation struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	CompanyID string `json:"company_id"`
	TenantID  string `json:"tenant_id"`
	// Role is the strongest of Roles.
	Role string `json:"role"`
	// Roles are given on acceptance; empty on an invitation sent before one
	// could give several, which gives Role.
	Roles      []plugincaps.CompanyRole `json:"roles"`
	Status     string                   `json:"status"` // pending, accepted
	InvitedBy  string                   `json:"invited_by"`
	ExpiresAt  time.Time                `json:"expires_at"`
	AcceptedAt *time.Time               `json:"accepted_at,omitempty"`
	CreatedAt  time.Time                `json:"created_at"`
	UpdatedAt  time.Time                `json:"updated_at"`
	// Token is the raw token, set only by Create for the invitation email;
	// the database keeps its hash.
	Token string `json:"-"`
	// LinkShared is true when the accept link went back to the inviter (no
	// invitation email could be sent), so opening it does not prove that the
	// invitee owns the address.
	LinkShared bool `json:"-"`
}

// GivenRoles are the roles accepting the invitation gives.
func (i *Invitation) GivenRoles() []plugincaps.CompanyRole {
	if len(i.Roles) > 0 {
		return i.Roles
	}
	return []plugincaps.CompanyRole{{RoleType: i.Role}}
}

// CreatedInvitation is the response of issuing an invitation. It is the only
// place the accept link is returned: the token is stored hashed, so the link
// cannot be recovered later. It goes to the caller who created the invitation
// only when no invitation email could be sent; otherwise only the invitee's
// mailbox holds it.
type CreatedInvitation struct {
	Invitation
	// InviteURL is the accept link, for the inviter to share; empty when the
	// invitation email was queued.
	InviteURL string `json:"invite_url"`
	// EmailQueued is true when the invitation email was handed to the mail
	// service; false when outbound email is not configured.
	EmailQueued bool `json:"email_queued"`
}

// EmailSender sends invitation emails; *email.Service satisfies it.
type EmailSender interface {
	SendInvitation(ctx context.Context, to string, data email.InvitationData) error
	// Available reports whether outbound email delivery is configured.
	Available() bool
}

// InvitationRepository is the invitations data access contract. Every method
// but GetByToken is confined to the tenant on the context.
type InvitationRepository interface {
	Create(ctx context.Context, inv *Invitation) error
	GetByToken(ctx context.Context, token string) (*Invitation, error)
	ListByCompany(ctx context.Context, companyID string, includeExpired bool) ([]Invitation, error)
	MarkAccepted(ctx context.Context, id string, at time.Time) error
	Delete(ctx context.Context, id, companyID string) error
	GetPendingByEmail(ctx context.Context, email, companyID string) (*Invitation, error)
	// GetByID returns the company's invitation with that id in the caller's
	// tenant (any status, not revoked), or nil.
	GetByID(ctx context.Context, id, companyID string) (*Invitation, error)
	// Reissue gives a pending invitation of the company a new token and a new
	// expiry (the old link stops working), names invitedBy as its inviter from
	// now on, and returns it with the raw token;
	// linkShared says whether the new link goes back to the inviter. Nil when
	// no pending invitation has that id.
	Reissue(ctx context.Context, id, companyID, invitedBy string, linkShared bool) (*Invitation, error)
}
