package core

import (
	"encoding/json"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/gorilla/websocket"
)

// wsSendBuffer is how many outbound frames a session may have queued before it
// counts as a slow consumer. A join or a leave costs each session a fixed
// number of frames; what arrives in bursts is the relay of another session
// locking or releasing its nodes one by one, and the queue holds the largest
// burst one session can cause (its full lock allowance taken and released
// again, 2 x wsMaxSessionLocks) even while nothing drains it.
const wsSendBuffer = 256

// Limits of one workflow room. They bound what a room holds, and with it the
// size of the two frames that describe a room whole: the roster and the lock
// snapshot.
const (
	// wsMaxRoomSessions is how many sessions may be open on one workflow.
	wsMaxRoomSessions = 64
	// wsMaxUserSessions is how many of them one user may hold (tabs, devices),
	// so a single user cannot fill the room.
	wsMaxUserSessions = 8
	// wsMaxRoomLocks is how many nodes may be locked at once: a workflow has at
	// most 500 nodes by default, so a room never needs more.
	wsMaxRoomLocks = 500
	// wsMaxSessionLocks is how many of them one session may hold.
	wsMaxSessionLocks = 100
)

// wsSession is one studio connection in a workflow room. Outbound frames go
// through send and are written by the session's write pump alone, because
// gorilla/websocket allows a single concurrent writer and because a broadcast
// must never wait on a slow browser.
type wsSession struct {
	conn      *websocket.Conn
	send      chan []byte
	done      chan struct{}
	closeOnce sync.Once
	closed    atomic.Bool

	userID    string
	sessionID string
	name      string
	color     string
}

func newWSSession(conn *websocket.Conn, userID, sessionID, name string) *wsSession {
	return &wsSession{
		conn:      conn,
		send:      make(chan []byte, wsSendBuffer),
		done:      make(chan struct{}),
		userID:    userID,
		sessionID: sessionID,
		name:      name,
		color:     presenceColorForUser(userID),
	}
}

// close ends the session: the write pump stops and, because the connection is
// closed, the read loop returns and removes the session from its room.
func (s *wsSession) close() {
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		close(s.done)
		if s.conn != nil {
			s.conn.Close()
		}
	})
}

// enqueue queues a frame without blocking. A session whose queue is full is a
// slow consumer: it is closed so the browser reconnects and resynchronises,
// unless the frame is droppable (a cursor position the next one supersedes).
func (s *wsSession) enqueue(frame []byte, droppable bool) {
	if s.closed.Load() {
		return
	}
	select {
	case s.send <- frame:
	default:
		if !droppable {
			s.close()
		}
	}
}

func (s *wsSession) enqueueJSON(v any) {
	if frame, err := json.Marshal(v); err == nil {
		s.enqueue(frame, false)
	}
}

func (s *wsSession) peer() wsPresencePeer {
	return wsPresencePeer{UserID: s.userID, SessionID: s.sessionID, Name: s.name, Color: s.color}
}

