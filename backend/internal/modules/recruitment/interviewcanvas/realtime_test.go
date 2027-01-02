package interviewcanvas

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
)

const testOrigin = "http://allowed.test"

// replica is one backend instance: its own hub and HTTP server, sharing Redis
// (and the session store) with the other replicas.
type replica struct {
	hub *roomHub
	srv *httptest.Server
}

func startReplicas(t *testing.T, n int) (*miniredis.Miniredis, []replica) {
	t.Helper()
	mr := miniredis.RunT(t)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	out := make([]replica, n)
	for i := range out {
		rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
		t.Cleanup(func() { _ = rdb.Close() })
		pool := &guestTokenScopePool{row: guestSessionRow{tenantID: "tenant-1", companyID: "company-1"}}
		h := NewHandler(NewRepository(pool), nil, rdb, []string{testOrigin}, recruitmentEnabled, nil)
		h.StartRealtime(ctx)
		router := chi.NewRouter()
		h.MountPublic(router)
		srv := httptest.NewServer(router)
		t.Cleanup(srv.Close)
		out[i] = replica{hub: h.hub, srv: srv}
	}
	waitFor(t, "every replica subscribed", func() bool {
		return mr.PubSubNumSub(roomEventsChannel)[roomEventsChannel] == n
	})
	return mr, out
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

type client struct {
	t    *testing.T
	conn *websocket.Conn
}

// joinRoom opens a guest socket on a replica and completes the join handshake.
func joinRoom(t *testing.T, r replica, name string) (*client, map[string]any) {
	t.Helper()
	dialer := websocket.Dialer{Subprotocols: []string{WSSubprotocol}}
	url := "ws" + strings.TrimPrefix(r.srv.URL, "http") + "/interview-canvas/guest-token-abc/ws"
	conn, _, err := dialer.Dial(url, http.Header{"Origin": []string{testOrigin}})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	c := &client{t: t, conn: conn}
	c.send(map[string]any{"type": "join", "name": name})
	return c, c.expect("room_state")
}

func (c *client) send(v any) {
	c.t.Helper()
	if err := c.conn.WriteJSON(v); err != nil {
		c.t.Fatalf("send: %v", err)
	}
}

// expect reads until a message of the given type arrives.
func (c *client) expect(msgType string) map[string]any {
	c.t.Helper()
	_ = c.conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		var msg map[string]any
		if err := c.conn.ReadJSON(&msg); err != nil {
			c.t.Fatalf("waiting for %s: %v", msgType, err)
		}
		if msg["type"] == msgType {
			return msg
		}
	}
}

func peerNames(v any) []string {
	var names []string
	for _, p := range v.([]any) {
		names = append(names, p.(map[string]any)["name"].(string))
	}
	return names
}

// A room split across two replicas behaves like one room: presence, joins,
// ops and leaves reach sockets on the other replica.
func TestRoomEventsCrossReplicas(t *testing.T) {
	_, reps := startReplicas(t, 2)

	alice, aliceState := joinRoom(t, reps[0], "Alice")
	if peers := aliceState["peers"].([]any); len(peers) != 0 {
		t.Fatalf("empty room reported peers: %v", peers)
	}
	bob, bobState := joinRoom(t, reps[1], "Bob")
	if names := peerNames(bobState["peers"]); len(names) != 1 || names[0] != "Alice" {
		t.Fatalf("replica B does not see Alice on replica A: %v", names)
	}
	joinedMsg := alice.expect("peer_joined")
	bobPeer := joinedMsg["peer"].(map[string]any)
	if bobPeer["name"] != "Bob" {
		t.Fatalf("Alice got the wrong peer_joined: %v", joinedMsg)
	}
	aliceColor := aliceState["you"].(map[string]any)["color"]
	if bobPeer["color"] == aliceColor {
		t.Fatal("peers on different replicas got the same color")
	}

	bob.send(map[string]any{"type": "op", "op": map[string]any{"kind": "upsert", "el": map[string]any{"id": "e1"}}})
	op := alice.expect("op")
	if op["from"] != bobPeer["id"] || op["op"].(map[string]any)["kind"] != "upsert" {
		t.Fatalf("op from replica B not relayed to replica A: %v", op)
	}
	alice.send(map[string]any{"type": "op", "op": map[string]any{"kind": "cursor", "x": 1}})
	if got := bob.expect("op"); got["op"].(map[string]any)["kind"] != "cursor" {
		t.Fatalf("op from replica A not relayed to replica B: %v", got)
	}

	_ = bob.conn.Close()
	left := alice.expect("peer_left")
	if left["peerId"] != bobPeer["id"] {
		t.Fatalf("peer_left for Bob not relayed: %v", left)
	}
}

