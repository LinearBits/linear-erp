package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Document ids come from the client: two tenants or two companies within a
// tenant that use the same id must not see each other's viewers.
func TestWSHub_DocPresenceIsPerTenantAndCompany(t *testing.T) {
	hub := NewWSHub()
	hub.JoinDoc("tenant-a", "company-1", "doc-1", PresencePeer{UserID: "ann", Name: "Ann"})
	hub.JoinDoc("tenant-a", "company-2", "doc-1", PresencePeer{UserID: "cora", Name: "Cora"})
	hub.JoinDoc("tenant-b", "company-1", "doc-1", PresencePeer{UserID: "bob", Name: "Bob"})

	a1 := hub.docPeersSnapshot("tenant-a", "company-1", "doc-1")
	if len(a1) != 1 || a1[0].UserID != "ann" {
		t.Fatalf("tenant-a/company-1 viewers of doc-1 = %+v", a1)
	}
	a2 := hub.docPeersSnapshot("tenant-a", "company-2", "doc-1")
	if len(a2) != 1 || a2[0].UserID != "cora" {
		t.Fatalf("tenant-a/company-2 viewers of doc-1 = %+v", a2)
	}
	hub.LeaveDoc("tenant-a", "company-2", "doc-1", "ann") // another company cannot remove her
	hub.LeaveDoc("tenant-b", "company-1", "doc-1", "ann") // another tenant cannot remove her
	if got := hub.docPeersSnapshot("tenant-a", "company-1", "doc-1"); len(got) != 1 {
		t.Fatalf("tenant-a/company-1 viewers after foreign leave = %+v", got)
	}
	hub.LeaveDoc("tenant-a", "company-1", "doc-1", "ann")
	if got := hub.docPeersSnapshot("tenant-a", "company-1", "doc-1"); len(got) != 0 {
		t.Fatalf("tenant-a/company-1 viewers after leaving = %+v", got)
	}
	if b := hub.docPeersSnapshot("tenant-b", "company-1", "doc-1"); len(b) != 1 || b[0].UserID != "bob" {
		t.Fatalf("tenant-b/company-1 viewers of doc-1 = %+v", b)
	}
}

// A tab that closes (or a connection that drops) never sends doc_leave. The
// viewer used to stay listed on the document until the server restarted.
func TestWebSocket_DroppedConnectionLeavesItsDocuments(t *testing.T) {
	hub := NewWSHub()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go hub.Run(ctx)

	ws := HandleWebSocket(hub, nil, nil, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqCtx := tenant.WithScope(r.Context(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "admin"})
		reqCtx = platformhttp.WithClaimsForTest(reqCtx, &platformauth.Claims{UserID: "u1", TenantID: "t1", Role: "admin"})
		ws(w, r.WithContext(reqCtx))
	}))
	defer srv.Close()

	conn, resp, err := websocket.DefaultDialer.Dial(
		"ws"+strings.TrimPrefix(srv.URL, "http"), http.Header{"Origin": []string{srv.URL}},
	)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.NoError(t, conn.WriteJSON(map[string]any{
		"type": "doc_join", "data": map[string]any{"doc_id": "doc-1", "name": "Ann"},
	}))
	require.Eventually(t, func() bool { return len(hub.docPeersSnapshot("t1", "", "doc-1")) == 1 },
		2*time.Second, 10*time.Millisecond, "doc_join was not recorded")

	require.NoError(t, conn.Close())
	require.Eventually(t, func() bool { return len(hub.docPeersSnapshot("t1", "", "doc-1")) == 0 },
		2*time.Second, 10*time.Millisecond, "the dropped connection is still listed as a viewer")
}

