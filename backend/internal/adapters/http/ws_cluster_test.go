package http

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRemotePresence(t *testing.T) {
	hub := NewWSHub()
	now := time.Now()
	shop := presenceScope{tenantID: "t-1", companyID: "c-1"}
	say := func(peer, tenantID, companyID, userID, page string, gone bool, at time.Time) []presenceScope {
		return hub.remote.apply(peer, []presenceMessage{{
			TenantID: tenantID, CompanyID: companyID, Gone: gone,
			User: UserPresence{UserID: userID, CurrentPage: page, LastSeenAt: at},
		}}, at)
	}
	online := func(tenantID, companyID string) map[string]string {
		out := map[string]string{}
		for _, u := range hub.tenantPresenceSnapshot(tenantID, companyID) {
			require.NotContains(t, out, u.UserID, "each person is listed once")
			out[u.UserID] = u.CurrentPage
		}
		return out
	}

	require.Equal(t, []presenceScope{shop}, say("b", "t-1", "c-1", "bilal", "/sales", false, now))
	require.Empty(t, say("b", "t-1", "c-1", "bilal", "/sales", false, now), "saying it again changes nothing")
	require.Empty(t, say("b", "", "c-1", "bilal", "/sales", false, now), "nobody without a workspace")
	require.Equal(t, map[string]string{"bilal": "/sales"}, online("t-1", "c-1"))
	require.Empty(t, online("t-1", "c-2"), "another company")
	require.Empty(t, online("t-2", "c-1"), "another workspace")

	// The same person on a third server and on this one is one person.
	say("c", "t-1", "c-1", "bilal", "/stock", false, now.Add(time.Second))
	require.Equal(t, map[string]string{"bilal": "/stock"}, online("t-1", "c-1"))
	hub.TrackUser("t-1", "c-1", "bilal", UserPresence{CurrentPage: "/till"})
	require.Equal(t, map[string]string{"bilal": "/till"}, online("t-1", "c-1"))
	hub.RemoveUser("t-1", "c-1", "bilal")
	require.Equal(t, map[string]string{"bilal": "/stock"}, online("t-1", "c-1"), "still there on another server")

	require.Equal(t, []presenceScope{shop}, say("c", "t-1", "c-1", "bilal", "", true, now))
	require.Equal(t, map[string]string{"bilal": "/sales"}, online("t-1", "c-1"))

	// A server that stopped without a word is forgotten.
	old := hub.remote.drop(func(_ remoteUser, e remoteEntry) bool {
		return now.Add(presenceForgotten+time.Second).Sub(e.seen) > presenceForgotten
	})
	require.Equal(t, []presenceScope{shop}, old)
	require.Empty(t, online("t-1", "c-1"))
	require.Empty(t, hub.remote.byScope)
}
