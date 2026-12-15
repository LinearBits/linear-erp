package plugincaps

import "strings"

// posHoldTabSeparator joins a POS session and a cart tab in a stock hold's
// reservation reference.
const posHoldTabSeparator = "#"

// POSHoldReference is the reservation reference of the stock holds a POS cart
// tab places: the session, qualified by the tab when there is one, so two
// tabs of a session holding the same product keep separate holds.
func POSHoldReference(sessionID, cartTabID string) string {
	sessionID, cartTabID = strings.TrimSpace(sessionID), strings.TrimSpace(cartTabID)
	if sessionID == "" || cartTabID == "" {
		return sessionID
	}
	return sessionID + posHoldTabSeparator + cartTabID
}

// POSHoldSession is the session part of a reservation reference (the whole
// reference when it names no tab).
func POSHoldSession(reference string) string {
	session, _, _ := strings.Cut(reference, posHoldTabSeparator)
	return session
}