func TestWSHub_PresenceIsolatedAcrossCompanies(t *testing.T) {
	hub := NewWSHub()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go hub.Run(ctx)

	c1 := &WSClient{hub: hub, tenantID: "t1", companyID: "c1", userID: "u1", send: make(chan []byte, 32), done: make(chan struct{})}
	c2 := &WSClient{hub: hub, tenantID: "t1", companyID: "c2", userID: "u2", send: make(chan []byte, 32), done: make(chan struct{})}
	hub.register <- c1
	hub.register <- c2
	waitWSHubReady(t, hub, c1)
	waitWSHubReady(t, hub, c2)
	// Drain any probe messages.
	for len(c1.send) > 0 {
		<-c1.send
	}
	for len(c2.send) > 0 {
		<-c2.send
	}

	hub.TrackUser("t1", "c1", "u1", UserPresence{Name: "Alice", CurrentPage: "/finance/payroll"})
	hub.JoinDoc("t1", "c1", "secret-doc", PresencePeer{UserID: "u1", Name: "Alice"})

	require.Len(t, hub.tenantPresenceSnapshot("t1", "c1"), 1)
	require.Empty(t, hub.tenantPresenceSnapshot("t1", "c2"))

	// Company c1 client receives both presence_sync and doc_presence.
	require.Eventually(t, func() bool { return len(c1.send) >= 2 }, time.Second, 5*time.Millisecond)
	// Company c2 client must NOT receive any presence or doc_presence frames from c1.
	select {
	case msg := <-c2.send:
		t.Fatalf("company c2 leaked message from company c1: %s", string(msg))
	default:
	}

	// SendPresenceSyncToClient for c2 must report zero users.
	hub.SendPresenceSyncToClient(c2)
	select {
	case raw := <-c2.send:
		require.NotContains(t, string(raw), "Alice")
		require.NotContains(t, string(raw), "/finance/payroll")
	case <-time.After(time.Second):
		t.Fatal("expected presence_sync unicast to c2")
	}

	hub.unregister <- c1
	hub.unregister <- c2
}

func TestWebSocket_DocJoinBoundsAndPingAfterCloseNoPanic(t *testing.T) {
	hub := NewWSHub()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go hub.Run(ctx)

	ws := HandleWebSocket(hub, nil, nil, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqCtx := tenant.WithScope(r.Context(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "admin"})
		reqCtx = platformhttp.WithClaimsForTest(reqCtx, &platformauth.Claims{UserID: "u1", TenantID: "t1", Role: "admin"})
		ws(w, r.WithContext(reqCtx))
	}))
	defer srv.Close()

	conn, resp, err := websocket.DefaultDialer.Dial(
		"ws"+strings.TrimPrefix(srv.URL, "http"), http.Header{"Origin": []string{srv.URL}},
	)
	require.NoError(t, err)
	_ = resp.Body.Close()

	// Oversized doc_id (>128 bytes) must be ignored.
	oversizedID := strings.Repeat("x", maxDocIDLength+1)
	require.NoError(t, conn.WriteJSON(map[string]any{
		"type": "doc_join", "data": map[string]any{"doc_id": oversizedID},
	}))

	// Join maxJoinedDocsPerClient + 4 unique documents; only the first maxJoinedDocsPerClient are accepted.
	for i := 0; i < maxJoinedDocsPerClient+4; i++ {
		require.NoError(t, conn.WriteJSON(map[string]any{
			"type": "doc_join", "data": map[string]any{"doc_id": "doc-" + string(rune('a'+i))},
		}))
	}
	require.Eventually(t, func() bool {
		return len(hub.docPeersSnapshot("t1", "", "doc-"+string(rune('a'+maxJoinedDocsPerClient-1)))) == 1
	}, 2*time.Second, 10*time.Millisecond)
	require.Empty(t, hub.docPeersSnapshot("t1", "", oversizedID))
	require.Empty(t, hub.docPeersSnapshot("t1", "", "doc-"+string(rune('a'+maxJoinedDocsPerClient))))

	// Concurrent ping while hub closes the client's send channel must never panic.
	for i := 0; i < 5; i++ {
		_ = conn.WriteJSON(map[string]any{"type": "ping"})
	}
	cancel()
	_ = conn.Close()
}
