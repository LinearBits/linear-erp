package http

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const wsTicketTTL = 30 * time.Second

type wsTicket struct {
	jwt string
	exp time.Time
}

var wsTicketBox = struct {
	mu sync.Mutex
	m  map[string]wsTicket
}{m: map[string]wsTicket{}}

// IssueWSTicket stores jwt behind a one-time opaque ticket. The WebSocket
// handshake sends the ticket in Sec-WebSocket-Protocol instead of the JWT.
func IssueWSTicket(jwt string) (string, time.Time) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		logging.InfraEvent(
			logging.RootContext("http", "ws_ticket"),
			slog.LevelError,
			"http.ws_ticket.rand_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "http.IssueWSTicket"),
		)
		return "", time.Time{}
	}
	id := hex.EncodeToString(buf)
	exp := time.Now().Add(wsTicketTTL)
	wsTicketBox.mu.Lock()
	defer wsTicketBox.mu.Unlock()
	now := time.Now()
	for k, v := range wsTicketBox.m {
		if now.After(v.exp) {
			delete(wsTicketBox.m, k)
		}
	}
	wsTicketBox.m[id] = wsTicket{jwt: jwt, exp: exp}
	return id, exp
}

// ConsumeWSTicket returns the JWT for a live ticket and deletes it.
func ConsumeWSTicket(id string) (string, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return "", false
	}
	wsTicketBox.mu.Lock()
	defer wsTicketBox.mu.Unlock()
	t, ok := wsTicketBox.m[id]
	if !ok {
		return "", false
	}
	delete(wsTicketBox.m, id)
	if time.Now().After(t.exp) || t.jwt == "" {
		return "", false
	}
	return t.jwt, true
}

// RedactWSProtocol clears Sec-WebSocket-Protocol so access logs cannot keep the JWT or ticket.
func RedactWSProtocol(r *http.Request) {
	if r == nil {
		return
	}
	if r.Header.Get("Sec-WebSocket-Protocol") != "" {
		r.Header.Set("Sec-WebSocket-Protocol", "redacted")
	}
}

// HandleIssueWSTicket is POST for an authenticated caller. The bearer token
// becomes a 30-second single-use WebSocket ticket.
func HandleIssueWSTicket(w http.ResponseWriter, r *http.Request) {
	const prefix = "Bearer "
	header := r.Header.Get("Authorization")
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		RespondError(w, r, apperr.Unauthorized("missing authorization token"))
		return
	}
	raw := strings.TrimSpace(header[len(prefix):])
	if raw == "" {
		RespondError(w, r, apperr.Unauthorized("missing authorization token"))
		return
	}
	ticket, exp := IssueWSTicket(raw)
	if ticket == "" {
		RespondError(w, r, apperr.ServiceUnavailable("could not issue a websocket ticket"))
		return
	}
	RespondJSON(w, http.StatusOK, map[string]any{
		"ticket":     ticket,
		"expires_at": exp.UTC().Format(time.RFC3339),
	})
}
