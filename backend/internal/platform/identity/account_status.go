package identity

import "strings"

// AccountStatusUsable reports whether a users.status value lets the account
// sign in and act: "active", or unset. Every other status (suspended,
// inactive, terminated, locked, pending, invited, a value nobody knows...)
// refuses it, so a status added later is closed until it is listed here.
func AccountStatusUsable(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "", "active":
		return true
	}
	return false
}

// AccountUsable is the one rule every sign-in and every authenticated request
// applies to a user account: password, single sign-on and LinearBits sign-in,
// token refresh, the per-request check, POS PIN and badge sign-in, manager
// approvals and API keys. The account is not switched off (users.is_active,
// unset counts as on) and its status is usable (AccountStatusUsable).
func AccountUsable(isActive *bool, status string) bool {
	return (isActive == nil || *isActive) && AccountStatusUsable(status)
}

// UsableAccountSQL is AccountUsable as a SQL condition on the users row
// aliased alias. It does not check deleted_at.
func UsableAccountSQL(alias string) string {
	return "COALESCE(" + alias + ".is_active, TRUE) AND LOWER(BTRIM(COALESCE(" + alias + ".status, ''))) IN ('', 'active')"
}
