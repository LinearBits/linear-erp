package plugincaps

import "context"

// ---------------------------------------------------------------------------
// auth.service (user provisioning bootstrap)
// ---------------------------------------------------------------------------

// CapAuthService is the capability name for the narrow slice of auth.Service
// (account creation + email verification) that other modules need for
// self-signup / tenant-provisioning flows, without importing the auth module.
const CapAuthService = "auth.service"

// AuthServiceCreateUserInput is the create-account payload for self-signup
// and provisioning flows in other modules.
type AuthServiceCreateUserInput struct {
	TenantID   string
	CompanyID  string
	Email      string
	Password   string
	FullName   string
	Mobile     string
	Role       string
	CustomerID string
}

// AuthServiceUser is the portable account result returned by CreateUser.
type AuthServiceUser struct {
	ID string
}

// AuthServicePort exposes the narrow auth.Service surface (account
// provisioning) that other modules depend on without a direct import.
type AuthServicePort interface {
	CreateUser(ctx context.Context, input AuthServiceCreateUserInput) (*AuthServiceUser, error)
	SendEmailVerification(ctx context.Context, userID string) error
	// SendAccountSetupEmail emails the account its set-password link (the
	// address's owner chooses the password); false when no email can be sent.
	SendAccountSetupEmail(ctx context.Context, userID string) (bool, error)
}
