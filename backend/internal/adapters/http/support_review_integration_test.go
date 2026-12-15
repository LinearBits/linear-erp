//go:build integration

package http_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	ticketingservice "github.com/LinearBits/linear-erp/internal/modules/ticketing/service"
	ticketsservice "github.com/LinearBits/linear-erp/internal/modules/tickets/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// seedReviewEvent stores an event with a status and capacity; its cleanup
// runs after the caller's, which removes the rows that reference it.
func seedReviewEvent(ctx context.Context, t *testing.T, db *pgxpool.Pool, tenantID, companyID, status string, capacity int) string {
	t.Helper()
	id := uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO events (id, tenant_id, company_id, name, status, capacity) VALUES ($1, $2, $3, 'Review Fixture Event', $4, $5)`,
		id, tenantID, companyID, status, capacity); err != nil {
		t.Fatalf("seed event: %v", err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = db.Exec(bg, `DELETE FROM issued_tickets WHERE event_id = $1`, id)
		_, _ = db.Exec(bg, `DELETE FROM ticket_types WHERE event_id = $1`, id)
		_, _ = db.Exec(bg, `DELETE FROM events WHERE id = $1`, id)
	})
	return id
}

func seedReviewTicketType(ctx context.Context, t *testing.T, db *pgxpool.Pool, tenantID, companyID, eventID string) string {
	t.Helper()
	id := uuid.NewString()
	if _, err := db.Exec(ctx, `
		INSERT INTO ticket_types (id, tenant_id, company_id, name, status, event_id, quantity_available)
		VALUES ($1, $2, $3, 'GA', 'active', $4, 5)`, id, tenantID, companyID, eventID); err != nil {
		t.Fatalf("seed ticket type: %v", err)
	}
	return id
}

// An event sells no more tickets than its capacity, even when sales of the
// last seat run at once through different ticket types; a draft event sells
// none; a ticket for a cancelled event does not admit.
func TestReviewTicketingEventCapacityAndStatus(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	entityRepo := repository.NewPostgresEntityRepository(db)
	deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db)})
	crud.RegisterEntity("IssuedTicket", "ticketing", deps)
	crud.RegisterEntity("TicketType", "ticketing", deps)
	handler := residualFunctionHandler(t, tenantID, companyID, "ticketing-review", entityRepo, func(reg *functions.Registry) {
		ticketingservice.RegisterFunctions(reg, ticketingservice.New(deps))
	})

	eventID := seedReviewEvent(ctx, t, db, tenantID, companyID, "published", 1)
	typeA := seedReviewTicketType(ctx, t, db, tenantID, companyID, eventID)
	typeB := seedReviewTicketType(ctx, t, db, tenantID, companyID, eventID)
	var wg sync.WaitGroup
	codes := make([]int, 4)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			typeID := typeA
			if i%2 == 1 {
				typeID = typeB
			}
			codes[i] = doFunctionPostIT(t, handler, "/issueTicket", map[string]any{"ticket_type_id": typeID}).Code
		}(i)
	}
	wg.Wait()
	sold, soldOut := 0, 0
	for _, code := range codes {
		switch code {
		case http.StatusOK:
			sold++
		case http.StatusConflict:
			soldOut++
		}
	}
	var stored int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM issued_tickets WHERE event_id = $1 AND status <> 'voided'`, eventID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if sold != 1 || soldOut != 3 || stored != 1 {
		t.Fatalf("capacity 1: sold=%d soldOut=%d stored=%d codes=%v", sold, soldOut, stored, codes)
	}

	draftID := seedReviewEvent(ctx, t, db, tenantID, companyID, "draft", 0)
	draftType := seedReviewTicketType(ctx, t, db, tenantID, companyID, draftID)
	rec := doFunctionPostIT(t, handler, "/issueTicket", map[string]any{"ticket_type_id": draftType})
	if functionCallSucceeded(rec) || !strings.Contains(rec.Body.String(), "not on sale") {
		t.Fatalf("draft event sale: status=%d body=%s", rec.Code, rec.Body.String())
	}

	var ticketID string
	if err := db.QueryRow(ctx, `SELECT id FROM issued_tickets WHERE event_id = $1`, eventID).Scan(&ticketID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `UPDATE events SET status = 'cancelled' WHERE id = $1`, eventID); err != nil {
		t.Fatal(err)
	}
	rec = doFunctionPostIT(t, handler, "/redeemTicket", map[string]any{"id": ticketID})
	if functionCallSucceeded(rec) || !strings.Contains(rec.Body.String(), "cancelled") {
		t.Fatalf("redeem for cancelled event: status=%d body=%s", rec.Code, rec.Body.String())
	}
	var status string
	if err := db.QueryRow(ctx, `SELECT status FROM issued_tickets WHERE id = $1`, ticketID).Scan(&status); err != nil || status != "issued" {
		t.Fatalf("ticket status after refused redeem = %q (%v)", status, err)
	}
}