// Lock state set on one replica gates guests on another, and a kick from one
// replica disconnects guests everywhere while interviewers stay.
func TestRoomStateAndKickCrossReplicas(t *testing.T) {
	_, reps := startReplicas(t, 2)
	ctx := context.Background()
	room := roomKey("tenant-1", "session-1")

	guest, _ := joinRoom(t, reps[1], "Guest")
	other, _ := joinRoom(t, reps[0], "Other guest")
	guest.expect("peer_joined") // drain Other's join

	reps[0].hub.setLocked(ctx, room, true)
	waitFor(t, "lock to reach replica B", func() bool { return reps[1].hub.isLocked(room) })
	for _, peer := range []*client{guest, other} {
		if msg := peer.expect("lock"); msg["locked"] != true {
			t.Fatalf("guest was not told to stop editing: %v", msg)
		}
	}
	guest.send(map[string]any{"type": "op", "op": map[string]any{"kind": "upsert"}})
	guest.send(map[string]any{"type": "op", "op": map[string]any{"kind": "cursor"}})
	if got := other.expect("op"); got["op"].(map[string]any)["kind"] != "cursor" {
		t.Fatalf("a locked guest's element op was relayed: %v", got)
	}
	reps[1].hub.setLocked(ctx, room, false)
	for _, peer := range []*client{guest, other} {
		if msg := peer.expect("lock"); msg["locked"] != false {
			t.Fatalf("guest was not told editing resumed: %v", msg)
		}
	}

	// Interviewer socket on replica B, registered directly.
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	joined := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		if _, _, err := reps[1].hub.join(ctx, room, newWSPeerConn(conn), PeerDTO{ID: "staff-1", Role: "interviewer"}, false, false); err != nil {
			t.Errorf("join: %v", err)
		}
		close(joined)
	}))
	defer srv.Close()
	interviewer, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer interviewer.Close()
	<-joined

	reps[0].hub.kickGuests(ctx, room)
	guest.expect("session_ended")
	_ = guest.conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		if _, _, err := guest.conn.ReadMessage(); err != nil {
			if isTimeout(err) {
				t.Fatal("guest on replica B was not disconnected")
			}
			break
		}
	}
	_ = interviewer.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	for {
		_, data, err := interviewer.ReadMessage()
		if err != nil {
			if !isTimeout(err) {
				t.Fatalf("interviewer was disconnected: %v", err)
			}
			break
		}
		if strings.Contains(string(data), "session_ended") {
			t.Fatal("interviewer was kicked")
		}
	}
}

// A replica that died without running leave stops refreshing its peers; the
// shared presence drops them.
func TestPresenceDropsPeersOfDeadReplicas(t *testing.T) {
	_, reps := startReplicas(t, 1)
	ctx := context.Background()
	hub := reps[0].hub
	room := roomKey("tenant-1", "session-9")
	now := time.Now()
	hub.now = func() time.Time { return now.Add(-2 * presenceStaleAfter) }
	if err := hub.touch(ctx, room, PeerDTO{ID: "ghost", Name: "Ghost"}); err != nil {
		t.Fatal(err)
	}
	hub.now = func() time.Time { return now }
	if err := hub.touch(ctx, room, PeerDTO{ID: "live", Name: "Live"}); err != nil {
		t.Fatal(err)
	}
	peers, err := hub.peersSnapshot(ctx, room, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(peers) != 1 || peers[0].ID != "live" {
		t.Fatalf("stale peer kept: %v", peers)
	}
	if n, _ := hub.rdb.HLen(ctx, roomPresenceKey(room)).Result(); n != 1 {
		t.Fatalf("stale presence entry not removed: %d entries", n)
	}
}

// When the last peer leaves, the room's state is dropped so the next join
// seeds lock/ended from the session row again.
func TestEmptyRoomStateResetsFromSession(t *testing.T) {
	mr, reps := startReplicas(t, 1)
	room := roomKey("tenant-1", "session-1")
	c, state := joinRoom(t, reps[0], "Solo")
	if state["locked"] != false {
		t.Fatalf("room not seeded from the session row: %v", state)
	}
	reps[0].hub.setLocked(context.Background(), room, true)
	_ = c.conn.Close()
	waitFor(t, "room state removal", func() bool { return !mr.Exists(roomStateKey(room)) })
	_, again := joinRoom(t, reps[0], "Solo again")
	if again["locked"] != false {
		t.Fatalf("stale lock survived an empty room: %v", again)
	}
}

// Without Redis a replica cannot share a room, so it refuses to open one.
func TestLiveRoomRequiresRedis(t *testing.T) {
	pool := &guestTokenScopePool{row: guestSessionRow{tenantID: "tenant-1", companyID: "company-1"}}
	h := NewHandler(NewRepository(pool), nil, nil, []string{testOrigin}, recruitmentEnabled, nil)
	h.StartRealtime(context.Background())
	router := chi.NewRouter()
	h.MountPublic(router)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/interview-canvas/guest-token-abc/ws", nil))
	if resp.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 without Redis, got %d", resp.Code)
	}
}

