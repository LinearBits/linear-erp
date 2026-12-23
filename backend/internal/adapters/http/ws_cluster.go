package http

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/cluster"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Several servers on one database: each keeps the sockets that were opened on
// it. A message for a workspace goes to the others too, and each tells the
// others who is online on it.

const (
	liveChannel     = "ws.message"
	presenceChannel = "ws.presence"

	presenceEvery = 20 * time.Second
	// Somebody online on another server is said again every presenceEvery.
	presenceForgotten = 3*presenceEvery + 5*time.Second
)

type liveMessage struct {
	Everyone  bool      `json:"a,omitempty"` // every workspace
	TenantID  string    `json:"t,omitempty"`
	CompanyID string    `json:"c,omitempty"`
	Message   WSMessage `json:"m"`
}

// presenceScope is who sees each other: a company, or one document in it.
type presenceScope struct{ tenantID, companyID, docID string }

type presenceMessage struct {
	TenantID  string       `json:"t"`
	CompanyID string       `json:"c,omitempty"`
	DocID     string       `json:"d,omitempty"`
	Gone      bool         `json:"g,omitempty"`
	User      UserPresence `json:"u"`
}

func (m presenceMessage) scope() presenceScope {
	return presenceScope{m.TenantID, m.CompanyID, m.DocID}
}

type remoteUser struct{ peer, userID string }

type remoteEntry struct {
	presenceMessage
	seen time.Time
}

// remotePresence is who is online on the other servers.
type remotePresence struct {
	mu      sync.Mutex
	byScope map[presenceScope]map[remoteUser]remoteEntry
}

// ConnectCluster joins this hub to those of the other server processes. Call
// it before the bus and the hub run.
func (h *WSHub) ConnectCluster(bus *cluster.Bus) {
	h.cluster = bus
	bus.Handle(liveChannel, func(_ string, payload []byte) {
		var m liveMessage
		if json.Unmarshal(payload, &m) != nil {
			return
		}
		if m.Everyone {
			h.broadcastToEveryone(m.Message)
			return
		}
		h.broadcastToTenant(m.TenantID, m.CompanyID, true, m.Message)
	})
	bus.Handle(presenceChannel, func(from string, payload []byte) {
		var batch []presenceMessage
		if json.Unmarshal(payload, &batch) == nil {
			h.presenceChanged(h.remote.apply(from, batch, time.Now()))
		}
	})
	bus.OnJoin(h.sayWhoIsHere)
	// Browsers connect again and then read everything they may have missed.
	bus.OnGap(h.closeAllClients)
	bus.OnLeave(func(peer string) {
		h.presenceChanged(h.remote.drop(func(u remoteUser, _ remoteEntry) bool { return u.peer == peer }))
	})
}

// KeepPresence repeats who is online here and forgets those another server no
// longer repeats, until ctx ends.
func (h *WSHub) KeepPresence(ctx context.Context) {
	ticker := time.NewTicker(presenceEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			h.sayWhoIsHere()
			h.presenceChanged(h.remote.drop(func(_ remoteUser, e remoteEntry) bool {
				return now.Sub(e.seen) > presenceForgotten
			}))
		}
	}
}

func (h *WSHub) relay(m liveMessage) {
	if h.cluster.HasPeers() {
		h.cluster.Tell(liveChannel, m)
	}
}

func (h *WSHub) sharePresence(tenantID, companyID string, p UserPresence, gone bool) {
	h.tellPresence(presenceMessage{TenantID: tenantID, CompanyID: companyID, User: p, Gone: gone})
}

func (h *WSHub) shareDocPresence(tenantID, companyID, docID string, p PresencePeer, gone bool) {
	h.tellPresence(presenceMessage{
		TenantID: tenantID, CompanyID: companyID, DocID: docID, Gone: gone,
		User: UserPresence{UserID: p.UserID, Name: p.Name, Color: p.Color},
	})
}

func (h *WSHub) tellPresence(batch ...presenceMessage) {
	if !h.cluster.HasPeers() {
		return
	}
	var ready []presenceMessage
	size := 0
	for _, m := range batch {
		raw, err := json.Marshal(m)
		if err == nil && len(raw) > cluster.MaxPayload {
			// Better shown without a picture than not at all.
			m.User.Avatar, m.User.CurrentPage = "", ""
			raw, err = json.Marshal(m)
		}
		if err != nil {
			continue
		}
		if size+len(raw) > cluster.MaxPayload {
			h.cluster.Tell(presenceChannel, ready)
			ready, size = nil, 0
		}
		ready, size = append(ready, m), size+len(raw)+1
	}
	if len(ready) > 0 {
		h.cluster.Tell(presenceChannel, ready)
	}
}

