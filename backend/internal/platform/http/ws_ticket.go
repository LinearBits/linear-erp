package http

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"strings"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
)

const (
	wsTicketTTL     = 30 * time.Second
	wsTicketPurpose = "ws-ticket"
	wsTicketTimeout = 3 * time.Second
)

// IssueWSTicket stores jwt behind a one-time opaque ticket. The WebSocket
// handshake sends the ticket in Sec-WebSocket-Protocol instead of the JWT.
func IssueWSTicket(jwt string) (string, time.Time) {
	ctx, cancel := context.WithTimeout(logging.RootContext("http", "ws_ticket"), wsTicketTimeout)
	defer cancel()
	failed := func(step string, err error) (string, time.Time) {
		logging.InfraEvent(ctx, slog.LevelError, "http.ws_ticket.issue_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "http.IssueWSTicket"),
			slog.String(logging.FieldFailureStep, step),
		)
		return "", time.Time{}
	}
	secret := make([]byte, secretbox.KeySize)
	if _, err := rand.Read(secret); err != nil {
		return failed("rand", err)
	}
	id := hex.EncodeToString(secret)
	sealed, err := secretbox.New(secret, wsTicketPurpose).Seal(jwt, "")
	if err != nil {
		return failed("seal", err)
	}
	exp := time.Now().Add(wsTicketTTL)
	if err := currentWSTicketStore().Put(ctx, wsTicketHash(id), sealed, exp); err != nil {
		return failed("store", err)
	}
	return id, exp
}

// ConsumeWSTicket returns the JWT for a live ticket and deletes it.
func ConsumeWSTicket(id string) (string, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	secret, err := hex.DecodeString(id)
	if err != nil || len(secret) != secretbox.KeySize {
		return "", false
	}
	ctx, cancel := context.WithTimeout(logging.RootContext("http", "ws_ticket"), wsTicketTimeout)
	defer cancel()
	sealed, err := currentWSTicketStore().Take(ctx, wsTicketHash(id))
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "http.ws_ticket.take_failed", logging.ErrorAttr(err))
		return "", false
	}
	if sealed == "" {
		return "", false
	}
	jwt, err := secretbox.New(secret, wsTicketPurpose).Open(sealed, "")
	if err != nil || jwt == "" {
		return "", false
	}
	return jwt, true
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