// staffJWT accepts any JWT-shaped token as the given staff member.
type staffJWT struct{ caller *claims.Claims }

func (staffJWT) GenerateTokenWithTTL(string, string, string, string, time.Duration) (string, error) {
	return "", nil
}
func (staffJWT) GenerateTokenFromClaims(*claims.Claims) (string, error) { return "", nil }
func (staffJWT) GenerateTokenFromClaimsWithTTL(*claims.Claims, time.Duration) (string, error) {
	return "", nil
}

func (staffJWT) RevokeUserTokens(context.Context, string) error { return nil }

func (j staffJWT) ValidateToken(context.Context, string) (*claims.Claims, error) {
	return j.caller, nil
}

// Room state is written only by the REST endpoints (session row first): an
// interviewer's relayed "lock" op updates peers' UI but not the server's
// gating, and an "ended" op is dropped. A peer leaving while another stays
// keeps the room state.
func TestInterviewerOpsDoNotChangeRoomState(t *testing.T) {
	mr := miniredis.RunT(t)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	pool := &guestTokenScopePool{row: guestSessionRow{tenantID: "tenant-1", companyID: "company-1"}}
	staff := &claims.Claims{UserID: "staff", TenantID: "tenant-1", CompanyID: "company-1", Role: "tenant_admin"}
	allow := interviewAuthorization{check: func(context.Context, string, string) error { return nil }}
	h := NewHandler(NewRepository(pool), staffJWT{caller: staff}, rdb, []string{testOrigin}, recruitmentEnabled, allow)
	h.StartRealtime(ctx)
	router := chi.NewRouter()
	h.MountPublic(router)
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	rep := replica{hub: h.hub, srv: srv}
	waitFor(t, "subscription", func() bool { return mr.PubSubNumSub(roomEventsChannel)[roomEventsChannel] == 1 })
	room := roomKey("tenant-1", "session-1")

	guest, _ := joinRoom(t, rep, "Guest")
	dialer := websocket.Dialer{Subprotocols: []string{WSSubprotocol, "aaaaaaaa.bbbbbbbb.cccccccc"}}
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/interview-canvas/guest-token-abc/ws"
	conn, _, err := dialer.Dial(url, http.Header{"Origin": []string{testOrigin}})
	if err != nil {
		t.Fatalf("interviewer dial: %v", err)
	}
	interviewer := &client{t: t, conn: conn}
	interviewer.send(map[string]any{"type": "join"})
	if you := interviewer.expect("room_state")["you"].(map[string]any); you["role"] != "interviewer" {
		t.Fatalf("interviewer joined as %v", you["role"])
	}
	guest.expect("peer_joined")

	interviewer.send(map[string]any{"type": "op", "op": map[string]any{"kind": "ended"}})
	interviewer.send(map[string]any{"type": "op", "op": map[string]any{"kind": "lock", "locked": true}})
	if got := guest.expect("op"); got["op"].(map[string]any)["kind"] != "lock" {
		t.Fatalf("an ended op was relayed, or the lock op was not: %v", got)
	}
	if h.hub.isLocked(room) || h.hub.isEnded(room) {
		t.Fatal("a WS op changed the room state; only the REST endpoints may")
	}
	guest.send(map[string]any{"type": "op", "op": map[string]any{"kind": "upsert"}})
	if got := interviewer.expect("op"); got["op"].(map[string]any)["kind"] != "upsert" {
		t.Fatalf("guest element op dropped without a persisted lock: %v", got)
	}

	_ = conn.Close()
	guest.expect("peer_left")
	if !mr.Exists(roomStateKey(room)) || !mr.Exists(roomPresenceKey(room)) {
		t.Fatal("room state dropped while a peer is still in the room")
	}
}

type interviewUserStatusChecker struct {
	active atomic.Bool
}

func (c *interviewUserStatusChecker) IsUserActive(context.Context, string, string) (bool, error) {
	return c.active.Load(), nil
}

