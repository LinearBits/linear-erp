package core

// End-to-end tests of the workflow WebSocket: a real server, real client
// connections, and the messages a browser would receive.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	authclaims "github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const wsTestOrigin = "https://app.example.com"

// wsTestSvc serves one workflow per id and counts the writes a socket must
// never perform.
type wsTestSvc struct {
	stubWorkflowCoreSvc
	workflows map[string]*wftypes.Workflow
	updates   atomic.Int32
	runs      atomic.Int32
}

func (s *wsTestSvc) GetWorkflow(_ context.Context, id string) (*wftypes.Workflow, error) {
	wf, ok := s.workflows[id]
	if !ok {
		return nil, apperr.NotFoundMsg("workflow record not found")
	}
	return wf, nil
}

func (s *wsTestSvc) UpdateWorkflow(context.Context, string, wftypes.UpdateWorkflowRequest) (*wftypes.Workflow, error) {
	s.updates.Add(1)
	return nil, nil
}

// Every way the service starts a run counts as one.

func (s *wsTestSvc) ExecuteTestAsync(context.Context, string, map[string]any) (*wftypes.WorkflowExecution, error) {
	return s.ran()
}

func (s *wsTestSvc) ExecuteAsync(context.Context, string, map[string]any) (*wftypes.WorkflowExecution, error) {
	return s.ran()
}

func (s *wsTestSvc) ExecuteTrigger(context.Context, string, nodes.Env) (*wftypes.WorkflowExecution, error) {
	return s.ran()
}

func (s *wsTestSvc) ExecuteTriggerAsync(context.Context, string, nodes.Env) (*wftypes.WorkflowExecution, error) {
	return s.ran()
}

func (s *wsTestSvc) ran() (*wftypes.WorkflowExecution, error) {
	s.runs.Add(1)
	return &wftypes.WorkflowExecution{ID: "exec-ws", Status: wftypes.StatusCompleted}, nil
}

// wsTestJWT maps the token a test client presents to its claims.
type wsTestJWT map[string]*authclaims.Claims

func (j wsTestJWT) ValidateToken(_ context.Context, token string) (*authclaims.Claims, error) {
	claims, ok := j[token]
	if !ok {
		return nil, errors.New("unknown token")
	}
	return claims, nil
}

// wsToken is shaped like a JWT so the handshake picks it out of the subprotocols.
func wsToken(user string) string {
	return "aaaaaaaa.token-for-" + user + ".cccccccc"
}

type wsTestServer struct {
	t   *testing.T
	url string
	svc *wsTestSvc
	h   *HTTP
}

// newWSTestServer serves workflow wfID of tenant t1 / company c1 to alice,
// bob and carol (members of c1), to dave (another company) and to viewer, who
// may view but not edit.
func newWSTestServer(t *testing.T, wfID string) *wsTestServer {
	t.Helper()
	svc := &wsTestSvc{workflows: map[string]*wftypes.Workflow{
		wfID: {ID: wfID, Name: "Order approval", CompanyID: "c1", UpdatedAt: time.Unix(1700000000, 0)},
	}}
	jwt := wsTestJWT{}
	for _, user := range []string{"alice", "bob", "carol", "viewer"} {
		jwt[wsToken(user)] = &authclaims.Claims{UserID: user, Email: user + "@example.com", TenantID: "t1", CompanyID: "c1", Role: "editor"}
	}
	jwt[wsToken("dave")] = &authclaims.Claims{UserID: "dave", Email: "dave@example.com", TenantID: "t1", CompanyID: "c2", Role: "editor"}

	h := &HTTP{deps: HTTPDeps{
		Svc:                svc,
		JWT:                jwt,
		CORSOrigins:        []string{wsTestOrigin},
		CheckPluginEnabled: func(context.Context) error { return nil },
		CheckViewByCtx:     func(context.Context) error { return nil },
		CheckEditByCtx: func(ctx context.Context) error {
			if tenant.FromContext(ctx).UserID == "viewer" {
				return apperr.Forbidden("edit access required")
			}
			return nil
		},
	}}
	r := chi.NewRouter()
	r.Get("/tenants/{tenantId}/ws/{workflowId}", h.ServeWS)
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return &wsTestServer{t: t, url: "ws" + strings.TrimPrefix(srv.URL, "http") + "/tenants/t1/ws/" + wfID, svc: svc, h: h}
}

