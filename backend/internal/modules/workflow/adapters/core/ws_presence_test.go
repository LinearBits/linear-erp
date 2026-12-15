package core

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestWSRoomKey(t *testing.T) {
	if got := wsRoomKey("tenant-1", "doc-2"); got != "tenant-1:doc-2" {
		t.Fatalf("wsRoomKey = %q, want tenant-1:doc-2", got)
	}
}

// queued drains the frames waiting in a session's send queue.
func queued(t *testing.T, s *wsSession) []map[string]any {
	t.Helper()
	var out []map[string]any
	for {
		select {
		case frame := <-s.send:
			var msg map[string]any
			if err := json.Unmarshal(frame, &msg); err != nil {
				t.Fatalf("queued frame is not JSON: %v", err)
			}
			out = append(out, msg)
		default:
			return out
		}
	}
}

func messageTypes(messages []map[string]any) []string {
	types := make([]string, 0, len(messages))
	for _, m := range messages {
		types = append(types, m["type"].(string))
	}
	return types
}

func TestWSRoomHub_JoinTellsEveryoneWhoIsPresent(t *testing.T) {
	hub := newWSRoomHub()
	room := "tenant:doc"
	alice := newWSSession(nil, "user-a", "sess-a", "alice@example.com")
	bob := newWSSession(nil, "user-b", "sess-b", "bob@example.com")

	hub.join(room, alice)
	queued(t, alice)
	hub.join(room, bob)

	// Everyone gets the roster; the newcomer also gets the lock snapshot, which
	// is sent (empty) even when nothing is locked.
	want := map[*wsSession][]string{alice: {"presence"}, bob: {"presence", "node_locks"}}
	for name, s := range map[string]*wsSession{"alice": alice, "bob": bob} {
		messages := queued(t, s)
		if got := messageTypes(messages); fmt.Sprint(got) != fmt.Sprint(want[s]) {
			t.Fatalf("%s got %v, want %v", name, got, want[s])
		}
		if s == bob {
			if locks, ok := messages[1]["locks"].([]any); !ok || len(locks) != 0 {
				t.Fatalf("lock snapshot of an unlocked room = %v, want []", messages[1]["locks"])
			}
		}
		peers := messages[0]["peers"].([]any)
		if len(peers) != 2 {
			t.Fatalf("%s sees %d peers, want 2", name, len(peers))
		}
		first := peers[0].(map[string]any)
		if first["userId"] != "user-a" || first["sessionId"] != "sess-a" || first["name"] != "alice@example.com" || first["color"] == "" {
			t.Fatalf("%s roster entry = %v", name, first)
		}
	}
}

func TestWSRoomHub_LeaveAnnouncesAUserOnlyWithTheirLastSession(t *testing.T) {
	hub := newWSRoomHub()
	room := "tenant:doc"
	alice := newWSSession(nil, "user-a", "sess-a", "alice@example.com")
	bobTab1 := newWSSession(nil, "user-b", "sess-b1", "bob@example.com")
	bobTab2 := newWSSession(nil, "user-b", "sess-b2", "bob@example.com")
	for _, s := range []*wsSession{alice, bobTab1, bobTab2} {
		hub.join(room, s)
	}
	queued(t, alice)

	hub.leave(room, bobTab1)
	if got := queued(t, alice); len(got) != 0 {
		t.Fatalf("bob still has a tab open, alice got %v", got)
	}

	hub.leave(room, bobTab2)
	got := queued(t, alice)
	if len(got) != 1 || got[0]["type"] != "presence_leave" || got[0]["userId"] != "user-b" {
		t.Fatalf("alice got %v, want presence_leave for user-b", got)
	}

	hub.leave(room, alice)
	if hub.occupied(room) {
		t.Fatal("an empty room must be removed")
	}
}