func TestInterviewerWS_EnforcesUserActiveAndTokenExpiry(t *testing.T) {
	savedChecker := platformauth.GetUserStatusChecker()
	t.Cleanup(func() {
		platformauth.SetUserStatusChecker(savedChecker)
	})

	checker := &interviewUserStatusChecker{}
	checker.active.Store(false)
	platformauth.SetUserStatusChecker(checker)

	mr := miniredis.RunT(t)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	pool := &guestTokenScopePool{row: guestSessionRow{tenantID: "tenant-1", companyID: "company-1"}}
	allow := interviewAuthorization{check: func(context.Context, string, string) error { return nil }}

	// 1. Inactive account is rejected at handshake (HTTP 401).
	staffActive := &claims.Claims{UserID: "staff-1", TenantID: "tenant-1", CompanyID: "company-1", Role: "tenant_admin"}
	h := NewHandler(NewRepository(pool), staffJWT{caller: staffActive}, rdb, []string{testOrigin}, recruitmentEnabled, allow)
	h.statusCheckInterval = 15 * time.Millisecond
	h.StartRealtime(ctx)
	router := chi.NewRouter()
	h.MountPublic(router)
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	waitFor(t, "subscription", func() bool { return mr.PubSubNumSub(roomEventsChannel)[roomEventsChannel] == 1 })

	dialer := websocket.Dialer{Subprotocols: []string{WSSubprotocol, "aaaaaaaa.bbbbbbbb.cccccccc"}}
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/interview-canvas/guest-token-abc/ws"
	_, resp, err := dialer.Dial(wsURL, http.Header{"Origin": []string{testOrigin}})
	if err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("inactive account handshake: err=%v resp=%v, want 401", err, resp)
	}

	// 2. Expired token is rejected at handshake (HTTP 401).
	checker.active.Store(true)
	staffExpired := &claims.Claims{
		UserID: "staff-1", TenantID: "tenant-1", CompanyID: "company-1", Role: "tenant_admin",
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: &jwt.NumericDate{Time: time.Now().Add(-time.Minute)}},
	}
	hExp := NewHandler(NewRepository(pool), staffJWT{caller: staffExpired}, rdb, []string{testOrigin}, recruitmentEnabled, allow)
	hExp.StartRealtime(ctx)
	rExp := chi.NewRouter()
	hExp.MountPublic(rExp)
	srvExp := httptest.NewServer(rExp)
	t.Cleanup(srvExp.Close)
	_, resp, err = dialer.Dial("ws"+strings.TrimPrefix(srvExp.URL, "http")+"/interview-canvas/guest-token-abc/ws", http.Header{"Origin": []string{testOrigin}})
	if err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expired token handshake: err=%v resp=%v, want 401", err, resp)
	}

	// 3. Active user deactivated mid-session is disconnected by periodic re-check.
	conn, _, err := dialer.Dial(wsURL, http.Header{"Origin": []string{testOrigin}})
	if err != nil {
		t.Fatalf("active interviewer dial: %v", err)
	}
	defer conn.Close()
	ic := &client{t: t, conn: conn}
	ic.send(map[string]any{"type": "join"})
	ic.expect("room_state")

	checker.active.Store(false)
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			if isTimeout(err) {
				t.Fatal("deactivated interviewer was not disconnected")
			}
			break
		}
	}

	// 4. Short-lived token closes connection upon expiry.
	checker.active.Store(true)
	staffShort := &claims.Claims{
		UserID: "staff-2", TenantID: "tenant-1", CompanyID: "company-1", Role: "tenant_admin",
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: &jwt.NumericDate{Time: time.Now().Add(120 * time.Millisecond)}},
	}
	hShort := NewHandler(NewRepository(pool), staffJWT{caller: staffShort}, rdb, []string{testOrigin}, recruitmentEnabled, allow)
	hShort.statusCheckInterval = 15 * time.Millisecond
	hShort.StartRealtime(ctx)
	rShort := chi.NewRouter()
	hShort.MountPublic(rShort)
	srvShort := httptest.NewServer(rShort)
	t.Cleanup(srvShort.Close)
	conn2, _, err := dialer.Dial("ws"+strings.TrimPrefix(srvShort.URL, "http")+"/interview-canvas/guest-token-abc/ws", http.Header{"Origin": []string{testOrigin}})
	if err != nil {
		t.Fatalf("short-lived interviewer dial: %v", err)
	}
	defer conn2.Close()
	_ = conn2.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := conn2.ReadMessage(); err == nil || isTimeout(err) {
		t.Fatalf("interviewer connection stayed open past token expiry: err=%v", err)
	}
}

func TestWSPeerConn_ConcurrentWritesRaceFree(t *testing.T) {
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		pc := newWSPeerConn(conn)
		defer pc.close()
		var wg sync.WaitGroup
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				for j := 0; j < 10; j++ {
					_ = pc.writeJSON(map[string]any{"worker": idx, "seq": j})
					_ = pc.writePing()
				}
			}(i)
		}
		wg.Wait()
		close(done)
	}))
	defer srv.Close()

	c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	go func() {
		for {
			if _, _, err := c.ReadMessage(); err != nil {
				return
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for concurrent writes")
	}
}
