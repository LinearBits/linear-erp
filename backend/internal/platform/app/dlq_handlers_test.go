package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
)

type fakeDeadLetters struct {
	rows     []outbox.DeadLetterRow
	replayed []string
	acked    []string
	replay   error
}

func (f *fakeDeadLetters) ListDeadLetters(_ context.Context, limit int, unackedOnly bool) ([]outbox.DeadLetterRow, error) {
	if !unackedOnly {
		return nil, errors.New("the operator list shows open entries only")
	}
	if limit < len(f.rows) {
		return f.rows[:limit], nil
	}
	return f.rows, nil
}

func (f *fakeDeadLetters) ReplayDeadLetter(_ context.Context, id string) error {
	if f.replay != nil {
		return f.replay
	}
	f.replayed = append(f.replayed, id)
	return nil
}

func (f *fakeDeadLetters) AcknowledgeDeadLetter(_ context.Context, id string) (bool, error) {
	for _, row := range f.rows {
		if row.ID == id {
			f.acked = append(f.acked, id)
			return true, nil
		}
	}
	return false, nil
}

func dlqRequest(queue deadLetterQueue, method, path string) *httptest.ResponseRecorder {
	r := chi.NewRouter()
	r.Route("/dlq", func(r chi.Router) { mountDeadLetterRoutes(r, queue) })
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

const deadID = "0b5d9f0e-1c2d-4e3f-8a9b-0c1d2e3f4a5b"

func TestDeadLetterRoutesWorkOnTheOutboxQueue(t *testing.T) {
	queue := &fakeDeadLetters{rows: []outbox.DeadLetterRow{{
		ID: deadID, SourceID: "11111111-1111-4111-8111-111111111111", EventType: "sale.created",
		TenantID: "t1", PayloadJSON: []byte(`{"customer":"private"}`),
		FailedAt: time.Date(2026, 10, 12, 9, 30, 0, 0, time.UTC), FailureReason: "webhooks.delivery: timeout",
	}}}

	list := dlqRequest(queue, http.MethodGet, "/dlq/")
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"event_type":"sale.created"`) ||
		!strings.Contains(list.Body.String(), "webhooks.delivery: timeout") {
		t.Fatalf("list: %d %s", list.Code, list.Body.String())
	}
	if strings.Contains(list.Body.String(), "private") {
		t.Fatalf("the list must not return event payloads: %s", list.Body.String())
	}
	if rec := dlqRequest(queue, http.MethodGet, "/dlq/?limit=0"); rec.Code != http.StatusBadRequest {
		t.Fatalf("limit=0: %d", rec.Code)
	}

	replay := dlqRequest(queue, http.MethodPost, "/dlq/"+deadID+"/replay")
	if replay.Code != http.StatusAccepted || len(queue.replayed) != 1 || queue.replayed[0] != deadID {
		t.Fatalf("replay: %d %s replayed=%v", replay.Code, replay.Body.String(), queue.replayed)
	}
	// Replaying acknowledges inside the outbox, together with re-queueing: the
	// handler itself removes nothing.
	if len(queue.acked) != 0 {
		t.Fatalf("replay must not discard the entry: %v", queue.acked)
	}

	discard := dlqRequest(queue, http.MethodDelete, "/dlq/"+deadID)
	if discard.Code != http.StatusOK || len(queue.acked) != 1 {
		t.Fatalf("discard: %d acked=%v", discard.Code, queue.acked)
	}
}

func TestDeadLetterRoutesRefuseWhatTheyCannotDo(t *testing.T) {
	queue := &fakeDeadLetters{replay: errors.New("dead-letter x not found or already acknowledged")}
	if rec := dlqRequest(queue, http.MethodPost, "/dlq/"+deadID+"/replay"); rec.Code != http.StatusNotFound {
		t.Fatalf("replay of a handled entry: %d", rec.Code)
	}
	if rec := dlqRequest(queue, http.MethodDelete, "/dlq/"+deadID); rec.Code != http.StatusNotFound {
		t.Fatalf("discard of an unknown entry: %d", rec.Code)
	}
	for _, bad := range []string{"not-a-uuid", "1%27%20or%201=1"} {
		if rec := dlqRequest(queue, http.MethodPost, "/dlq/"+bad+"/replay"); rec.Code != http.StatusNotFound {
			t.Fatalf("replay %q: %d", bad, rec.Code)
		}
		if rec := dlqRequest(queue, http.MethodDelete, "/dlq/"+bad); rec.Code != http.StatusNotFound {
			t.Fatalf("discard %q: %d", bad, rec.Code)
		}
	}
	queue.replay = errors.New("connection refused")
	if rec := dlqRequest(queue, http.MethodPost, "/dlq/"+deadID+"/replay"); rec.Code != http.StatusInternalServerError {
		t.Fatalf("a failed replay must say so: %d", rec.Code)
	}
	if rec := dlqRequest(nil, http.MethodGet, "/dlq/"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("no queue: %d", rec.Code)
	}
}
