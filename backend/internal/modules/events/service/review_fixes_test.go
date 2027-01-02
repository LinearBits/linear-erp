package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestValidateEventSessionRejectsInactiveParentEvents(t *testing.T) {
	own := func(row map[string]any) map[string]any {
		row["tenant_id"], row["company_id"] = "t-1", "c-1"
		return row
	}
	deps, repo := depstest.Stored(t, "Event",
		own(map[string]any{"id": "ev-live", "name": "Live", "status": "active", "starts_at": "2027-01-10T10:00:00Z"}),
		own(map[string]any{"id": "ev-arch", "name": "Archived", "status": "active", "archived": true, "starts_at": "2027-01-10T10:00:00Z"}),
		own(map[string]any{"id": "ev-void", "name": "Void", "status": "voided", "voided": true, "starts_at": "2027-01-10T10:00:00Z"}),
		own(map[string]any{"id": "ev-cancel", "name": "Cancelled", "status": "cancelled", "starts_at": "2027-01-10T10:00:00Z"}),
		own(map[string]any{"id": "ev-done", "name": "Done", "status": "completed", "starts_at": "2027-01-10T10:00:00Z"}),
	)
	repo.Seed("EventSession", own(map[string]any{
		"id": "s-1", "event_id": "ev-arch", "name": "Existing", "starts_at": "2027-01-10T10:00:00Z", "ends_at": "2027-01-10T11:00:00Z",
	}))
	svc := New(deps)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1"})

	if err := svc.ValidateEventSessionCreate(ctx, map[string]any{
		"event_id": "ev-live", "name": "Keynote", "starts_at": "2027-01-10T10:00:00Z", "ends_at": "2027-01-10T11:00:00Z",
	}); err != nil {
		t.Fatalf("create on live event: %v", err)
	}
	for _, ev := range []string{"ev-arch", "ev-void", "ev-cancel", "ev-done"} {
		err := svc.ValidateEventSessionCreate(ctx, map[string]any{
			"event_id": ev, "name": "Bad", "starts_at": "2027-01-10T10:00:00Z", "ends_at": "2027-01-10T11:00:00Z",
		})
		if err == nil || (!strings.Contains(strings.ToLower(err.Error()), "cancel") &&
			!strings.Contains(strings.ToLower(err.Error()), "complet") &&
			!strings.Contains(strings.ToLower(err.Error()), "archiv") &&
			!strings.Contains(strings.ToLower(err.Error()), "void") &&
			!strings.Contains(strings.ToLower(err.Error()), "not found")) {
			t.Fatalf("create session for %s: got err=%v", ev, err)
		}
	}

	// Updating an existing session without changing event_id is allowed.
	if err := svc.ValidateEventSessionUpdate(ctx, "s-1", map[string]any{"event_id": "ev-arch", "name": "Renamed"}); err != nil {
		t.Fatalf("update keeping existing event_id: %v", err)
	}
	// Reparenting a session onto a cancelled event is refused.
	if err := svc.ValidateEventSessionUpdate(ctx, "s-1", map[string]any{"event_id": "ev-cancel"}); err == nil {
		t.Fatal("expected error reparenting session to cancelled event")
	}
}
