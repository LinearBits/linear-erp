package interviewcanvas

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const (
	wsWriteWait  = 10 * time.Second
	wsPongWait   = 60 * time.Second
	wsPingPeriod = (wsPongWait * 9) / 10
	wsMaxMessage = 1 << 20

	// roomEventsChannel carries every room event; each replica fans the
	// events out to the sockets it holds.
	roomEventsChannel = "interviewcanvas:events"
	roomKeyPrefix     = "interviewcanvas:room:"
	// roomStateTTL bounds a room's Redis state after its last write.
	roomStateTTL = 24 * time.Hour
	// presenceStaleAfter drops peers whose replica stopped refreshing them
	// (a replica that crashed without running leave).
	presenceStaleAfter = 3 * wsPingPeriod
)

// errRealtimeUnavailable is returned when the room store (Redis) is missing
// or the event subscription has not started.
var errRealtimeUnavailable = errors.New("interview realtime unavailable")

// wsPeerConn wraps one *websocket.Conn with its own write mutex so concurrent
// writers (read loop, keepalive/expiry watcher, and room event delivery) are
// serialized without a global map that can leak closed connections.
type wsPeerConn struct {
	conn    *websocket.Conn
	writeMu sync.Mutex
}

func newWSPeerConn(conn *websocket.Conn) *wsPeerConn {
	return &wsPeerConn{conn: conn}
}

func (c *wsPeerConn) writeJSON(v any) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := c.conn.SetWriteDeadline(time.Now().Add(wsWriteWait)); err != nil {
		return err
	}
	return c.conn.WriteJSON(v)
}

func (c *wsPeerConn) writeMessage(messageType int, data []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := c.conn.SetWriteDeadline(time.Now().Add(wsWriteWait)); err != nil {
		return err
	}
	return c.conn.WriteMessage(messageType, data)
}

func (c *wsPeerConn) writePing() error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := c.conn.SetWriteDeadline(time.Now().Add(wsWriteWait)); err != nil {
		return err
	}
	return c.conn.WriteMessage(websocket.PingMessage, nil)
}

func (c *wsPeerConn) close() error {
	return c.conn.Close()
}

// PeerDTO is the peer shape shared with the frontend (CanvasPeer).
type PeerDTO struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
	Role  string `json:"role"`
}

var peerColors = []string{
	"#6366f1", "#10b981", "#f59e0b", "#ef4444",
	"#8b5cf6", "#ec4899", "#06b6d4", "#f97316",
}

func roomKey(tenantID, sessionID string) string { return tenantID + ":" + sessionID }

func roomStateKey(room string) string    { return roomKeyPrefix + room }
func roomPresenceKey(room string) string { return roomKeyPrefix + room + ":peers" }

// Room event kinds published on roomEventsChannel.
const (
	eventRelay      = "relay"       // deliver Data to every peer except ExceptPeer
	eventKickGuests = "kick_guests" // disconnect guests (link rotated/disabled)
	eventState      = "state"       // lock/ended changed
)

type roomEvent struct {
	Room       string          `json:"room"`
	Kind       string          `json:"kind"`
	ExceptPeer string          `json:"except_peer,omitempty"`
	Data       json.RawMessage `json:"data,omitempty"`
	Locked     *bool           `json:"locked,omitempty"`
	Ended      *bool           `json:"ended,omitempty"`
}

type presenceEntry struct {
	Peer PeerDTO `json:"peer"`
	Seen int64   `json:"seen"`
}

// roomHub relays interview room traffic across backend replicas. Room state
// (lock, ended, color counter) and presence live in Redis; every event goes
// through one Redis channel and each replica delivers it to its own sockets.
// A replica keeps only its sockets and a cache of lock/ended that state
// events keep current.
type roomHub struct {
	rdb     *redis.Client
	started atomic.Bool
	now     func() time.Time

	mu    sync.RWMutex
	rooms map[string]*localRoom
}

type localRoom struct {
	peers    map[*wsPeerConn]PeerDTO
	locked   bool
	ended    bool
	stateGen uint64
}

func newRoomHub(rdb *redis.Client) *roomHub {
	return &roomHub{rdb: rdb, now: time.Now, rooms: make(map[string]*localRoom)}
}

// start subscribes this replica to room events until ctx ends.
func (h *roomHub) start(ctx context.Context) {
	if h.rdb == nil || !h.started.CompareAndSwap(false, true) {
		return
	}
	platformhttp.StartRedisSubscriber(ctx, h.rdb, "interview_canvas", roomEventsChannel, h.deliver)
}

// available reports whether live rooms can run on this replica.
func (h *roomHub) available() bool { return h.rdb != nil && h.started.Load() }

