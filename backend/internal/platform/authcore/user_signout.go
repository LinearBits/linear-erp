package authcore

import (
	"strings"
	"sync/atomic"
)

// userSignOutBroadcast carries SignOutUserEverywhere to the other replicas;
// unset (no Redis) keeps it on this process.
var userSignOutBroadcast atomic.Pointer[func(userID string)]

// SetUserSignOutBroadcaster registers how SignOutUserEverywhere reaches the
// other replicas; nil clears it.
func SetUserSignOutBroadcaster(fn func(userID string)) {
	if fn == nil {
		userSignOutBroadcast.Store(nil)
		return
	}
	userSignOutBroadcast.Store(&fn)
}

// SignOutUserLocally drops this process's cached active/inactive decisions for
// userID and closes the user's live connections here.
func SignOutUserLocally(userID string) {
	if strings.TrimSpace(userID) == "" {
		return
	}
	ForgetUserStatus(userID)
	DisconnectUserWS(userID)
}

// SignOutUserEverywhere signs userID out on every replica once their access
// changed (an account closed, a company left): the cached "active" answer is
// dropped and live connections close, so neither lasts up to the status
// cache's TTL on another replica. Call it after the change commits.
func SignOutUserEverywhere(userID string) {
	if strings.TrimSpace(userID) == "" {
		return
	}
	SignOutUserLocally(userID)
	if fn := userSignOutBroadcast.Load(); fn != nil {
		(*fn)(userID)
	}
}
