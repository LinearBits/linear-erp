package http

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const (
	maxJoinedDocsPerClient = 16
	maxDocIDLength         = 128
)

func logWSDebug(ctx context.Context, event string, err error) {
	logging.InfraEvent(ctx, slog.LevelDebug, event, logging.ErrorAttr(err))
}

func (c *WSClient) readPump(conn *websocket.Conn) {
	ctx := c.context()
	// Documents this connection joined; a connection that drops without
	// doc_leave must not stay listed as a viewer.
	joinedDocs := map[string]struct{}{}
	defer func() {
		if r := recover(); r != nil {
			logging.InfraEvent(
				ctx, slog.LevelError, "ws.read_pump.panic",
				slog.Any("recover", r),
			)
		}
		for docID := range joinedDocs {
			c.hub.LeaveDoc(c.tenantID, c.companyID, docID, c.userID)
		}
		// Remove the user's presence and notify all company-scoped clients on disconnect.
		c.hub.RemoveUser(c.tenantID, c.companyID, c.userID)
		select {
		case c.hub.unregister <- c:
		case <-c.done:
		case <-c.hub.stoppedCh():
		}
		conn.Close() // #nosec G104
	}()

	conn.SetReadLimit(maxMessageSize)
	if err := conn.SetReadDeadline(time.Now().Add(pongWait)); err != nil {
		logWSDebug(ctx, "ws.deadline.read_set_failed", err)
	}
	conn.SetPongHandler(func(string) error {
		if err := conn.SetReadDeadline(time.Now().Add(pongWait)); err != nil {
			logWSDebug(ctx, "ws.deadline.read_refresh_failed", err)
		}
		return nil
	})

	for {
		_, message, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				logWSDebug(ctx, "ws.read.error", err)
			}
			break
		}

		var msg WSMessage
		if err := json.Unmarshal(message, &msg); err != nil {
			// Log at debug level — malformed client messages are common but not
			// actionable by on-call. Logging gives visibility without alert noise.
			logWSDebug(ctx, "ws.message.parse_failed", err)
			continue
		}

		if msg.Type == "ping" {
			response, err := json.Marshal(WSMessage{
				Type:      "pong",
				Timestamp: time.Now(),
			})
			if err != nil {
				logging.InfraEvent(
					ctx, slog.LevelWarn, "ws.pong.marshal_failed",
					logging.ErrorAttr(err),
				)
			} else {
				c.safeSend(response)
			}
			continue
		}

		if msg.Type == "doc_join" || msg.Type == "doc_leave" {
			data := wsMessageDataMapWithContext(ctx, msg)
			if data != nil {
				docID := wsStringField(data["doc_id"])
				if docID != "" && len(docID) <= maxDocIDLength {
					if msg.Type == "doc_join" {
						if _, already := joinedDocs[docID]; !already && len(joinedDocs) >= maxJoinedDocsPerClient {
							logging.InfraEvent(ctx, slog.LevelDebug, "ws.doc_join.limit_reached",
								slog.String("user_id", c.userID),
								slog.Int("limit", maxJoinedDocsPerClient))
							continue
						}
						peer := PresencePeer{
							UserID: c.userID,
							Name:   wsStringField(data["name"]),
							Color:  wsStringField(data["color"]),
						}
						c.hub.JoinDoc(c.tenantID, c.companyID, docID, peer)
						joinedDocs[docID] = struct{}{}
					} else {
						c.hub.LeaveDoc(c.tenantID, c.companyID, docID, c.userID)
						delete(joinedDocs, docID)
					}
				}
			}
			continue
		}

		// presence_track: client reports its current state (name, avatar, color, current_page).
		// The authoritative user_id always comes from the authenticated connection (c.userID).
		if msg.Type == "presence_track" {
			data := wsMessageDataMapWithContext(ctx, msg)
			if data != nil {
				peer := UserPresence{
					Name:        wsStringField(data["name"]),
					Avatar:      wsStringField(data["avatar"]),
					Color:       wsStringField(data["color"]),
					CurrentPage: wsStringField(data["current_page"]),
				}
				c.hub.TrackUser(c.tenantID, c.companyID, c.userID, peer)
			}
			continue
		}

		if !wsMessageMatchesClient(msg, c) {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "ws.message.tenant_mismatch",
				slog.String("type", msg.Type),
				slog.String("client_tenant", c.tenantID),
				slog.String("client_company", c.companyID),
			)
			continue
		}
	}
}