// join registers a peer on this replica and in the room's shared presence.
// The first join seeds the room's lock/ended state from the session row. It
// returns the peer (with its room color) and the room's current lock state.
func (h *roomHub) join(ctx context.Context, room string, peerConn *wsPeerConn, peer PeerDTO, lockedInit, endedInit bool) (PeerDTO, bool, error) {
	if !h.available() {
		return peer, false, errRealtimeUnavailable
	}
	// Register a placeholder before reading Redis state so concurrent state
	// events published while we query Redis are never missed.
	h.mu.Lock()
	lr, ok := h.rooms[room]
	if !ok {
		lr = &localRoom{peers: make(map[*wsPeerConn]PeerDTO), locked: lockedInit, ended: endedInit}
		h.rooms[room] = lr
	}
	lr.peers[peerConn] = peer
	genBefore := lr.stateGen
	h.mu.Unlock()

	joined := false
	defer func() {
		if !joined {
			h.mu.Lock()
			if cur, exists := h.rooms[room]; exists {
				delete(cur.peers, peerConn)
				if len(cur.peers) == 0 {
					delete(h.rooms, room)
				}
			}
			h.mu.Unlock()
		}
	}()

	stateKey := roomStateKey(room)
	var colorIdx *redis.IntCmd
	var state *redis.SliceCmd
	if _, err := h.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.HSetNX(ctx, stateKey, "locked", boolFlag(lockedInit))
		p.HSetNX(ctx, stateKey, "ended", boolFlag(endedInit))
		colorIdx = p.HIncrBy(ctx, stateKey, "colors", 1)
		state = p.HMGet(ctx, stateKey, "locked", "ended")
		p.Expire(ctx, stateKey, roomStateTTL)
		return nil
	}); err != nil {
		return peer, false, err
	}
	peer.Color = peerColors[int((colorIdx.Val()-1)%int64(len(peerColors)))]
	vals := state.Val()
	locked, ended := flagValue(vals[0]), flagValue(vals[1])
	if err := h.touch(ctx, room, peer); err != nil {
		return peer, false, err
	}

	h.mu.Lock()
	lr, ok = h.rooms[room]
	if !ok {
		lr = &localRoom{peers: make(map[*wsPeerConn]PeerDTO), locked: locked, ended: ended}
		h.rooms[room] = lr
	} else if lr.stateGen == genBefore {
		lr.locked, lr.ended = locked, ended
	} else {
		// A fresher eventState arrived while we were reading Redis; keep it.
		locked = lr.locked
	}
	lr.peers[peerConn] = peer
	joined = true
	h.mu.Unlock()
	return peer, locked, nil
}

// touch records (or refreshes) a peer in the room's shared presence.
func (h *roomHub) touch(ctx context.Context, room string, peer PeerDTO) error {
	entry, err := json.Marshal(presenceEntry{Peer: peer, Seen: h.now().Unix()})
	if err != nil {
		return err
	}
	presenceKey := roomPresenceKey(room)
	_, err = h.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.HSet(ctx, presenceKey, peer.ID, entry)
		p.Expire(ctx, presenceKey, roomStateTTL)
		return nil
	})
	return err
}

// leave removes a socket from this replica and its peer from the shared
// presence. When the room empties everywhere its state is dropped, so the
// next join seeds it from the session row again.
func (h *roomHub) leave(ctx context.Context, room string, peerConn *wsPeerConn) *PeerDTO {
	h.mu.Lock()
	lr, ok := h.rooms[room]
	if !ok {
		h.mu.Unlock()
		return nil
	}
	peer, ok := lr.peers[peerConn]
	if !ok {
		h.mu.Unlock()
		return nil
	}
	delete(lr.peers, peerConn)
	if len(lr.peers) == 0 {
		delete(h.rooms, room)
	}
	h.mu.Unlock()

	if h.rdb != nil {
		if err := leaveScript.Run(ctx, h.rdb, []string{roomPresenceKey(room), roomStateKey(room)}, peer.ID).Err(); err != nil {
			h.logFailure(ctx, "leave", err)
		}
	}
	return &peer
}

// leaveScript removes a peer from the room's presence and, when that was the
// last peer on any replica, drops the room state, in one atomic step so a
// peer joining on another replica meanwhile cannot lose its presence entry.
var leaveScript = redis.NewScript(`
redis.call('HDEL', KEYS[1], ARGV[1])
if redis.call('HLEN', KEYS[1]) == 0 then
  redis.call('DEL', KEYS[1], KEYS[2])
end
return 0
`)

// peersSnapshot lists the room's peers on every replica, excluding exceptID.
// Peers whose replica stopped refreshing them are dropped.
func (h *roomHub) peersSnapshot(ctx context.Context, room, exceptID string) ([]PeerDTO, error) {
	entries, err := h.rdb.HGetAll(ctx, roomPresenceKey(room)).Result()
	if err != nil {
		return nil, err
	}
	cutoff := h.now().Add(-presenceStaleAfter).Unix()
	out := make([]PeerDTO, 0, len(entries))
	var stale []string
	for id, raw := range entries {
		var e presenceEntry
		if json.Unmarshal([]byte(raw), &e) != nil || e.Seen < cutoff {
			stale = append(stale, id)
			continue
		}
		if id != exceptID {
			out = append(out, e.Peer)
		}
	}
	if len(stale) > 0 {
		h.rdb.HDel(ctx, roomPresenceKey(room), stale...)
	}
	return out, nil
}

