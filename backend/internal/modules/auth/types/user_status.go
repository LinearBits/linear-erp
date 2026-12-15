package types

import "github.com/LinearBits/linear-erp/internal/platform/identity"

// StatusBlocksAuthentication reports whether a user in this status may not
// obtain new tokens (refresh, PIN/badge, MFA enrollment) at all: any status
// the shared account rule (identity.AccountStatusUsable) refuses.
func StatusBlocksAuthentication(status string) bool {
	return !identity.AccountStatusUsable(status)
}

// StatusRevokesSessions reports whether moving a user to this status must
// revoke their outstanding sessions: the same statuses that block signing in.
func StatusRevokesSessions(status string) bool {
	return StatusBlocksAuthentication(status)
}
