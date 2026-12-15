package users

import (
	"context"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// SetDeveloperMode turns the developer tools on or off for the user.
func (s *Service) SetDeveloperMode(ctx context.Context, userID string, enabled bool) error {
	if strings.TrimSpace(userID) == "" {
		return apperr.Unauthorized("not authenticated")
	}
	if err := s.userRepo.SetDeveloperMode(ctx, userID, enabled); err != nil {
		return apperr.Internal("update developer mode", err)
	}
	return nil
}
