package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/validation"
)

// ValidateInvitationResponse is returned by the public validateInvitationToken function.
type ValidateInvitationResponse struct {
	Valid   bool               `json:"valid"`
	Error   string             `json:"error,omitempty"`
	User    *InvitationUser    `json:"user,omitempty"`
	Company *InvitationCompany `json:"company,omitempty"`
}

// InvitationUser describes the invitee. Exists means the email already has an
// account, which must then confirm its current password to accept.
type InvitationUser struct {
	Email    string `json:"email"`
	FullName string `json:"full_name"`
	Exists   bool   `json:"exists"`
}

// InvitationCompany is the company the invitation grants access to.
type InvitationCompany struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// InvitationAcceptRequest carries parameters for the public acceptInvitation function.
type InvitationAcceptRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
	// FullName names a new account; without it the email's local part does.
	FullName string `json:"full_name,omitempty"`
}

// Validate checks the request shape. The password is either an existing
// account's current password or a new account's password, whose strength
// account creation checks.
func (r *InvitationAcceptRequest) Validate() error {
	if r.Token == "" {
		return errors.Validation("token is required")
	}
	return validation.Required("password", r.Password)
}
