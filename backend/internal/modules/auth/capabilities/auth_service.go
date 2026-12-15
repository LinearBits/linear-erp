package capabilities

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// UserCreator creates user accounts (auth/users).
type UserCreator interface {
	CreateUser(ctx context.Context, input types.CreateUserInput) (*types.User, error)
}

// EmailVerificationSender sends the email confirmation link and the
// set-password link of a new account (auth/credentials).
type EmailVerificationSender interface {
	SendEmailVerification(ctx context.Context, userID string) error
	SendAccountSetupEmailForUser(ctx context.Context, userID string) (bool, error)
}

// authServicePort exposes account provisioning as plugincaps.AuthServicePort
// so other modules (e.g. system's self-signup flow) can depend on it without
// importing auth.
type authServicePort struct {
	users    UserCreator
	verifier EmailVerificationSender
}

// NewAuthServicePort returns a plugincaps.AuthServicePort that creates users
// with users and sends verification emails with verifier.
func NewAuthServicePort(users UserCreator, verifier EmailVerificationSender) plugincaps.AuthServicePort {
	return &authServicePort{users: users, verifier: verifier}
}

func (p *authServicePort) CreateUser(
	ctx context.Context,
	input plugincaps.AuthServiceCreateUserInput,
) (*plugincaps.AuthServiceUser, error) {
	u, err := p.users.CreateUser(ctx, types.CreateUserInput{
		TenantID:   input.TenantID,
		CompanyID:  input.CompanyID,
		Email:      input.Email,
		Password:   input.Password,
		FullName:   input.FullName,
		Mobile:     input.Mobile,
		Role:       input.Role,
		CustomerID: input.CustomerID,
	})
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, nil
	}
	return &plugincaps.AuthServiceUser{ID: u.ID}, nil
}

func (p *authServicePort) SendEmailVerification(ctx context.Context, userID string) error {
	return p.verifier.SendEmailVerification(ctx, userID)
}

func (p *authServicePort) SendAccountSetupEmail(ctx context.Context, userID string) (bool, error) {
	return p.verifier.SendAccountSetupEmailForUser(ctx, userID)
}

var _ plugincaps.AuthServicePort = (*authServicePort)(nil)
