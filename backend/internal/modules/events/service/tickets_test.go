package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// A cancelled event's unused tickets are voided with it, so none admits
// anyone; used tickets and other events' tickets are left alone.
func TestCancelEventVoidsItsUnusedTickets(t *testing.T) {
	deps, repo := depstest.Stored(t, "Event", map[string]any{
		"id": "e-1", "name": "Annual Summit", "starts_at": "2026-08-01T10:00:00Z", "status": "published",
	})
	repo.Seed(issuedTicketEntity,
		map[string]any{"id": "t-sold", "event_id": "e-1", "status": "issued"},
		map[string]any{"id": "t-used", "event_id": "e-1", "status": "checked_in"},
		map[string]any{"id": "t-other", "event_id": "e-2", "status": "issued"},
	)
	reg := functions.NewRegistry()
	RegisterFunctions(reg, New(deps))
	raw, _ := json.Marshal(map[string]any{"id": "e-1", "reason": "Venue flooded"})
	if _, err := reg.Dispatch(context.Background(), "cancelEvent", raw); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	voided := func(id string) bool {
		rows, _, err := repo.List(context.Background(), issuedTicketEntity, map[string]any{"id": id}, 1, 0)
		if err != nil || len(rows) != 1 {
			t.Fatalf("ticket %s: rows=%v err=%v", id, rows, err)
		}
		return rows[0]["voided_at"] != nil
	}
	if !voided("t-sold") {
		t.Fatal("the unused ticket of the cancelled event was not voided")
	}
	if voided("t-used") || voided("t-other") {
		t.Fatal("a used ticket or another event's ticket was voided")
	}
}
