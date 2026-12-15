package session

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
)

const defaultSessionIdleTimeoutMinutes = 30

// ResolveSessionIdleTimeout returns idle timeout minutes by role.
// Encodes the former auth.session.idle_timeout JDM defaults as plain Go.
func (s *Service) ResolveSessionIdleTimeout(_ context.Context, role string) types.SessionIdlePolicy {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "cashier":
		return types.SessionIdlePolicy{IdleTimeoutMinutes: 480}
	case "platform_admin":
		return types.SessionIdlePolicy{IdleTimeoutMinutes: 120}
	default:
		return types.SessionIdlePolicy{IdleTimeoutMinutes: defaultSessionIdleTimeoutMinutes}
	}
}