// wsPresencePeer is one studio session as other sessions see it. A cursor
// update carries the session's position as x, y and ts, all three present
// (a cursor at the canvas origin is {x: 0, y: 0}); a roster entry has none.
type wsPresencePeer struct {
	UserID    string `json:"userId"`
	SessionID string `json:"sessionId"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	*wsCursor
}

// wsPresenceMessage is the "presence" server message. On a join it lists every
// session in the room (the recipient's own included); on a cursor move it
// carries the one session that moved. Clients merge peers by userId.
type wsPresenceMessage struct {
	Type  string           `json:"type"`
	Peers []wsPresencePeer `json:"peers"`
}

// wsPresenceLeaveMessage is the "presence_leave" server message, sent when the
// last session of a user leaves the room.
type wsPresenceLeaveMessage struct {
	Type      string `json:"type"`
	UserID    string `json:"userId"`
	SessionID string `json:"sessionId"`
}

// wsNodeLock is one node editing lock and the identity of the session holding it.
type wsNodeLock struct {
	NodeID string `json:"nodeId"`
	UserID string `json:"userId"`
	Name   string `json:"name"`
	Color  string `json:"color"`
}

func nodeLock(nodeID string, holder *wsSession) wsNodeLock {
	return wsNodeLock{NodeID: nodeID, UserID: holder.userID, Name: holder.name, Color: holder.color}
}

// wsNodeLockMessage is the "node_lock" server message: one node was locked.
// A session whose own request lost receives it with the current holder.
type wsNodeLockMessage struct {
	Type string `json:"type"`
	wsNodeLock
}

func nodeLockMessage(nodeID string, holder *wsSession) wsNodeLockMessage {
	return wsNodeLockMessage{Type: "node_lock", wsNodeLock: nodeLock(nodeID, holder)}
}

// wsNodeLocksMessage is the "node_locks" server message: every lock held in
// the room, sent to a session once, when it joins. It is a single frame
// however many nodes are locked.
type wsNodeLocksMessage struct {
	Type  string       `json:"type"`
	Locks []wsNodeLock `json:"locks"`
}

// wsNodeUnlockMessage is the "node_unlock" server message: userId no longer
// holds the locks of the listed nodes. A session that leaves releases all its
// locks in one message.
type wsNodeUnlockMessage struct {
	Type    string   `json:"type"`
	NodeIDs []string `json:"nodeIds"`
	UserID  string   `json:"userId"`
}

// wsRoom is the set of sessions open on one workflow and the node editing
// locks they hold.
type wsRoom struct {
	sessions map[*wsSession]struct{}
	locks    map[string]*wsSession
}

// wsRoomHub tracks the studio sessions of this process by workflow.
type wsRoomHub struct {
	mu    sync.RWMutex
	rooms map[string]*wsRoom
}

func newWSRoomHub() *wsRoomHub {
	return &wsRoomHub{rooms: make(map[string]*wsRoom)}
}

// workflowRooms holds every studio session of this process.
var workflowRooms = newWSRoomHub()

func wsRoomKey(tenantID, workflowID string) string {
	return tenantID + ":" + workflowID
}

// Every method below changes the room and queues the resulting messages while
// holding the hub lock, so each session receives them in the order the changes
// happened (a late roster can never resurrect a user who already left).
// Queuing never blocks, and no change queues more than one frame per session.

// join adds the session to the room, tells every session who is present and
// tells the newcomer which nodes are locked. A room or a user at its session
// limit is not joined: the refusal to send is returned instead.
func (h *wsRoomHub) join(roomKey string, s *wsSession) *wsErrorMessage {
	h.mu.Lock()
	defer h.mu.Unlock()
	room, ok := h.rooms[roomKey]
	if ok {
		if refusal := room.refuse(s.userID); refusal != nil {
			return refusal
		}
	} else {
		room = &wsRoom{sessions: make(map[*wsSession]struct{}), locks: make(map[string]*wsSession)}
		h.rooms[roomKey] = room
	}
	room.sessions[s] = struct{}{}
	room.send(nil, wsPresenceMessage{Type: "presence", Peers: room.roster()})
	s.enqueueJSON(wsNodeLocksMessage{Type: "node_locks", Locks: room.heldLocks()})
	return nil
}

// leave removes the session, releases the node locks it still held so no
// collaborator is left with a phantom-locked node, and announces the departure
// once the user has no other session in the room.
func (h *wsRoomHub) leave(roomKey string, s *wsSession) {
	h.mu.Lock()
	defer h.mu.Unlock()
	room, ok := h.rooms[roomKey]
	if !ok {
		return
	}
	if _, member := room.sessions[s]; !member {
		return
	}
	delete(room.sessions, s)
	if len(room.sessions) == 0 {
		delete(h.rooms, roomKey)
		return
	}
	if released := room.release(s); len(released) > 0 {
		room.send(nil, wsNodeUnlockMessage{Type: "node_unlock", NodeIDs: released, UserID: s.userID})
	}
	if room.sessionsOf(s.userID) == 0 {
		room.send(nil, wsPresenceLeaveMessage{Type: "presence_leave", UserID: s.userID, SessionID: s.sessionID})
	}
}

// lock gives the node's editing lock to s and tells the other sessions. When
// another session already holds the lock nothing changes and s is told who
// holds it; when s or the room is at its lock limit s is told so. Asking again
// for a lock s already holds changes nothing and is not announced.
func (h *wsRoomHub) lock(roomKey string, s *wsSession, nodeID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	room, ok := h.rooms[roomKey]
	if !ok {
		return
	}
	if _, member := room.sessions[s]; !member {
		return
	}
	holder, held := room.locks[nodeID]
	switch {
	case held && holder == s:
		// Already held by s: nothing to change, nothing to announce.
	case held:
		s.enqueueJSON(nodeLockMessage(nodeID, holder))
	case len(room.locks) >= wsMaxRoomLocks:
		s.enqueueJSON(wsError("lock_limit", "too many nodes of this workflow are locked"))
	case room.locksHeldBy(s) >= wsMaxSessionLocks:
		s.enqueueJSON(wsError("lock_limit", "this session holds too many node locks"))
	default:
		room.locks[nodeID] = s
		room.send(s, nodeLockMessage(nodeID, s))
	}
}

// unlock releases the node's lock when s holds it and tells the other sessions.
func (h *wsRoomHub) unlock(roomKey string, s *wsSession, nodeID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	room, ok := h.rooms[roomKey]
	if !ok || room.locks[nodeID] != s {
		return
	}
	delete(room.locks, nodeID)
	room.send(s, wsNodeUnlockMessage{Type: "node_unlock", NodeIDs: []string{nodeID}, UserID: s.userID})
}

// occupied reports whether any session is open on the room.
func (h *wsRoomHub) occupied(roomKey string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.rooms[roomKey] != nil
}

// broadcast queues an encoded message for every session in the room except
// one (nil = all). A droppable frame is skipped for a session whose queue is
// full instead of disconnecting it.
func (h *wsRoomHub) broadcast(roomKey string, except *wsSession, frame []byte, droppable bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if room := h.rooms[roomKey]; room != nil {
		room.sendFrame(except, frame, droppable)
	}
}

// The wsRoom methods below are called with the hub lock held.

// refuse returns the error to send to a user who may not open another session
// on the room, or nil when there is space.
func (room *wsRoom) refuse(userID string) *wsErrorMessage {
	var refusal wsErrorMessage
	switch {
	case room.sessionsOf(userID) >= wsMaxUserSessions:
		refusal = wsError("too_many_sessions", "too many sessions of this user are open on this workflow")
	case len(room.sessions) >= wsMaxRoomSessions:
		refusal = wsError("room_full", "too many sessions are open on this workflow")
	default:
		return nil
	}
	return &refusal
}

func (room *wsRoom) sessionsOf(userID string) int {
	n := 0
	for member := range room.sessions {
		if member.userID == userID {
			n++
		}
	}
	return n
}

// roster lists every session of the room, ordered by name.
func (room *wsRoom) roster() []wsPresencePeer {
	peers := make([]wsPresencePeer, 0, len(room.sessions))
	for member := range room.sessions {
		peers = append(peers, member.peer())
	}
	sort.Slice(peers, func(i, j int) bool {
		if peers[i].Name != peers[j].Name {
			return peers[i].Name < peers[j].Name
		}
		return peers[i].SessionID < peers[j].SessionID
	})
	return peers
}

// heldLocks lists every lock of the room, ordered by node id.
func (room *wsRoom) heldLocks() []wsNodeLock {
	locks := make([]wsNodeLock, 0, len(room.locks))
	for nodeID, holder := range room.locks {
		locks = append(locks, nodeLock(nodeID, holder))
	}
	sort.Slice(locks, func(i, j int) bool { return locks[i].NodeID < locks[j].NodeID })
	return locks
}

func (room *wsRoom) locksHeldBy(s *wsSession) int {
	n := 0
	for _, holder := range room.locks {
		if holder == s {
			n++
		}
	}
	return n
}

// release drops every lock s holds and returns their node ids in order.
func (room *wsRoom) release(s *wsSession) []string {
	var released []string
	for nodeID, holder := range room.locks {
		if holder == s {
			delete(room.locks, nodeID)
			released = append(released, nodeID)
		}
	}
	sort.Strings(released)
	return released
}

// send queues v for every session in the room except one (nil = all).
func (room *wsRoom) send(except *wsSession, v any) {
	frame, err := json.Marshal(v)
	if err != nil {
		return
	}
	room.sendFrame(except, frame, false)
}

func (room *wsRoom) sendFrame(except *wsSession, frame []byte, droppable bool) {
	for s := range room.sessions {
		if s != except {
			s.enqueue(frame, droppable)
		}
	}
}