func (h *roomHub) isLocked(room string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if lr, ok := h.rooms[room]; ok {
		return lr.locked
	}
	return false
}

func (h *roomHub) isEnded(room string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if lr, ok := h.rooms[room]; ok {
		return lr.ended
	}
	return false
}

func (h *roomHub) setLocked(ctx context.Context, room string, locked bool) {
	h.setState(ctx, room, "locked", locked, roomEvent{Room: room, Kind: eventState, Locked: &locked})
}

func (h *roomHub) setEnded(ctx context.Context, room string, ended bool) {
	h.setState(ctx, room, "ended", ended, roomEvent{Room: room, Kind: eventState, Ended: &ended})
}

// setState writes a room flag to Redis and tells every replica. The session
// row stays authoritative; Redis mirrors it for rooms with live peers.
func (h *roomHub) setState(ctx context.Context, room, field string, value bool, ev roomEvent) {
	if h.rdb == nil {
		return
	}
	stateKey := roomStateKey(room)
	if _, err := h.rdb.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.HSet(ctx, stateKey, field, boolFlag(value))
		p.Expire(ctx, stateKey, roomStateTTL)
		return nil
	}); err != nil {
		h.logFailure(ctx, "set_state", err)
		return
	}
	h.publish(ctx, ev)
}

// broadcast sends v to every peer of the room on every replica except the
// peer exceptID ("" = everyone).
func (h *roomHub) broadcast(ctx context.Context, room, exceptID string, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	h.publish(ctx, roomEvent{Room: room, Kind: eventRelay, ExceptPeer: exceptID, Data: data})
}

// kickGuests disconnects every guest of the room on every replica (the guest
// link was rotated or disabled); interviewers stay connected.
func (h *roomHub) kickGuests(ctx context.Context, room string) {
	h.publish(ctx, roomEvent{Room: room, Kind: eventKickGuests})
}

// broadcastSessionEnded marks the room ended (element ops are dropped from
// then on) and notifies every peer; clients switch to their read-only state.
func (h *roomHub) broadcastSessionEnded(ctx context.Context, tenantID, sessionID string) {
	room := roomKey(tenantID, sessionID)
	h.setEnded(ctx, room, true)
	h.broadcast(ctx, room, "", map[string]any{"type": "session_ended"})
}

func (h *roomHub) publish(ctx context.Context, ev roomEvent) {
	if h.rdb == nil {
		return
	}
	payload, err := json.Marshal(ev)
	if err != nil {
		return
	}
	if err := h.rdb.Publish(ctx, roomEventsChannel, payload).Err(); err != nil {
		h.logFailure(ctx, "publish", err)
	}
}

// deliver applies one room event to this replica's sockets.
func (h *roomHub) deliver(payload string) {
	var ev roomEvent
	if err := json.Unmarshal([]byte(payload), &ev); err != nil || ev.Room == "" {
		return
	}
	switch ev.Kind {
	case eventState:
		h.mu.Lock()
		if lr, ok := h.rooms[ev.Room]; ok {
			lr.stateGen++
			if ev.Locked != nil {
				lr.locked = *ev.Locked
			}
			if ev.Ended != nil {
				lr.ended = *ev.Ended
			}
		}
		h.mu.Unlock()
		if ev.Locked != nil {
			for peerConn, peer := range h.localPeers(ev.Room) {
				if peer.Role != "guest" {
					continue
				}
				if err := peerConn.writeJSON(map[string]any{"type": "lock", "locked": *ev.Locked}); err != nil {
					_ = peerConn.close()
				}
			}
		}
	case eventRelay:
		for peerConn, peer := range h.localPeers(ev.Room) {
			if peer.ID == ev.ExceptPeer {
				continue
			}
			if err := peerConn.writeMessage(websocket.TextMessage, ev.Data); err != nil {
				// The read loop unwinds on the closed socket and runs leave.
				_ = peerConn.close()
			}
		}
	case eventKickGuests:
		for peerConn, peer := range h.localPeers(ev.Room) {
			if peer.Role == "guest" {
				_ = peerConn.writeJSON(map[string]any{"type": "session_ended"})
				_ = peerConn.close()
			}
		}
	}
}

func (h *roomHub) localPeers(room string) map[*wsPeerConn]PeerDTO {
	h.mu.RLock()
	defer h.mu.RUnlock()
	lr, ok := h.rooms[room]
	if !ok {
		return nil
	}
	out := make(map[*wsPeerConn]PeerDTO, len(lr.peers))
	for peerConn, peer := range lr.peers {
		out[peerConn] = peer
	}
	return out
}

func (h *roomHub) logFailure(ctx context.Context, step string, err error) {
	logging.InfraEvent(ctx, slog.LevelWarn, "recruitment.interviewcanvas.room_store_failed",
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, "interviewcanvas.roomHub"),
		slog.String(logging.FieldFailureStep, step),
	)
}

func boolFlag(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func flagValue(v any) bool {
	s, _ := v.(string)
	return s == "1"
}
