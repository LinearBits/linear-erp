package service

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	ticketstypes "github.com/LinearBits/linear-erp/internal/modules/tickets/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// outbox keeps the events it is given.
type outbox struct{ told []events.Event }

func (o *outbox) Enqueue(_ context.Context, event events.Event) error {
	o.told = append(o.told, event)
	return nil
}

// written answers every statement with the row it wrote, or with none.
type written struct {
	db.Pool
	row map[string]any
}

func (w *written) QueryRow(context.Context, string, ...any) pgx.Row { return w }

func (w *written) Scan(dest ...any) error {
	if w.row == nil {
		return pgx.ErrNoRows
	}
	*dest[0].(*map[string]any) = w.row
	return nil
}

func TestRepliesAreToldOf(t *testing.T) {
	deps, _ := depstest.Stored(t, "Customer")
	box, rows := &outbox{}, &written{}
	deps.Outbox, deps.DB = box, rows
	for _, entity := range []string{ticketstypes.EntityTicket, ticketstypes.EntityTicketComment} {
		crud.Register(entity, crud.NewEntityService(entity, "tickets", deps))
	}
	svc := New(deps)
	told := func(row map[string]any, do func() error) []events.Event {
		t.Helper()
		box.told, rows.row = nil, row
		if err := do(); err != nil {
			t.Fatal(err)
		}
		return box.told
	}
	reply := func() error {
		return svc.RecordReply(asUser("u"), map[string]any{"id": "c", "ticket_id": "t", "body": "We are on it"})
	}
	first := told(map[string]any{"id": "t", "reply_count": 1.0, "first_response_at": "2026-12-27T10:00:00Z"}, reply)
	if len(first) != 1 || first[0].Type != events.EntityUpdated || first[0].EntityID != "t" || first[0].Payload["first_response_at"] == nil {
		t.Fatalf("the first answer: told %v", first)
	}
	if again := told(map[string]any{"id": "t", "reply_count": 2.0}, reply); len(again) != 0 {
		t.Fatalf("the second answer: told %v of the ticket", again)
	}
	if other := told(nil, reply); len(other) != 0 {
		t.Fatalf("a ticket answered elsewhere: told %v", other)
	}

	failed := told(map[string]any{"id": "c", "ticket_id": "t", "email_status": "failed", "email_error": "No such mailbox"}, func() error {
		return svc.replySettled(asUser(""), mailqueue.Stored{EntityID: "c"}, mailqueue.Outcome{Status: mailqueue.StatusFailed, Reason: "No such mailbox"})
	})
	if len(failed) != 1 || failed[0].Payload["entity_type"] != ticketstypes.EntityTicketComment || failed[0].EntityID != "c" ||
		failed[0].Payload["email_status"] != "failed" || failed[0].Payload["ticket_id"] != "t" {
		t.Fatalf("a reply that did not arrive: told %v", failed)
	}
}