func TestWSRoomHub_NodeLocks(t *testing.T) {
	hub := newWSRoomHub()
	room := "tenant:doc"
	alice := newWSSession(nil, "user-a", "sess-a", "alice@example.com")
	bob := newWSSession(nil, "user-b", "sess-b", "bob@example.com")
	hub.join(room, alice)
	hub.join(room, bob)
	queued(t, alice)
	queued(t, bob)

	hub.lock(room, alice, "n1")
	if got := queued(t, bob); len(got) != 1 || got[0]["type"] != "node_lock" || got[0]["nodeId"] != "n1" || got[0]["userId"] != "user-a" {
		t.Fatalf("bob got %v, want node_lock n1 by user-a", got)
	}
	if got := queued(t, alice); len(got) != 0 {
		t.Fatalf("the lock holder was told about its own lock: %v", got)
	}

	// A second session cannot take a held lock; it is told who holds it.
	hub.lock(room, bob, "n1")
	if got := queued(t, bob); len(got) != 1 || got[0]["type"] != "node_lock" || got[0]["userId"] != "user-a" {
		t.Fatalf("bob got %v, want the current holder user-a", got)
	}
	if got := queued(t, alice); len(got) != 0 {
		t.Fatalf("a refused lock was broadcast: %v", got)
	}
	hub.unlock(room, bob, "n1")
	if got := queued(t, alice); len(got) != 0 {
		t.Fatalf("a session released a lock it does not hold: %v", got)
	}

	// Asking again for a lock already held changes nothing.
	hub.lock(room, alice, "n1")
	if got := append(queued(t, alice), queued(t, bob)...); len(got) != 0 {
		t.Fatalf("a repeated lock request was announced: %v", got)
	}

	// The holder releases a lock; the others are told which node is free.
	hub.lock(room, alice, "n2")
	hub.unlock(room, alice, "n2")
	got := queued(t, bob)
	if len(got) != 2 || got[1]["type"] != "node_unlock" || got[1]["userId"] != "user-a" || fmt.Sprint(got[1]["nodeIds"]) != "[n2]" {
		t.Fatalf("bob got %v, want node_lock n2 then node_unlock [n2] by user-a", got)
	}

	// A late joiner learns the locks already held from one snapshot.
	carol := newWSSession(nil, "user-c", "sess-c", "carol@example.com")
	hub.join(room, carol)
	got = queued(t, carol)
	if types := messageTypes(got); len(types) != 2 || types[0] != "presence" || types[1] != "node_locks" {
		t.Fatalf("carol got %v, want presence then node_locks", types)
	}
	locks := got[1]["locks"].([]any)
	if len(locks) != 1 {
		t.Fatalf("lock snapshot = %v, want the one lock on n1", locks)
	}
	if lock := locks[0].(map[string]any); lock["nodeId"] != "n1" || lock["userId"] != "user-a" || lock["name"] != "alice@example.com" || lock["color"] == "" {
		t.Fatalf("lock snapshot entry = %v", lock)
	}
	queued(t, alice)
	queued(t, bob)

	// A departing holder releases its locks before it is announced gone.
	hub.leave(room, alice)
	got = queued(t, bob)
	if types := messageTypes(got); len(types) != 2 || types[0] != "node_unlock" || types[1] != "presence_leave" {
		t.Fatalf("bob got %v, want node_unlock then presence_leave", types)
	}
	if got[0]["userId"] != "user-a" || fmt.Sprint(got[0]["nodeIds"]) != "[n1]" {
		t.Fatalf("node_unlock = %v, want [n1] released by user-a", got[0])
	}
}