func (c *WSClient) writePump(conn *websocket.Conn) {
	ctx := c.context()
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		if r := recover(); r != nil {
			logging.InfraEvent(
				ctx, slog.LevelError, "ws.write_pump.panic",
				slog.Any("recover", r),
			)
		}
		ticker.Stop()
		conn.Close() // #nosec G104
	}()

	for {
		select {
		case message, ok := <-c.send:
			if err := conn.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
				logWSDebug(ctx, "ws.deadline.write_set_failed", err)
			}
			if !ok {
				_ = conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			w, err := conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			if _, err := w.Write(message); err != nil {
				logWSDebug(ctx, "ws.write.failed", err)
				return
			}

			// Drain any additional pending messages in a non-blocking loop.
			// Using a select with default avoids the TOCTOU race of snapshotting
			// len(c.send) and then reading that many items.
		drainLoop:
			for {
				select {
				case msg, ok := <-c.send:
					if !ok {
						return
					}
					if _, err := w.Write([]byte{'\n'}); err != nil {
						return
					}
					if _, err := w.Write(msg); err != nil {
						return
					}
				default:
					break drainLoop
				}
			}

			if err := w.Close(); err != nil {
				return
			}

		case <-ticker.C:
			if err := conn.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
				logWSDebug(ctx, "ws.deadline.ping_set_failed", err)
			}
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}

		case <-c.done:
			return
		}
	}
}

func (c *WSClient) context() context.Context {
	if c.ctx != nil {
		return c.ctx
	}
	return logging.RootContext("ws", "client")
}

func wsStringField(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case json.Number:
		return strings.TrimSpace(t.String())
	default:
		return ""
	}
}

func wsMessageDataMap(msg WSMessage) map[string]any {
	return wsMessageDataMapWithContext(logging.RootContext("ws", "message"), msg)
}

func wsMessageDataMapWithContext(ctx context.Context, msg WSMessage) map[string]any {
	if msg.Data == nil {
		return nil
	}
	if m, ok := msg.Data.(map[string]any); ok {
		return m
	}
	raw, err := json.Marshal(msg.Data)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "ws.message.data_marshal_failed",
			slog.String("type", msg.Type),
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "http.wsMessageDataMap"),
			slog.String(logging.FieldFailureStep, "marshal"),
		)
		return nil
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal(trimmed, &out); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "ws.message.data_unmarshal_failed",
			slog.String("type", msg.Type),
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "http.wsMessageDataMap"),
			slog.String(logging.FieldFailureStep, "unmarshal"),
		)
		return nil
	}
	return out
}

// wsMessageMatchesClient rejects inbound messages whose tenant/company/topic scope
// does not match the authenticated WebSocket client (defense-in-depth).
func wsMessageMatchesClient(msg WSMessage, client *WSClient) bool {
	if client == nil {
		return false
	}
	data := wsMessageDataMapWithContext(client.context(), msg)
	if data == nil {
		return true
	}
	if msgTenant := wsStringField(data["tenant_id"]); msgTenant != "" && client.tenantID != "" && msgTenant != client.tenantID {
		return false
	}
	if msgCompany := wsStringField(data["company_id"]); msgCompany != "" && client.companyID != "" && msgCompany != client.companyID {
		return false
	}
	if topic := wsStringField(data["topic"]); topic != "" && client.tenantID != "" {
		if strings.HasPrefix(topic, "tenant:") {
			rest := strings.TrimPrefix(topic, "tenant:")
			topicTenant := strings.TrimSpace(strings.SplitN(rest, ":", 2)[0])
			if topicTenant != "" && topicTenant != client.tenantID {
				return false
			}
		}
	}
	return true
}
