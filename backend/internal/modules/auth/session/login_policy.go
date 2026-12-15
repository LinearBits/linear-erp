package session

import (
	"context"
)

// LoginFailureCount returns recent failed login attempts for an email.
func (s *Service) LoginFailureCount(ctx context.Context, email string) int {
	if s.lockout == nil {
		return 0
	}
	return s.lockout.FailureCount(ctx, email)
}