// Joining used to cost the newcomer one frame per held lock, and a holder
// leaving cost every other session one frame per released lock. Past the size
// of a session's queue that disconnected the newcomer on every attempt, or
// everyone else in the room.
func TestWSRoomHub_JoinAndLeaveCostOneFrameHoweverManyNodesAreLocked(t *testing.T) {
	const held = 80
	hub := newWSRoomHub()
	room := "tenant:doc"
	alice := newWSSession(nil, "user-a", "sess-a", "alice@example.com")
	bob := newWSSession(nil, "user-b", "sess-b", "bob@example.com")
	hub.join(room, alice)
	hub.join(room, bob)
	for i := 0; i < held; i++ {
		hub.lock(room, alice, fmt.Sprintf("n%03d", i))
	}
	if got := queued(t, bob); len(got) != 2+held {
		t.Fatalf("bob has %d frames, want the roster, the snapshot and %d node_lock relays", len(got), held)
	}

	carol := newWSSession(nil, "user-c", "sess-c", "carol@example.com")
	hub.join(room, carol)
	got := queued(t, carol)
	if types := messageTypes(got); len(types) != 2 || types[0] != "presence" || types[1] != "node_locks" {
		t.Fatalf("carol got %d frames %v, want presence and one node_locks", len(types), types)
	}
	locks := got[1]["locks"].([]any)
	if len(locks) != held || locks[0].(map[string]any)["nodeId"] != "n000" || locks[held-1].(map[string]any)["nodeId"] != "n079" {
		t.Fatalf("lock snapshot has %d entries, want all %d in node order", len(locks), held)
	}
	queued(t, alice)
	queued(t, bob)

	hub.leave(room, alice)
	for name, s := range map[string]*wsSession{"bob": bob, "carol": carol} {
		got := queued(t, s)
		if types := messageTypes(got); len(types) != 2 || types[0] != "node_unlock" || types[1] != "presence_leave" {
			t.Fatalf("%s got %d frames %v, want one node_unlock and presence_leave", name, len(types), types)
		}
		if released := got[0]["nodeIds"].([]any); len(released) != held || released[0] != "n000" || got[0]["userId"] != "user-a" {
			t.Fatalf("%s: node_unlock releases %d nodes, want all %d of user-a", name, len(released), held)
		}
		if s.closed.Load() {
			t.Fatalf("%s was disconnected", name)
		}
	}

	// Nothing stays locked behind: a later joiner sees an empty snapshot.
	dave := newWSSession(nil, "user-d", "sess-d", "dave@example.com")
	hub.join(room, dave)
	if locks := queued(t, dave)[1]["locks"].([]any); len(locks) != 0 {
		t.Fatalf("%d locks outlived their holder", len(locks))
	}
}

// Locks are requested and released one node at a time, so a collaborator
// working on a large selection sends the others a burst of relays. The largest
// burst one session can cause must fit in a queue nobody is draining.
func TestWSRoomHub_OneSessionUsingItsFullLockAllowanceDoesNotDisconnectTheOthers(t *testing.T) {
	hub := newWSRoomHub()
	room := "tenant:doc"
	alice := newWSSession(nil, "user-a", "sess-a", "alice@example.com")
	bob := newWSSession(nil, "user-b", "sess-b", "bob@example.com")
	hub.join(room, alice)
	hub.join(room, bob)

	for i := 0; i < wsMaxSessionLocks; i++ {
		hub.lock(room, alice, fmt.Sprintf("n%03d", i))
	}
	for i := 0; i < wsMaxSessionLocks; i++ {
		hub.unlock(room, alice, fmt.Sprintf("n%03d", i))
	}
	if bob.closed.Load() {
		t.Fatalf("bob was disconnected by %d lock and unlock relays", 2*wsMaxSessionLocks)
	}
	if got := queued(t, bob); len(got) != 2+2*wsMaxSessionLocks {
		t.Fatalf("bob has %d frames, want every relay", len(got))
	}
}