func (s *wsTestServer) dialFrom(user, origin string) (*websocket.Conn, *http.Response, error) {
	dialer := websocket.Dialer{Subprotocols: []string{wsSubprotocol, wsToken(user)}, HandshakeTimeout: 5 * time.Second}
	return dialer.Dial(s.url, http.Header{"Origin": []string{origin}})
}

// connect opens a session and consumes its init message.
func (s *wsTestServer) connect(user string) *websocket.Conn {
	s.t.Helper()
	conn, _, err := s.dialFrom(user, wsTestOrigin)
	if err != nil {
		s.t.Fatalf("%s could not connect: %v", user, err)
	}
	s.t.Cleanup(func() { conn.Close() })
	if msg := readWS(s.t, conn); msg["type"] != "init" {
		s.t.Fatalf("%s: first message = %v, want init", user, msg)
	}
	return conn
}

func readWS(t *testing.T, conn *websocket.Conn) map[string]any {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var msg map[string]any
	if err := conn.ReadJSON(&msg); err != nil {
		t.Fatalf("no message arrived: %v", err)
	}
	return msg
}

// awaitWS reads until a message of the wanted type arrives.
func awaitWS(t *testing.T, conn *websocket.Conn, wantType string) map[string]any {
	t.Helper()
	for i := 0; i < 20; i++ {
		if msg := readWS(t, conn); msg["type"] == wantType {
			return msg
		}
	}
	t.Fatalf("no %s message arrived", wantType)
	return nil
}

