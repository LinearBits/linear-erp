package http

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/platform/cluster"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

type WSMessage struct {
	Type      string    `json:"type"`
	Data      any       `json:"data,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

type WSClient struct {
	hub       *WSHub
	ctx       context.Context
	tenantID  string
	companyID string
	userID    string
	send      chan []byte
	done      chan struct{}
	sendMu    sync.RWMutex
	closed    bool
}

// PresencePeer represents a connected user collaborating on a document.
type PresencePeer struct {
	UserID string `json:"user_id"`
	Name   string `json:"name,omitempty"`
	Color  string `json:"color,omitempty"`
}

type WSHub struct {
	mu                  sync.RWMutex
	presenceMu          sync.Mutex // serializes copy-on-write mutations to tenantPresenceStore / docPresenceStore
	clients             map[*WSClient]bool
	tenants             map[string]map[*WSClient]struct{} // tenantID -> set of clients for O(1) broadcast
	broadcast           chan []byte
	register            chan *WSClient
	unregister          chan *WSClient
	slowClients         chan *WSClient // buffered: clients that blocked on send (from BroadcastToTenant)
	stopped             chan struct{}
	stopOnce            sync.Once
	docPresenceStore    sync.Map // docPresenceKey(tenantID, companyID, docID) -> map[userID]PresencePeer
	tenantPresenceStore sync.Map // presenceScopeKey(tenantID, companyID) -> map[userID]UserPresence
	cluster             *cluster.Bus
	remote              remotePresence
}

const (
	maxWSClientsGlobal    = 4096
	maxWSClientsPerTenant = 256
)

func NewWSHub() *WSHub {
	return &WSHub{
		clients:     make(map[*WSClient]bool),
		tenants:     make(map[string]map[*WSClient]struct{}),
		broadcast:   make(chan []byte, 256),
		register:    make(chan *WSClient),
		unregister:  make(chan *WSClient),
		slowClients: make(chan *WSClient, 64),
		stopped:     make(chan struct{}),
	}
}

func (h *WSHub) stoppedCh() <-chan struct{} {
	if h == nil {
		return nil
	}
	return h.stopped
}

func (h *WSHub) markStopped() {
	h.stopOnce.Do(func() {
		if h.stopped != nil {
			close(h.stopped)
		}
	})
}

// Run runs the hub loop until ctx is cancelled. Call cancel on shutdown to stop the loop.
func (h *WSHub) Run(ctx context.Context) {
	hubCtx := logging.WithOperation(ctx, "ws", "hub.run")
	for {
		select {
		case <-ctx.Done():
			h.markStopped()
			h.closeAllClients()
			return
		case client := <-h.register:
			h.mu.Lock()
			reject := len(h.clients) >= maxWSClientsGlobal
			if !reject && client.tenantID != "" {
				if set := h.tenants[client.tenantID]; len(set) >= maxWSClientsPerTenant {
					reject = true
				}
			}
			if reject {
				h.mu.Unlock()
				client.closeChannels(hubCtx)
				logging.InfraEvent(
					hubCtx, slog.LevelWarn, "ws.client.rejected_capacity",
					slog.String("tenant", client.tenantID),
					slog.String("user", client.userID),
				)
				continue
			}
			h.clients[client] = true
			if client.tenantID != "" {
				if h.tenants[client.tenantID] == nil {
					h.tenants[client.tenantID] = make(map[*WSClient]struct{})
				}
				h.tenants[client.tenantID][client] = struct{}{}
			}
			n := len(h.clients)
			h.mu.Unlock()
			observability.SetWebSocketClientCount(n)
			logging.InfraEvent(
				hubCtx, slog.LevelDebug, "ws.client.connected",
				slog.String("tenant", client.tenantID),
				slog.String("user", client.userID),
				slog.Int("clients_total", n),
			)

		case client := <-h.unregister:
			n := h.removeClient(client)
			logging.InfraEvent(
				hubCtx, slog.LevelDebug, "ws.client.disconnected",
				slog.String("tenant", client.tenantID),
				slog.String("user", client.userID),
				slog.Int("clients_total", n),
			)

		case client := <-h.slowClients:
			h.removeClient(client)
			logging.InfraEvent(
				hubCtx, slog.LevelDebug, "ws.client.slow_removed",
				slog.String("tenant", client.tenantID),
				slog.String("user", client.userID),
			)

		case message := <-h.broadcast:
			// Non-blocking send: slow clients are dropped so the hub loop is not blocked.
			var toRemove []*WSClient
			h.mu.RLock()
			for client := range h.clients {
				if !client.safeSend(message) {
					toRemove = append(toRemove, client)
				}
			}
			h.mu.RUnlock()
			if len(toRemove) > 0 {
				logging.InfraEvent(
					hubCtx, slog.LevelWarn, "ws.broadcast.drop_slow_clients",
					slog.Int("dropped", len(toRemove)),
				)
				for _, client := range toRemove {
					h.removeClient(client)
				}
			}
		}
	}
}

// removeClient removes a client from the hub and closes its channels. Caller must not hold h.mu.
// Returns the new client count.
func (h *WSHub) removeClient(client *WSClient) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.clients[client]; ok {
		delete(h.clients, client)
		if client.tenantID != "" && h.tenants[client.tenantID] != nil {
			delete(h.tenants[client.tenantID], client)
			if len(h.tenants[client.tenantID]) == 0 {
				delete(h.tenants, client.tenantID)
			}
		}
		client.closeChannels(client.context())
		n := len(h.clients)
		observability.SetWebSocketClientCount(n)
		return n
	}
	return len(h.clients)
}

func (c *WSClient) closeChannels(ctx context.Context) {
	c.sendMu.Lock()
	if c.closed {
		c.sendMu.Unlock()
		return
	}
	c.closed = true
	safeClose(ctx, c.send)
	safeClose(ctx, c.done)
	c.sendMu.Unlock()
}

func (c *WSClient) safeSend(data []byte) bool {
	c.sendMu.RLock()
	defer c.sendMu.RUnlock()
	if c.closed {
		return false
	}
	select {
	case c.send <- data:
		return true
	default:
		return false
	}
}

// BroadcastToTenant sends msg to a company's clients, or to the whole
// workspace's without a companyID, on every server.
func (h *WSHub) BroadcastToTenant(tenantID, companyID string, msg WSMessage) {
	h.broadcastToTenant(tenantID, companyID, true, msg)
	h.relay(liveMessage{TenantID: tenantID, CompanyID: companyID, Message: msg})
}

// broadcastToCompanyScope sends msg strictly to clients matching both tenantID
// and companyID (exact company match, so an empty companyID never broadcasts to
// company-scoped clients).
func (h *WSHub) broadcastToCompanyScope(tenantID, companyID string, msg WSMessage) {
	h.broadcastToTenant(tenantID, companyID, false, msg)
}

func (h *WSHub) broadcastToTenant(tenantID, companyID string, emptyMatchesAll bool, msg WSMessage) {
	data, err := json.Marshal(msg)
	if err != nil {
		logging.InfraEvent(
			logging.RootContext("ws", "broadcast"), slog.LevelWarn, "ws.broadcast.marshal_failed",
			slog.String("type", msg.Type),
			logging.ErrorAttr(err),
		)
		return
	}

	h.mu.RLock()
	defer h.mu.RUnlock()

	set := h.tenants[tenantID]
	for client := range set {
		if (emptyMatchesAll && companyID == "") || client.companyID == companyID {
			if !client.safeSend(data) {
				// Non-blocking send failed; schedule removal so slow client doesn't block future broadcasts.
				select {
				case h.slowClients <- client:
				default:
					// If the queue is full, remove inline to avoid retaining slow clients.
					c := client
					safe.GoFunc("erp.ws_hub.remove_slow_client", func() { h.removeClient(c) })
				}
			}
		}
	}
}

// safeClose closes ch with a recover() guard to prevent a "close of closed
// channel" panic if the channel was already closed by a concurrent removeClient.
func safeClose[T any](ctx context.Context, ch chan T) {
	defer func() {
		if r := recover(); r != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "ws.channel.close_recovered",
				slog.Any("panic", r),
			)
		}
	}()
	close(ch)
}

func (h *WSHub) closeAllClients() {
	h.mu.Lock()
	defer h.mu.Unlock()
	ctx := logging.RootContext("ws", "hub.close_all_clients")
	for client := range h.clients {
		delete(h.clients, client)
		client.closeChannels(ctx)
	}
	h.tenants = make(map[string]map[*WSClient]struct{})
	observability.SetWebSocketClientCount(0)
}

// DisconnectTenant immediately removes and closes every active WebSocket
// connection belonging to tenantID (e.g. on workspace suspension or deletion).
func (h *WSHub) DisconnectTenant(tenantID string) int {
	if h == nil || tenantID == "" {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	set := h.tenants[tenantID]
	if len(set) == 0 {
		return 0
	}
	ctx := logging.RootContext("ws", "hub.disconnect_tenant")
	disconnected := 0
	for client := range set {
		delete(h.clients, client)
		client.closeChannels(ctx)
		disconnected++
	}
	delete(h.tenants, tenantID)
	observability.SetWebSocketClientCount(len(h.clients))
	return disconnected
}

// DisconnectUser immediately removes and closes every active WebSocket
// connection belonging to userID (e.g. on account deactivation or detachment).
func (h *WSHub) DisconnectUser(userID string) int {
	if h == nil || userID == "" {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	ctx := logging.RootContext("ws", "hub.disconnect_user")
	disconnected := 0
	for client := range h.clients {
		if client.userID != userID {
			continue
		}
		delete(h.clients, client)
		if client.tenantID != "" && h.tenants[client.tenantID] != nil {
			delete(h.tenants[client.tenantID], client)
			if len(h.tenants[client.tenantID]) == 0 {
				delete(h.tenants, client.tenantID)
			}
		}
		client.closeChannels(ctx)
		disconnected++
	}
	if disconnected > 0 {
		observability.SetWebSocketClientCount(len(h.clients))
	}
	return disconnected
}

func (h *WSHub) BroadcastEntityEvent(tenantID, companyID, entityName, action, entityID string) {
	h.BroadcastToTenant(tenantID, companyID, WSMessage{
		Type: "entity_change",
		Data: map[string]any{
			"entity_name": entityName,
			"action":      action,
			"entity_id":   entityID,
			// Lets clients scope cache invalidation to the affected company
			// instead of busting every open company's cached lists for this
			// entity (see frontend realtimeEntitySync.ts).
			"company_id": companyID,
		},
		Timestamp: time.Now(),
	})
}

// BroadcastPermissionChanged notifies all connected clients of a tenant that
// their RBAC permissions have changed. Clients receiving this message should
// invalidate their permission/role caches and re-fetch the current revision.
func (h *WSHub) BroadcastPermissionChanged(tenantID string) {
	h.BroadcastToTenant(tenantID, "", WSMessage{
		Type:      "permission_changed",
		Timestamp: time.Now(),
	})
}

// BroadcastDocPresence broadcasts the current peer list for a document to
// clients in the same (tenant, company) scope.
func (h *WSHub) BroadcastDocPresence(tenantID, companyID, docID string, peers []PresencePeer) {
	h.broadcastToCompanyScope(tenantID, companyID, WSMessage{
		Type: "doc_presence",
		Data: map[string]any{
			"doc_id": docID,
			"peers":  peers,
		},
		Timestamp: time.Now(),
	})
}

// docPresenceKey scopes a document's peer list to its (tenant, company). The
// document id comes from the client, so neither tenants nor companies share a list.
func docPresenceKey(tenantID, companyID, docID string) string {
	return tenantID + "\x00" + companyID + "\x00" + docID
}

// docPeersSnapshot returns a slice of all current peers for a (tenant, company) document.
func (h *WSHub) docPeersSnapshot(tenantID, companyID, docID string) []PresencePeer {
	m := map[string]PresencePeer{}
	if raw, ok := h.docPresenceStore.Load(docPresenceKey(tenantID, companyID, docID)); ok {
		if here, ok := raw.(map[string]PresencePeer); ok {
			m = here
		}
	}
	var out []PresencePeer
	for _, p := range m {
		out = append(out, p)
	}
	for _, p := range h.remote.in(presenceScope{tenantID, companyID, docID}) {
		if _, here := m[p.User.UserID]; !here {
			out = append(out, PresencePeer{UserID: p.User.UserID, Name: p.User.Name, Color: p.User.Color})
		}
	}
	return out
}

// JoinDoc records a user joining a document and broadcasts the updated peer list.
func (h *WSHub) JoinDoc(tenantID, companyID, docID string, peer PresencePeer) {
	key := docPresenceKey(tenantID, companyID, docID)
	defer h.shareDocPresence(tenantID, companyID, docID, peer, false)
	h.presenceMu.Lock()
	var m map[string]PresencePeer
	if raw, ok := h.docPresenceStore.Load(key); ok {
		if existing, ok := raw.(map[string]PresencePeer); ok {
			m = existing
		}
	}
	updated := make(map[string]PresencePeer, len(m)+1)
	for k, v := range m {
		updated[k] = v
	}
	updated[peer.UserID] = peer
	h.docPresenceStore.Store(key, updated)
	h.presenceMu.Unlock()
	h.BroadcastDocPresence(tenantID, companyID, docID, h.docPeersSnapshot(tenantID, companyID, docID))
}

// LeaveDoc removes a user from a document's peer list and broadcasts the update.
func (h *WSHub) LeaveDoc(tenantID, companyID, docID, userID string) {
	key := docPresenceKey(tenantID, companyID, docID)
	defer h.shareDocPresence(tenantID, companyID, docID, PresencePeer{UserID: userID}, true)
	h.presenceMu.Lock()
	raw, ok := h.docPresenceStore.Load(key)
	if !ok {
		h.presenceMu.Unlock()
		return
	}
	m, ok := raw.(map[string]PresencePeer)
	if !ok {
		h.presenceMu.Unlock()
		return
	}
	updated := make(map[string]PresencePeer, len(m))
	for k, v := range m {
		if k != userID {
			updated[k] = v
		}
	}
	if len(updated) == 0 {
		h.docPresenceStore.Delete(key)
	} else {
		h.docPresenceStore.Store(key, updated)
	}
	h.presenceMu.Unlock()
	h.BroadcastDocPresence(tenantID, companyID, docID, h.docPeersSnapshot(tenantID, companyID, docID))
}

// BroadcastToAllTenants sends msg to every connected client of every tenant:
// a platform announcement is for everyone signed in.
func (h *WSHub) BroadcastToAllTenants(msg WSMessage) {
	h.broadcastToEveryone(msg)
	h.relay(liveMessage{Everyone: true, Message: msg})
}

func (h *WSHub) broadcastToEveryone(msg WSMessage) {
	h.mu.RLock()
	tenantIDs := make([]string, 0, len(h.tenants))
	for id := range h.tenants {
		tenantIDs = append(tenantIDs, id)
	}
	h.mu.RUnlock()
	for _, id := range tenantIDs {
		h.broadcastToTenant(id, "", true, msg)
	}
}
