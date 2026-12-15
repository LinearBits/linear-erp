package credentials

import (
	"context"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// SendAccountSetupEmailForUser emails the account userID the set-password
// link of SendAccountSetupEmail, for a module that created the account
// without knowing who chose its password. It reports whether an email was
// queued (false when mail or the app address is not configured).
func (s *Service) SendAccountSetupEmailForUser(ctx context.Context, userID string) (bool, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return false, apperr.Internal("lookup user for account setup", err)
	}
	return s.SendAccountSetupEmail(ctx, user, "")
}
