package types

import "strings"

// StatusBlocksAuthentication reports whether a user in this status may not
// obtain new tokens (refresh, PIN/badge, MFA enrollment) at all.
func StatusBlocksAuthentication(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "banned", "locked", "disabled":
		return true
	}
	return StatusRevokesSessions(status)
}

// StatusRevokesSessions reports whether moving a user to this status must
// revoke their outstanding sessions.
func StatusRevokesSessions(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "inactive", "deleted", "suspended", "terminated", "deactivated":
		return true
	default:
		return false
	}
}