func TestWSRoomHub_LocksAreLimitedPerSessionAndPerRoom(t *testing.T) {
	lastError := func(t *testing.T, s *wsSession) any {
		t.Helper()
		got := queued(t, s)
		if len(got) != 1 || got[0]["type"] != "error" {
			t.Fatalf("got %v, want one error", got)
		}
		return got[0]["code"]
	}

	t.Run("per session", func(t *testing.T) {
		hub := newWSRoomHub()
		room := "tenant:doc"
		alice := newWSSession(nil, "user-a", "sess-a", "alice@example.com")
		bob := newWSSession(nil, "user-b", "sess-b", "bob@example.com")
		hub.join(room, alice)
		hub.join(room, bob)
		for i := 0; i < wsMaxSessionLocks; i++ {
			hub.lock(room, alice, fmt.Sprintf("n%03d", i))
		}
		queued(t, alice)
		queued(t, bob)

		hub.lock(room, alice, "one-too-many")
		if code := lastError(t, alice); code != "lock_limit" {
			t.Fatalf("code = %v, want lock_limit", code)
		}
		if got := queued(t, bob); len(got) != 0 {
			t.Fatalf("a refused lock was announced: %v", got)
		}
		// The limit is on what a session holds, not on what it ever locked,
		// and it does not stop another session.
		hub.unlock(room, alice, "n000")
		hub.lock(room, alice, "n100")
		hub.lock(room, bob, "n200")
		if got := messageTypes(queued(t, bob)); fmt.Sprint(got) != "[node_unlock node_lock]" {
			t.Fatalf("bob got %v, want alice's unlock and new lock", got)
		}
		if got := messageTypes(queued(t, alice)); fmt.Sprint(got) != "[node_lock]" {
			t.Fatalf("alice got %v, want bob's lock", got)
		}
	})

	t.Run("per room", func(t *testing.T) {
		hub := newWSRoomHub()
		room := "tenant:doc"
		var sessions []*wsSession
		for u := 0; u <= wsMaxRoomLocks/wsMaxSessionLocks; u++ {
			s := newWSSession(nil, fmt.Sprintf("user-%d", u), fmt.Sprintf("sess-%d", u), "user@example.com")
			hub.join(room, s)
			sessions = append(sessions, s)
		}
		last := sessions[len(sessions)-1]
		for u, s := range sessions[:len(sessions)-1] {
			for i := 0; i < wsMaxSessionLocks; i++ {
				hub.lock(room, s, fmt.Sprintf("u%d-n%03d", u, i))
			}
			for _, other := range sessions {
				queued(t, other)
			}
		}

		// The last session holds nothing, yet the room has no lock left.
		hub.lock(room, last, "one-too-many")
		if code := lastError(t, last); code != "lock_limit" {
			t.Fatalf("code = %v, want lock_limit", code)
		}

		// Joining the room at its lock limit is still two frames.
		newcomer := newWSSession(nil, "user-new", "sess-new", "new@example.com")
		hub.join(room, newcomer)
		got := queued(t, newcomer)
		if len(got) != 2 || got[1]["type"] != "node_locks" || len(got[1]["locks"].([]any)) != wsMaxRoomLocks {
			t.Fatalf("newcomer got %d frames, want presence and one snapshot of %d locks", len(got), wsMaxRoomLocks)
		}
		for _, s := range append(sessions, newcomer) {
			if s.closed.Load() {
				t.Fatal("a room at its lock limit disconnected a session")
			}
		}
	})
}

func TestWSRoomHub_SessionsAreLimitedPerUserAndPerRoom(t *testing.T) {
	t.Run("per user", func(t *testing.T) {
		hub := newWSRoomHub()
		room := "tenant:doc"
		var tabs []*wsSession
		for i := 0; i < wsMaxUserSessions; i++ {
			tab := newWSSession(nil, "user-a", fmt.Sprintf("sess-a%d", i), "alice@example.com")
			if refusal := hub.join(room, tab); refusal != nil {
				t.Fatalf("tab %d was refused: %v", i, refusal)
			}
			tabs = append(tabs, tab)
		}
		queued(t, tabs[0])

		extra := newWSSession(nil, "user-a", "sess-extra", "alice@example.com")
		refusal := hub.join(room, extra)
		if refusal == nil || refusal.Code != "too_many_sessions" {
			t.Fatalf("refusal = %v, want too_many_sessions", refusal)
		}
		// A refused session is not in the room: nobody is told, it holds nothing.
		hub.lock(room, extra, "n1")
		if got := append(queued(t, tabs[0]), queued(t, extra)...); len(got) != 0 {
			t.Fatalf("a refused session took part in the room: %v", got)
		}
		// Another user still gets in, and closing a tab makes space again.
		if refusal := hub.join(room, newWSSession(nil, "user-b", "sess-b", "bob@example.com")); refusal != nil {
			t.Fatalf("another user was refused: %v", refusal)
		}
		hub.leave(room, tabs[1])
		if refusal := hub.join(room, extra); refusal != nil {
			t.Fatalf("still refused after a tab closed: %v", refusal)
		}
	})

	t.Run("per room", func(t *testing.T) {
		hub := newWSRoomHub()
		room := "tenant:doc"
		for i := 0; i < wsMaxRoomSessions; i++ {
			s := newWSSession(nil, fmt.Sprintf("user-%d", i), fmt.Sprintf("sess-%d", i), "user@example.com")
			if refusal := hub.join(room, s); refusal != nil {
				t.Fatalf("session %d was refused: %v", i, refusal)
			}
		}
		refusal := hub.join(room, newWSSession(nil, "user-late", "sess-late", "late@example.com"))
		if refusal == nil || refusal.Code != "room_full" {
			t.Fatalf("refusal = %v, want room_full", refusal)
		}
		// Another workflow's room is unaffected.
		if refusal := hub.join("tenant:other-doc", newWSSession(nil, "user-late", "sess-late", "late@example.com")); refusal != nil {
			t.Fatalf("a full room refused a session of another workflow: %v", refusal)
		}
	})
}