func (h *WSHub) sayWhoIsHere() {
	if !h.cluster.HasPeers() {
		return
	}
	var all []presenceMessage
	h.tenantPresenceStore.Range(func(key, value any) bool {
		k, _ := key.(string)
		users, _ := value.(map[string]UserPresence)
		tenantID, companyID, _ := strings.Cut(k, "\x00")
		for _, u := range users {
			all = append(all, presenceMessage{TenantID: tenantID, CompanyID: companyID, User: u})
		}
		return true
	})
	h.docPresenceStore.Range(func(key, value any) bool {
		k, _ := key.(string)
		peers, _ := value.(map[string]PresencePeer)
		parts := strings.SplitN(k, "\x00", 3)
		if len(parts) != 3 {
			return true
		}
		for _, p := range peers {
			all = append(all, presenceMessage{
				TenantID: parts[0], CompanyID: parts[1], DocID: parts[2],
				User: UserPresence{UserID: p.UserID, Name: p.Name, Color: p.Color},
			})
		}
		return true
	})
	h.tellPresence(all...)
}

func (h *WSHub) presenceChanged(scopes []presenceScope) {
	for _, s := range scopes {
		if s.docID != "" {
			h.BroadcastDocPresence(s.tenantID, s.companyID, s.docID, h.docPeersSnapshot(s.tenantID, s.companyID, s.docID))
			continue
		}
		h.broadcastPresenceUsers(s.tenantID, s.companyID, h.tenantPresenceSnapshot(s.tenantID, s.companyID))
	}
}

// in lists who is online elsewhere in scope, each person once.
func (r *remotePresence) in(scope presenceScope) []remoteEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	newest := map[string]remoteEntry{}
	for u, e := range r.byScope[scope] {
		if known, ok := newest[u.userID]; !ok || known.User.LastSeenAt.Before(e.User.LastSeenAt) {
			newest[u.userID] = e
		}
	}
	out := make([]remoteEntry, 0, len(newest))
	for _, e := range newest {
		out = append(out, e)
	}
	return out
}

// apply records what a server said and returns the scopes that look different.
func (r *remotePresence) apply(peer string, batch []presenceMessage, now time.Time) []presenceScope {
	r.mu.Lock()
	defer r.mu.Unlock()
	changed := map[presenceScope]struct{}{}
	for _, m := range batch {
		if tenant.SanitizeID(m.TenantID) == "" || m.User.UserID == "" {
			continue
		}
		scope, who := m.scope(), remoteUser{peer, m.User.UserID}
		before, known := r.byScope[scope][who]
		if m.Gone {
			if known {
				r.removeLocked(scope, who)
				changed[scope] = struct{}{}
			}
			continue
		}
		if r.byScope == nil {
			r.byScope = map[presenceScope]map[remoteUser]remoteEntry{}
		}
		if r.byScope[scope] == nil {
			r.byScope[scope] = map[remoteUser]remoteEntry{}
		}
		r.byScope[scope][who] = remoteEntry{presenceMessage: m, seen: now}
		if !known || before.User != m.User {
			changed[scope] = struct{}{}
		}
	}
	return scopesOf(changed)
}

func (r *remotePresence) drop(which func(remoteUser, remoteEntry) bool) []presenceScope {
	r.mu.Lock()
	defer r.mu.Unlock()
	changed := map[presenceScope]struct{}{}
	for scope, users := range r.byScope {
		for who, e := range users {
			if which(who, e) {
				r.removeLocked(scope, who)
				changed[scope] = struct{}{}
			}
		}
	}
	return scopesOf(changed)
}

func (r *remotePresence) removeLocked(scope presenceScope, who remoteUser) {
	delete(r.byScope[scope], who)
	if len(r.byScope[scope]) == 0 {
		delete(r.byScope, scope)
	}
}

func scopesOf(set map[presenceScope]struct{}) []presenceScope {
	out := make([]presenceScope, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	return out
}