// A ticket's opening time cannot move after it was logged; only a comment's
// author rewrites it; a closed ticket takes no more comments.
func TestReviewTicketCommentsAndOpenedAt(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	entityRepo := repository.NewPostgresEntityRepository(db)
	deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db)})
	svc := ticketsservice.New(deps)
	ticketCfg := crud.EntityConfigFor("Ticket", "tickets")
	ticketCfg.NormalizeCreate = svc.NormalizeNewTicket
	ticketCfg.NormalizeUpdate = crud.UpdateHookFromHook(ticketsservice.NormalizeTicketUpdate)
	ticketCfg.BeforeCreate = ticketsservice.OpenedAtBeforeCreate
	ticketCfg.BeforeUpdate = ticketsservice.OpenedAtBeforeUpdate
	tickets := crud.NewCompositeServiceFromDeps(ticketCfg, deps)
	commentCfg := crud.EntityConfigFor("TicketComment", "tickets")
	commentCfg.NormalizeCreate = svc.NormalizeNewTicketComment
	commentCfg.NormalizeUpdate = svc.NormalizeTicketCommentChange
	comments := crud.NewCompositeServiceFromDeps(commentCfg, deps)
	as := func(user string) context.Context {
		return tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: user})
	}

	ticket, err := tickets.Create(as("it-agent-a"), map[string]any{
		"subject": "Card reader offline", "opened_at": time.Now().Add(6 * time.Hour).UTC().Format(time.RFC3339),
	})
	if err != nil {
		t.Fatalf("create ticket: %v", err)
	}
	ticketID, _ := ticket["id"].(string)
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = db.Exec(bg, `DELETE FROM ticket_comments WHERE ticket_id = $1`, ticketID)
		_, _ = db.Exec(bg, `DELETE FROM tickets WHERE id = $1`, ticketID)
	})
	var openedAfterLogged bool
	check := func(step string) {
		t.Helper()
		if err := db.QueryRow(ctx, `SELECT opened_at > created_at FROM tickets WHERE id = $1`, ticketID).Scan(&openedAfterLogged); err != nil {
			t.Fatal(err)
		}
		if openedAfterLogged {
			t.Fatalf("%s: opened_at is after created_at", step)
		}
	}
	check("create")
	if _, err := tickets.Update(as("it-agent-a"), ticketID, map[string]any{
		"opened_at": time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("edit opened_at: %v", err)
	}
	check("edit")

	comment, err := comments.Create(as("it-agent-a"), map[string]any{"ticket_id": ticketID, "body": "Rebooting it now", "author_id": "it-agent-b"})
	if err != nil {
		t.Fatalf("comment: %v", err)
	}
	commentID, _ := comment["id"].(string)
	if comment["author_id"] != "it-agent-a" {
		t.Fatalf("author_id = %v", comment["author_id"])
	}
	if _, err := comments.Update(as("it-agent-b"), commentID, map[string]any{"body": "Not rebooted"}); err == nil ||
		!strings.Contains(err.Error(), "only the author") {
		t.Fatalf("other agent rewrote the comment: %v", err)
	}
	if _, err := comments.Update(as("it-agent-b"), commentID, map[string]any{"body": "Rebooting it now", "status": "archived"}); err != nil {
		t.Fatalf("archive by another agent: %v", err)
	}
	if _, err := comments.Update(as("it-agent-a"), commentID, map[string]any{"body": "Rebooted; it is back"}); err != nil {
		t.Fatalf("author edit: %v", err)
	}

	if _, err := db.Exec(ctx, `UPDATE tickets SET status = 'closed' WHERE id = $1`, ticketID); err != nil {
		t.Fatal(err)
	}
	if _, err := comments.Create(as("it-agent-a"), map[string]any{"ticket_id": ticketID, "body": "One more thing"}); err == nil ||
		!strings.Contains(err.Error(), "closed") {
		t.Fatalf("comment on closed ticket: %v", err)
	}
}
