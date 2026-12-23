package http

import (
	"encoding/json"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// UserPresence represents a connected user's tracked state within a tenant.
// Mirrors the Supabase Presence payload shape: the client sends name/avatar/color/current_page;
// the server authoritative user_id comes from the authenticated WSClient (never from the message).
type UserPresence struct {
	UserID      string    `json:"user_id"`
	Name        string    `json:"name,omitempty"`
	Avatar      string    `json:"avatar,omitempty"`
	Color       string    `json:"color,omitempty"`
	CurrentPage string    `json:"current_page,omitempty"`
	ConnectedAt time.Time `json:"connected_at"`
	LastSeenAt  time.Time `json:"last_seen_at"`
}

// presenceScopeKey isolates user presence by both tenant and company so online
// users and current_page metadata never leak across companies within a tenant.
func presenceScopeKey(tenantID, companyID string) string {
	return tenantID + "\x00" + companyID
}

// tenantPresenceSnapshot returns a slice of all currently-tracked users for a (tenant, company).
func (h *WSHub) tenantPresenceSnapshot(tenantID, companyID string) []UserPresence {
	m := map[string]UserPresence{}
	if raw, ok := h.tenantPresenceStore.Load(presenceScopeKey(tenantID, companyID)); ok {
		if here, ok := raw.(map[string]UserPresence); ok {
			m = here
		}
	}
	var out []UserPresence
	for _, p := range m {
		out = append(out, p)
	}
	for _, p := range h.remote.in(presenceScope{tenantID: tenantID, companyID: companyID}) {
		if _, here := m[p.User.UserID]; !here {
			out = append(out, p.User)
		}
	}
	return out
}

// TrackUser upserts a user's presence state for a (tenant, company) and broadcasts the updated list.
// ConnectedAt is preserved from any existing entry so repeated presence_track calls
// (e.g. on page navigation) do not reset the session start time.
func (h *WSHub) TrackUser(tenantID, companyID, userID string, p UserPresence) {
	now := time.Now()
	p.UserID = userID
	p.LastSeenAt = now
	key := presenceScopeKey(tenantID, companyID)

	h.presenceMu.Lock()
	var m map[string]UserPresence
	if raw, ok := h.tenantPresenceStore.Load(key); ok {
		if existing, ok := raw.(map[string]UserPresence); ok {
			m = existing
		}
	}

	// Preserve the original ConnectedAt timestamp across presence_track updates.
	if existing, found := m[userID]; found && !existing.ConnectedAt.IsZero() {
		p.ConnectedAt = existing.ConnectedAt
	} else {
		p.ConnectedAt = now
	}

	updated := make(map[string]UserPresence, len(m)+1)
	for k, v := range m {
		updated[k] = v
	}
	updated[userID] = p
	h.tenantPresenceStore.Store(key, updated)
	h.presenceMu.Unlock()

	h.broadcastPresenceUsers(tenantID, companyID, h.tenantPresenceSnapshot(tenantID, companyID))
	h.sharePresence(tenantID, companyID, p, false)
}

// RemoveUser removes a user's presence state for a (tenant, company) and broadcasts the updated list.
func (h *WSHub) RemoveUser(tenantID, companyID, userID string) {
	key := presenceScopeKey(tenantID, companyID)
	h.presenceMu.Lock()
	raw, ok := h.tenantPresenceStore.Load(key)
	if !ok {
		h.presenceMu.Unlock()
		return
	}
	m, ok := raw.(map[string]UserPresence)
	if !ok {
		h.presenceMu.Unlock()
		return
	}
	if _, exists := m[userID]; !exists {
		h.presenceMu.Unlock()
		return
	}

	updated := make(map[string]UserPresence, len(m))
	for k, v := range m {
		if k != userID {
			updated[k] = v
		}
	}
	if len(updated) == 0 {
		h.tenantPresenceStore.Delete(key)
	} else {
		h.tenantPresenceStore.Store(key, updated)
	}
	h.presenceMu.Unlock()

	h.broadcastPresenceUsers(tenantID, companyID, h.tenantPresenceSnapshot(tenantID, companyID))
	h.sharePresence(tenantID, companyID, UserPresence{UserID: userID}, true)
}

func (h *WSHub) broadcastPresenceUsers(tenantID, companyID string, users []UserPresence) {
	if users == nil {
		users = []UserPresence{}
	}
	h.broadcastToCompanyScope(tenantID, companyID, WSMessage{
		Type: "presence_sync",
		Data: map[string]any{
			"users": users,
		},
		Timestamp: time.Now(),
	})
}

// SendPresenceSyncToClient sends the current presence snapshot directly to a single client.
// Called immediately after a new client registers so they see who is already online.
func (h *WSHub) SendPresenceSyncToClient(client *WSClient) {
	users := h.tenantPresenceSnapshot(client.tenantID, client.companyID)
	if users == nil {
		users = []UserPresence{}
	}
	msg := WSMessage{
		Type: "presence_sync",
		Data: map[string]any{
			"users": users,
		},
		Timestamp: time.Now(),
	}
	data, err := json.Marshal(msg)
	if err != nil {
		logging.InfraEvent(
			client.ctx, slog.LevelWarn, "ws.presence.unicast_marshal_failed",
			logging.ErrorAttr(err),
		)
		return
	}
	client.safeSend(data)
}
