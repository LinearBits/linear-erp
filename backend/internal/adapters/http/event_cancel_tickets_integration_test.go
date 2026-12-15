//go:build integration

package http_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	eventsservice "github.com/LinearBits/linear-erp/internal/modules/events/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Cancelling an event voids its unused tickets in the same transaction, so
// none admits anyone, and their units go back to the ticket type; a ticket
// already used is left as it is.
func TestCancelEventVoidsItsSoldTickets(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	entityRepo := repository.NewPostgresEntityRepository(db)
	deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db)})
	crud.RegisterConfiguredEntity(
		crud.EntityConfigWithNormalizers("Event", "events", eventsservice.NormalizeEventCreate, eventsservice.NormalizeEventUpdate),
		deps,
	)
	handler := residualFunctionHandler(t, tenantID, companyID, "events", entityRepo, func(reg *functions.Registry) {
		eventsservice.RegisterFunctions(reg, eventsservice.New(deps))
	})

	eventID := seedTicketingEvent(ctx, t, db, tenantID, companyID)
	typeID, sold, used := uuid.NewString(), uuid.NewString(), uuid.NewString()
	seed, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = seed.Rollback(ctx) }()
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE events SET status = 'published', starts_at = now() + interval '7 days' WHERE id = $1`, []any{eventID}},
		{`INSERT INTO ticket_types (id, tenant_id, company_id, name, status, event_id, quantity_available)
		  VALUES ($1, $2, $3, 'GA', 'active', $4, 0)`, []any{typeID, tenantID, companyID, eventID}},
		{`INSERT INTO issued_tickets (id, tenant_id, company_id, name, status, event_id, ticket_type_id, ticket_code, issued_at, checked_in_at)
		  VALUES ($1, $3, $4, 'GA', 'issued', $5, $6, $1, now(), NULL),
		         ($2, $3, $4, 'GA', 'checked_in', $5, $6, $2, now(), now())`, []any{sold, used, tenantID, companyID, eventID, typeID}},
	} {
		if _, err := seed.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	if err := seed.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(ctx, `DELETE FROM issued_tickets WHERE event_id = $1`, eventID)
		_, _ = db.Exec(ctx, `DELETE FROM ticket_types WHERE event_id = $1`, eventID)
	})

	rec := doFunctionPostIT(t, handler, "/cancelEvent", map[string]any{"id": eventID, "reason": "Venue flooded"})
	if !functionCallSucceeded(rec) {
		t.Fatalf("cancelEvent: status=%d body=%s", rec.Code, rec.Body.String())
	}
	status := func(id string) string {
		t.Helper()
		var s string
		if err := db.QueryRow(ctx, `SELECT status FROM issued_tickets WHERE id = $1`, id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if got := status(sold); got != "voided" {
		t.Fatalf("unused ticket status = %q, want voided", got)
	}
	if got := status(used); got != "checked_in" {
		t.Fatalf("used ticket status = %q, want checked_in", got)
	}
	var available int
	if err := db.QueryRow(ctx, `SELECT quantity_available FROM ticket_types WHERE id = $1`, typeID).Scan(&available); err != nil {
		t.Fatal(err)
	}
	if available != 1 {
		t.Fatalf("ticket type quantity = %d, want the voided unit back (1)", available)
	}
}