func expectNoWS(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(150 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	var msg map[string]any
	if err := conn.ReadJSON(&msg); err == nil {
		t.Fatalf("unexpected message %v", msg)
	}
}

func peerUserIDs(msg map[string]any) []string {
	var ids []string
	for _, p := range msg["peers"].([]any) {
		ids = append(ids, p.(map[string]any)["userId"].(string))
	}
	return ids
}

// A session used to enter its room only when it sent a presence or node_lock
// message, which the studio never does, so nothing but init ever arrived.
func TestServeWS_SilentSessionReceivesPresenceAndExecutionUpdates(t *testing.T) {
	srv := newWSTestServer(t, "wf-ws-silent")
	alice := srv.connect("alice")

	roster := awaitWS(t, alice, "presence")
	if ids := peerUserIDs(roster); len(ids) != 1 || ids[0] != "alice" {
		t.Fatalf("roster = %v, want [alice]", ids)
	}

	BroadcastExecutionUpdate("t1", ExecutionUpdate{
		ExecutionID: "exec-1", WorkflowID: "wf-ws-silent", Status: wftypes.StatusExecuting,
		NodeExecutions: []wftypes.NodeExecution{{NodeID: "n1", Status: wftypes.StatusCompleted}},
	})
	update := awaitWS(t, alice, "execution_update")
	if update["executionId"] != "exec-1" || update["workflowId"] != "wf-ws-silent" || update["status"] != wftypes.StatusExecuting {
		t.Fatalf("execution_update = %v", update)
	}
	nodes := update["nodeExecutions"].([]any)
	if len(nodes) != 1 || nodes[0].(map[string]any)["nodeId"] != "n1" {
		t.Fatalf("nodeExecutions = %v", nodes)
	}
}

func TestServeWS_PresenceFollowsJoinsAndLeaves(t *testing.T) {
	srv := newWSTestServer(t, "wf-ws-presence")
	alice := srv.connect("alice")
	awaitWS(t, alice, "presence")

	bob := srv.connect("bob")
	if ids := peerUserIDs(awaitWS(t, alice, "presence")); len(ids) != 2 || ids[0] != "alice" || ids[1] != "bob" {
		t.Fatalf("alice sees %v, want [alice bob]", ids)
	}
	if ids := peerUserIDs(awaitWS(t, bob, "presence")); len(ids) != 2 {
		t.Fatalf("bob sees %v, want both users", ids)
	}

	bob.Close()
	if left := awaitWS(t, alice, "presence_leave"); left["userId"] != "bob" {
		t.Fatalf("presence_leave = %v, want bob", left)
	}
}

func TestServeWS_CursorIsRelayedWithTheSenderIdentity(t *testing.T) {
	srv := newWSTestServer(t, "wf-ws-cursor")
	alice := srv.connect("alice")
	bob := srv.connect("bob")
	awaitWS(t, bob, "presence")

	// A client cannot pose as someone else: identity fields in the message are ignored.
	if err := alice.WriteJSON(map[string]any{"type": "presence", "presence": map[string]any{
		"x": 120.5, "y": 80, "ts": 1700000000000, "name": "mallory", "sessionId": "forged",
	}}); err != nil {
		t.Fatal(err)
	}
	for {
		msg := awaitWS(t, bob, "presence")
		peers := msg["peers"].([]any)
		peer := peers[0].(map[string]any)
		if len(peers) != 1 || peer["x"] == nil {
			continue // a roster, not the cursor
		}
		if peer["userId"] != "alice" || peer["name"] != "alice@example.com" || peer["x"] != 120.5 || peer["y"] != float64(80) {
			t.Fatalf("cursor = %v", peer)
		}
		return
	}
}

// A cursor at the canvas origin is a position like any other: x, y and ts are
// sent as zeros. They used to be dropped from the message, which made the
// cursor look like a roster entry without a position. A roster entry carries
// no position at all.
func TestServeWS_CursorAtTheOriginKeepsItsCoordinates(t *testing.T) {
	srv := newWSTestServer(t, "wf-ws-cursor-origin")
	alice := srv.connect("alice")
	bob := srv.connect("bob")

	roster := awaitWS(t, bob, "presence")["peers"].([]any)
	if len(roster) != 2 {
		t.Fatalf("roster = %v, want alice and bob", roster)
	}
	for _, entry := range roster {
		for _, field := range []string{"x", "y", "ts"} {
			if _, present := entry.(map[string]any)[field]; present {
				t.Fatalf("roster entry %v carries %q", entry, field)
			}
		}
	}

	if err := alice.WriteJSON(map[string]any{"type": "presence", "presence": map[string]any{"x": 0, "y": 0, "ts": 0}}); err != nil {
		t.Fatal(err)
	}
	peers := awaitWS(t, bob, "presence")["peers"].([]any)
	if len(peers) != 1 {
		t.Fatalf("peers = %v, want alice's cursor", peers)
	}
	cursor := peers[0].(map[string]any)
	for _, field := range []string{"x", "y", "ts"} {
		if value, present := cursor[field]; !present || value != float64(0) {
			t.Fatalf("cursor = %v, want %q sent as 0", cursor, field)
		}
	}
	if cursor["userId"] != "alice" {
		t.Fatalf("cursor = %v, want alice's", cursor)
	}
}

// The socket used to save a client's whole state without a version (and with
// its stale "enabled" flag) and to start production runs inside the read loop.
// Saving and running belong to the versioned REST API.
func TestServeWS_DoesNotSaveOrRunOverTheSocket(t *testing.T) {
	srv := newWSTestServer(t, "wf-ws-readonly")
	alice := srv.connect("alice")

	for _, msg := range []map[string]any{
		{"type": "update", "state": map[string]any{"name": "overwritten", "enabled": true, "nodes": []any{}, "edges": []any{}}},
		{"type": "execute"},
	} {
		if err := alice.WriteJSON(msg); err != nil {
			t.Fatal(err)
		}
		if reply := awaitWS(t, alice, "error"); reply["code"] != "unsupported_message" {
			t.Fatalf("reply to %v = %v, want unsupported_message", msg["type"], reply)
		}
	}
	if srv.svc.updates.Load() != 0 || srv.svc.runs.Load() != 0 {
		t.Fatalf("the socket saved %d times and ran %d times", srv.svc.updates.Load(), srv.svc.runs.Load())
	}
}

func TestServeWS_NodeLocks(t *testing.T) {
	srv := newWSTestServer(t, "wf-ws-locks")
	alice := srv.connect("alice")
	bob := srv.connect("bob")
	viewer := srv.connect("viewer")
	awaitWS(t, viewer, "presence")

	if err := alice.WriteJSON(map[string]any{"type": "node_lock", "nodeId": "n1"}); err != nil {
		t.Fatal(err)
	}
	if lock := awaitWS(t, bob, "node_lock"); lock["nodeId"] != "n1" || lock["userId"] != "alice" {
		t.Fatalf("bob got %v, want node_lock n1 by alice", lock)
	}

	// Locking is an edit action.
	if err := viewer.WriteJSON(map[string]any{"type": "node_lock", "nodeId": "n2"}); err != nil {
		t.Fatal(err)
	}
	if reply := awaitWS(t, viewer, "error"); reply["code"] != "permission_denied" {
		t.Fatalf("viewer got %v, want permission_denied", reply)
	}

	// A late joiner learns about the lock; a departing holder releases it.
	carol := srv.connect("carol")
	locks := awaitWS(t, carol, "node_locks")["locks"].([]any)
	if len(locks) != 1 || locks[0].(map[string]any)["nodeId"] != "n1" || locks[0].(map[string]any)["userId"] != "alice" {
		t.Fatalf("carol got %v, want the existing lock", locks)
	}
	alice.Close()
	if unlock := awaitWS(t, bob, "node_unlock"); fmt.Sprint(unlock["nodeIds"]) != "[n1]" || unlock["userId"] != "alice" {
		t.Fatalf("bob got %v, want node_unlock [n1]", unlock)
	}
}

// A room where 64 or more nodes were locked could not be joined (the newcomer
// was cut off while it was sent one frame per lock, on every attempt), and a
// holder of that many locks leaving cut off every other session.
func TestServeWS_ARoomWithManyLockedNodesCanBeJoinedAndLeft(t *testing.T) {
	const held = 80
	srv := newWSTestServer(t, "wf-ws-many-locks")
	alice := srv.connect("alice")
	bob := srv.connect("bob")
	for i := 0; i < held; i++ {
		if err := alice.WriteJSON(map[string]any{"type": "node_lock", "nodeId": fmt.Sprintf("n%03d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < held; i++ {
		awaitWS(t, bob, "node_lock")
	}

	carol := srv.connect("carol")
	if locks := awaitWS(t, carol, "node_locks")["locks"].([]any); len(locks) != held {
		t.Fatalf("carol's lock snapshot has %d entries, want %d", len(locks), held)
	}

	alice.Close()
	for name, conn := range map[string]*websocket.Conn{"bob": bob, "carol": carol} {
		unlock := awaitWS(t, conn, "node_unlock")
		if released := unlock["nodeIds"].([]any); len(released) != held || unlock["userId"] != "alice" {
			t.Fatalf("%s: node_unlock releases %d nodes, want alice's %d", name, len(released), held)
		}
		if left := awaitWS(t, conn, "presence_leave"); left["userId"] != "alice" {
			t.Fatalf("%s: presence_leave = %v, want alice", name, left)
		}
	}

	// Both are still in the room.
	BroadcastExecutionUpdate("t1", ExecutionUpdate{ExecutionID: "exec-1", WorkflowID: "wf-ws-many-locks", Status: wftypes.StatusCompleted})
	for name, conn := range map[string]*websocket.Conn{"bob": bob, "carol": carol} {
		if update := awaitWS(t, conn, "execution_update"); update["executionId"] != "exec-1" {
			t.Fatalf("%s: execution_update = %v", name, update)
		}
	}
}

func TestServeWS_LockRequestsAreBounded(t *testing.T) {
	srv := newWSTestServer(t, "wf-ws-lock-limits")
	alice := srv.connect("alice")

	if err := alice.WriteJSON(map[string]any{"type": "node_lock", "nodeId": strings.Repeat("n", wsMaxNodeIDLength+1)}); err != nil {
		t.Fatal(err)
	}
	if reply := awaitWS(t, alice, "error"); reply["code"] != "invalid_message" {
		t.Fatalf("oversized nodeId: reply = %v, want invalid_message", reply)
	}

	for i := 0; i <= wsMaxSessionLocks; i++ {
		if err := alice.WriteJSON(map[string]any{"type": "node_lock", "nodeId": fmt.Sprintf("n%03d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	if reply := awaitWS(t, alice, "error"); reply["code"] != "lock_limit" {
		t.Fatalf("lock past the session limit: reply = %v, want lock_limit", reply)
	}

	// Neither refused request holds a lock.
	bob := srv.connect("bob")
	if locks := awaitWS(t, bob, "node_locks")["locks"].([]any); len(locks) != wsMaxSessionLocks {
		t.Fatalf("%d nodes are locked, want %d", len(locks), wsMaxSessionLocks)
	}
}

func TestServeWS_RefusesSessionsPastTheUserLimit(t *testing.T) {
	srv := newWSTestServer(t, "wf-ws-session-limit")
	for i := 0; i < wsMaxUserSessions; i++ {
		srv.connect("alice")
	}

	conn, _, err := srv.dialFrom("alice", wsTestOrigin)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if msg := readWS(t, conn); msg["type"] != "error" || msg["code"] != "too_many_sessions" {
		t.Fatalf("got %v, want too_many_sessions", msg)
	}
	var timeout net.Error
	if _, _, err := conn.ReadMessage(); err == nil || (errors.As(err, &timeout) && timeout.Timeout()) {
		t.Fatalf("a refused session was left open (read: %v)", err)
	}

	// The refused session never entered the room, and other users still can.
	bob := srv.connect("bob")
	if ids := peerUserIDs(awaitWS(t, bob, "presence")); len(ids) != wsMaxUserSessions+1 {
		t.Fatalf("roster has %d sessions, want alice's %d and bob", len(ids), wsMaxUserSessions)
	}
}

func TestServeWS_RefusesCallersWhoMayNotSeeTheWorkflow(t *testing.T) {
	t.Run("another company", func(t *testing.T) {
		srv := newWSTestServer(t, "wf-ws-company")
		conn, _, err := srv.dialFrom("dave", wsTestOrigin)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if msg := readWS(t, conn); msg["type"] != "error" || msg["code"] != "access_denied" {
			t.Fatalf("got %v, want access_denied", msg)
		}
	})
	t.Run("no view permission", func(t *testing.T) {
		srv := newWSTestServer(t, "wf-ws-noview")
		srv.h.deps.CheckViewByCtx = func(context.Context) error { return apperr.Forbidden("view access required") }
		conn, _, err := srv.dialFrom("alice", wsTestOrigin)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if msg := readWS(t, conn); msg["type"] != "error" || msg["code"] != "permission_denied" {
			t.Fatalf("got %v, want permission_denied", msg)
		}
		// The refused caller is not in the room: a broadcast reaches nobody.
		if workflowRooms.occupied(wsRoomKey("t1", "wf-ws-noview")) {
			t.Fatal("a refused caller joined the room")
		}
	})
	t.Run("unknown workflow", func(t *testing.T) {
		srv := newWSTestServer(t, "wf-ws-known")
		srv.url = strings.Replace(srv.url, "wf-ws-known", "wf-ws-unknown", 1)
		conn, _, err := srv.dialFrom("alice", wsTestOrigin)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if msg := readWS(t, conn); msg["type"] != "error" || msg["code"] != "workflow_not_found" {
			t.Fatalf("got %v, want workflow_not_found", msg)
		}
	})
	t.Run("unknown token", func(t *testing.T) {
		srv := newWSTestServer(t, "wf-ws-token")
		_, resp, err := srv.dialFrom("mallory", wsTestOrigin)
		if err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("err=%v resp=%v, want 401", err, resp)
		}
	})
}

func TestServeWS_RefusesLookAlikeOrigins(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	srv := newWSTestServer(t, "wf-ws-origin")
	for _, origin := range []string{"https://localhost.attacker.example", "http://localhost:3000", "https://app.example.com.attacker.example"} {
		conn, resp, err := srv.dialFrom("alice", origin)
		if err == nil {
			conn.Close()
			t.Fatalf("upgrade from %q was accepted", origin)
		}
		if resp == nil || resp.StatusCode != http.StatusForbidden {
			t.Fatalf("upgrade from %q: resp=%v err=%v, want 403", origin, resp, err)
		}
	}
	if workflowRooms.occupied(wsRoomKey("t1", "wf-ws-origin")) {
		t.Fatal("a refused upgrade joined the room")
	}
}

func TestServeWS_ASecondSessionSeesNothingOfAnotherWorkflow(t *testing.T) {
	srv := newWSTestServer(t, "wf-ws-isolated")
	alice := srv.connect("alice")
	awaitWS(t, alice, "node_locks") // the last frame a join sends

	BroadcastExecutionUpdate("t1", ExecutionUpdate{ExecutionID: "exec-9", WorkflowID: "wf-ws-other", Status: wftypes.StatusCompleted})
	BroadcastExecutionUpdate("t2", ExecutionUpdate{ExecutionID: "exec-9", WorkflowID: "wf-ws-isolated", Status: wftypes.StatusCompleted})
	expectNoWS(t, alice)
}