func TestWSSession_SlowConsumerIsDisconnectedButCursorFramesAreDropped(t *testing.T) {
	s := newWSSession(nil, "user-a", "sess-a", "alice@example.com")
	for i := 0; i < wsSendBuffer; i++ {
		s.enqueue([]byte(`{}`), false)
	}
	s.enqueue([]byte(`{"type":"presence"}`), true)
	if s.closed.Load() {
		t.Fatal("a droppable frame disconnected the session")
	}
	s.enqueue([]byte(`{"type":"execution_update"}`), false)
	if !s.closed.Load() {
		t.Fatal("a session that cannot keep up must be disconnected")
	}
	s.enqueue([]byte(`{}`), false) // must not block or panic once closed
}

func TestBroadcastExecutionUpdate_ReachesTheRoomRedactedAndNeverBlocks(t *testing.T) {
	hub := newWSRoomHub()
	watcher := newWSSession(nil, "user-a", "sess-a", "alice@example.com")
	other := newWSSession(nil, "user-b", "sess-b", "bob@example.com")
	hub.join(wsRoomKey("t1", "wf-1"), watcher)
	hub.join(wsRoomKey("t1", "wf-2"), other)
	queued(t, watcher)
	queued(t, other)

	hub.broadcastExecutionUpdate("t1", ExecutionUpdate{
		ExecutionID: "exec-1", WorkflowID: "wf-1", Status: wftypes.StatusError,
		NodeExecutions: []wftypes.NodeExecution{{
			NodeID: "n1", Status: wftypes.StatusError,
			Inputs:  map[string]any{"apiKey": "sk-live-123", "url": "https://api.example.com"},
			Outputs: map[string]any{"total": 3},
			Error:   "call failed: Authorization: Bearer abc.def.ghi",
		}},
		Error: "node n1 failed",
	})

	got := queued(t, watcher)
	if len(got) != 1 {
		t.Fatalf("watcher got %d messages, want 1", len(got))
	}
	msg := got[0]
	if msg["type"] != "execution_update" || msg["executionId"] != "exec-1" || msg["workflowId"] != "wf-1" ||
		msg["status"] != wftypes.StatusError || msg["error"] != "node n1 failed" {
		t.Fatalf("execution_update = %v", msg)
	}
	node := msg["nodeExecutions"].([]any)[0].(map[string]any)
	if node["nodeId"] != "n1" {
		t.Fatalf("node execution = %v", node)
	}
	raw, err := json.Marshal(node)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"sk-live-123", "abc.def.ghi"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("credential %q reached the browser: %s", secret, raw)
		}
	}
	if node["inputs"].(map[string]any)["url"] != "https://api.example.com" {
		t.Fatalf("non-secret input was altered: %v", node["inputs"])
	}
	if got := queued(t, other); len(got) != 0 {
		t.Fatalf("a session of another workflow received the update: %v", got)
	}

	// No session, no tenant or no workflow: nothing to do, and nothing blocks.
	hub.broadcastExecutionUpdate("t1", ExecutionUpdate{ExecutionID: "exec-2", WorkflowID: "wf-nobody"})
	hub.broadcastExecutionUpdate("", ExecutionUpdate{ExecutionID: "exec-2", WorkflowID: "wf-1"})
	hub.broadcastExecutionUpdate("t1", ExecutionUpdate{ExecutionID: "exec-2"})
	if got := queued(t, watcher); len(got) != 0 {
		t.Fatalf("an unaddressed update was delivered: %v", got)
	}
}

func TestExecutionUpdateFrame_NodeExecutionsIsAlwaysAnArray(t *testing.T) {
	frame, err := executionUpdateFrame(ExecutionUpdate{ExecutionID: "e", WorkflowID: "w", Status: wftypes.StatusSubmitted})
	if err != nil {
		t.Fatal(err)
	}
	var msg map[string]any
	if err := json.Unmarshal(frame, &msg); err != nil {
		t.Fatal(err)
	}
	if nodes, ok := msg["nodeExecutions"].([]any); !ok || len(nodes) != 0 {
		t.Fatalf("nodeExecutions = %v, want []", msg["nodeExecutions"])
	}
	if _, present := msg["error"]; present {
		t.Fatalf("an empty error must be omitted: %v", msg)
	}
}
