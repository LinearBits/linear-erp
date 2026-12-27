package personaldata

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

const entityPrivacyRequest = "PrivacyRequest"

// facts are what an event says about a request. The person's name and the note
// stay out: an event is kept longer than an erasure may take.
func (r Request) facts() map[string]any {
	return map[string]any{
		"id": r.ID, "kind": r.Kind, "status": r.Status, "person_kind": string(r.PersonKind), "person_id": r.PersonID,
		"received_on": r.ReceivedOn, "due_on": r.DueOn, "requested_by_id": r.RequestedByID,
	}
}

func announceCreated(ctx context.Context, r Request) error {
	return crud.PublishCreated(ctx, entityPrivacyRequest, r.ID, r.facts())
}

func announceDecided(ctx context.Context, before Request, status string) error {
	after := before
	after.Status = status
	return crud.PublishStatusChange(ctx, entityPrivacyRequest, before.ID, before.facts(), after.facts())
}
