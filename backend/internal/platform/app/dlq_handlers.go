package app

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// deadLetterQueue is the event outbox's dead-letter store: events whose
// subscribers kept failing until the retry budget ran out.
type deadLetterQueue interface {
	ListDeadLetters(ctx context.Context, limit int, unackedOnly bool) ([]outbox.DeadLetterRow, error)
	ReplayDeadLetter(ctx context.Context, deadID string) error
	AcknowledgeDeadLetter(ctx context.Context, deadID string) (bool, error)
}

// deadLetterHandler serves the operator's dead-letter endpoints. It works on
// the queue the server really fills (the outbox), and it never removes an
// event: a replay puts it back in the outbox, where the poller delivers it
// through the same subscribers as any event and returns it to this list if it
// fails again; "discard" only marks it handled.
type deadLetterHandler struct {
	queue deadLetterQueue
}

type deadLetterEntry struct {
	ID            string `json:"id"`
	EventID       string `json:"event_id"`
	EventType     string `json:"event_type"`
	TenantID      string `json:"tenant_id"`
	FailedAt      string `json:"failed_at"`
	FailureReason string `json:"failure_reason"`
}

func (h *deadLetterHandler) ready(w http.ResponseWriter, r *http.Request) bool {
	if h == nil || h.queue == nil {
		platformhttp.RespondError(w, r, apperr.ServiceUnavailable("dead-letter queue is not configured"))
		return false
	}
	return true
}

func (h *deadLetterHandler) handleList(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	limit := 50
	if v := strings.TrimSpace(r.URL.Query().Get("limit")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 500 {
			platformhttp.RespondError(w, r, apperr.BadRequest("limit must be between 1 and 500"))
			return
		}
		limit = n
	}
	rows, err := h.queue.ListDeadLetters(r.Context(), limit, true)
	if err != nil {
		platformhttp.RespondError(w, r, apperr.Internal("could not read the dead-letter queue", err))
		return
	}
	// The payload stays on the server: it is the event's record, and the
	// operator needs what failed and why, not the record.
	entries := make([]deadLetterEntry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, deadLetterEntry{
			ID: row.ID, EventID: row.SourceID, EventType: row.EventType, TenantID: row.TenantID,
			FailedAt: row.FailedAt.UTC().Format("2006-01-02T15:04:05Z"), FailureReason: row.FailureReason,
		})
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

func (h *deadLetterHandler) handleReplay(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if !isUUIDLike(id) {
		platformhttp.RespondError(w, r, apperr.NotFound("DeadLetter", id))
		return
	}
	if err := h.queue.ReplayDeadLetter(r.Context(), id); err != nil {
		if strings.Contains(err.Error(), "not found or already acknowledged") {
			platformhttp.RespondError(w, r, apperr.NotFound("DeadLetter", id))
			return
		}
		platformhttp.RespondError(w, r, apperr.Internal("could not replay the event", err))
		return
	}
	// 202: the event is queued again; its delivery happens on the next poll.
	platformhttp.RespondJSON(w, http.StatusAccepted, map[string]any{"replayed": true, "id": id})
}

func (h *deadLetterHandler) handleDiscard(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if !isUUIDLike(id) {
		platformhttp.RespondError(w, r, apperr.NotFound("DeadLetter", id))
		return
	}
	found, err := h.queue.AcknowledgeDeadLetter(r.Context(), id)
	if err != nil {
		platformhttp.RespondError(w, r, apperr.Internal("could not update the dead-letter queue", err))
		return
	}
	if !found {
		platformhttp.RespondError(w, r, apperr.NotFound("DeadLetter", id))
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"discarded": true, "id": id})
}

// isUUIDLike keeps a malformed id from reaching a uuid column as a cast error.
func isUUIDLike(id string) bool {
	if len(id) != 36 {
		return false
	}
	for i, c := range id {
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F'):
		default:
			return false
		}
	}
	return true
}

// mountDeadLetterRoutes registers the platform operator's dead-letter
// endpoints. Mount the router at /api/v1/platform/dlq (not /api/v1/platform) so
// tenant banner routes (/platform/incidents|maintenance|alerts) are not shadowed.
func mountDeadLetterRoutes(r chi.Router, queue deadLetterQueue) {
	h := &deadLetterHandler{queue: queue}
	r.Get("/", h.handleList)
	r.Post("/{id}/replay", h.handleReplay)
	r.Delete("/{id}", h.handleDiscard)
}
