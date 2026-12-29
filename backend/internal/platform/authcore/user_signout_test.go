package authcore

import (
	"testing"
	"time"
)

// Signing a user out drops their cached status and live connections here and
// tells the other replicas to do the same.
func TestSignOutUserEverywhere(t *testing.T) {
	now := time.Now()
	userStatusDecisionCache.Set(now, "t1/u1", userStatus{active: true})
	userStatusDecisionCache.Set(now, "t1/u2", userStatus{active: true})
	t.Cleanup(func() { userStatusDecisionCache.RemoveWhere(func(string) bool { return true }) })

	var disconnected, broadcast []string
	SetWSDisconnectUser(func(userID string) { disconnected = append(disconnected, userID) })
	SetUserSignOutBroadcaster(func(userID string) { broadcast = append(broadcast, userID) })
	t.Cleanup(func() {
		SetWSDisconnectUser(nil)
		SetUserSignOutBroadcaster(nil)
	})

	SignOutUserEverywhere("u1")

	if _, ok := userStatusDecisionCache.Get(now, "t1/u1"); ok {
		t.Fatal("the signed-out user's status is still cached")
	}
	if _, ok := userStatusDecisionCache.Get(now, "t1/u2"); !ok {
		t.Fatal("another user's status was dropped")
	}
	if len(disconnected) != 1 || disconnected[0] != "u1" {
		t.Fatalf("disconnected = %v, want [u1]", disconnected)
	}
	if len(broadcast) != 1 || broadcast[0] != "u1" {
		t.Fatalf("broadcast = %v, want [u1]", broadcast)
	}

	// A replica that receives the broadcast acts locally and does not echo it.
	SignOutUserLocally("u2")
	if len(broadcast) != 1 {
		t.Fatalf("a local sign-out was broadcast again: %v", broadcast)
	}
	SignOutUserEverywhere(" ")
	if len(broadcast) != 1 || len(disconnected) != 2 {
		t.Fatalf("an empty user id was signed out: %v %v", broadcast, disconnected)
	}
}
