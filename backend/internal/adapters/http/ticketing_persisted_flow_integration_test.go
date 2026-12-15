//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	ticketingservice "github.com/LinearBits/linear-erp/internal/modules/ticketing/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// seedTicketingEvent stores the event that ticket types and issued tickets
// belong to. Its cleanup is registered first, so it runs after the caller's
// own cleanup has removed the rows that reference it.
func seedTicketingEvent(ctx context.Context, t *testing.T, db *pgxpool.Pool, tenantID, companyID string) string {
	t.Helper()
	eventID := uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO events (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Ticketing Fixture Event')`,
		eventID, tenantID, companyID); err != nil {
		t.Fatalf("seed event: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(context.Background(), `DELETE FROM events WHERE id = $1`, eventID) })
	return eventID
}

// A ticket scanned twice at once is admitted only once.
func TestTicketingPersistedRedeem(t *testing.T) {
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
	handler := residualFunctionHandler(t, tenantID, companyID, "ticketing", entityRepo, func(reg *functions.Registry) {
		ticketingservice.RegisterFunctions(reg, ticketingservice.New(deps))
	})

	suffix := time.Now().Format("150405.000000000")
	typeID := uuid.NewString()
	eventID := seedTicketingEvent(ctx, t, db, tenantID, companyID)
	ticketID := uuid.NewString()
	seed, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = seed.Rollback(ctx) }()
	if _, err := seed.Exec(ctx, `
		INSERT INTO ticket_types (id, tenant_id, company_id, name, status, event_id, quantity_available)
		VALUES ($1, $2, $3, 'GA', 'active', $4, 0)`, typeID, tenantID, companyID, eventID); err != nil {
		t.Fatalf("seed ticket type: %v", err)
	}
	if _, err := seed.Exec(ctx, `
		INSERT INTO issued_tickets (id, tenant_id, company_id, status, ticket_type_id, event_id, ticket_code)
		VALUES ($1, $2, $3, 'issued', $4, $5, $6)`, ticketID, tenantID, companyID, typeID, eventID, "CODE-"+suffix); err != nil {
		t.Fatalf("seed ticket: %v", err)
	}
	if err := seed.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(ctx, `DELETE FROM issued_tickets WHERE id = $1`, ticketID)
		_, _ = db.Exec(ctx, `DELETE FROM ticket_types WHERE id = $1`, typeID)
	})

	var wg sync.WaitGroup
	admittedBy := make([]bool, 4)
	for i := range admittedBy {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			rec := doFunctionPostIT(t, handler, "/redeemTicket", map[string]any{
				"id": ticketID,
			})
			admittedBy[i] = functionCallSucceeded(rec)
		}(i)
	}
	wg.Wait()
	admitted := 0
	for _, ok := range admittedBy {
		if ok {
			admitted++
		}
	}
	if admitted != 1 {
		t.Fatalf("concurrent scans admitted %d times, want exactly 1", admitted)
	}
}

func functionCallSucceeded(rec *httptest.ResponseRecorder) bool {
	if rec.Code != http.StatusOK {
		return false
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		return false
	}
	if success, ok := body["success"].(bool); ok && !success {
		return false
	}
	return body["error"] == nil
}

// Selling a ticket creates it with a server-generated code and draws the
// type's inventory in one transaction; the window and sold-out rules hold;
// voiding the sold ticket returns its unit exactly once.
func TestTicketingIssueNewTicketAndVoidRestock(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	entityRepo := repository.NewPostgresEntityRepository(db)
	deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db)})
	// The process-wide CRUD registry keeps the first registration (another
	// test's pool), so void through this test's own service.
	tickets := crud.RegisterEntity("IssuedTicket", "ticketing", deps)
	crud.RegisterEntity("TicketType", "ticketing", deps)
	handler := residualFunctionHandler(t, tenantID, companyID, "ticketing", entityRepo, func(reg *functions.Registry) {
		ticketingservice.RegisterFunctions(reg, ticketingservice.New(deps))
	})

	onSale, notYet, closed := uuid.NewString(), uuid.NewString(), uuid.NewString()
	eventID := seedTicketingEvent(ctx, t, db, tenantID, companyID)
	now := time.Now().UTC()
	seed, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = seed.Rollback(ctx) }()
	for _, tt := range []struct {
		id         string
		start, end *time.Time
	}{
		{onSale, ptrTime(now.Add(-24 * time.Hour)), ptrTime(now.Add(24 * time.Hour))},
		{notYet, ptrTime(now.Add(72 * time.Hour)), nil},
		{closed, nil, ptrTime(now.Add(-72 * time.Hour))},
	} {
		if _, err := seed.Exec(ctx, `
			INSERT INTO ticket_types (id, tenant_id, company_id, name, status, event_id, quantity_available, sales_start, sales_end)
			VALUES ($1, $2, $3, 'GA', 'active', $4, 1, $5, $6)`, tt.id, tenantID, companyID, eventID, tt.start, tt.end); err != nil {
			t.Fatalf("seed ticket type: %v", err)
		}
	}
	if err := seed.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(ctx, `DELETE FROM issued_tickets WHERE event_id = $1`, eventID)
		_, _ = db.Exec(ctx, `DELETE FROM ticket_types WHERE event_id = $1`, eventID)
	})
	quantity := func(id string) int {
		t.Helper()
		var q int
		if err := db.QueryRow(ctx, `SELECT quantity_available FROM ticket_types WHERE id = $1`, id).Scan(&q); err != nil {
			t.Fatal(err)
		}
		return q
	}

	sold := decodeFunctionData(t, doFunctionPostIT(t, handler, "/issueTicket", map[string]any{
		"ticket_type_id": onSale, "ticket_code": "CLIENT-CHOSEN", "status": "checked_in",
	}), "issueTicket")
	code, _ := sold["ticket_code"].(string)
	if sold["status"] != "issued" || sold["event_id"] != eventID || sold["issued_at"] == nil ||
		!regexp.MustCompile(`^[A-HJ-NP-Z2-9]{4}(-[A-HJ-NP-Z2-9]{4}){3}$`).MatchString(code) {
		t.Fatalf("sold ticket = %#v", sold)
	}
	if q := quantity(onSale); q != 0 {
		t.Fatalf("quantity after sale = %d, want 0", q)
	}
	soldOut := doFunctionPostIT(t, handler, "/issueTicket", map[string]any{"ticket_type_id": onSale})
	if soldOut.Code != http.StatusConflict || !strings.Contains(soldOut.Body.String(), "sold out") {
		t.Fatalf("sold out: status=%d body=%s", soldOut.Code, soldOut.Body.String())
	}
	for id, want := range map[string]string{notYet: "not started", closed: "have ended"} {
		rec := doFunctionPostIT(t, handler, "/issueTicket", map[string]any{"ticket_type_id": id})
		if functionCallSucceeded(rec) || !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("window %q: status=%d body=%s", want, rec.Code, rec.Body.String())
		}
		if q := quantity(id); q != 1 {
			t.Fatalf("refused sale drew inventory: %d", q)
		}
	}
	var failedRows int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM issued_tickets WHERE event_id = $1`, eventID).Scan(&failedRows); err != nil {
		t.Fatal(err)
	}
	if failedRows != 1 {
		t.Fatalf("issued ticket rows = %d, want 1", failedRows)
	}

	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-ticketing"})
	ticketID, _ := sold["id"].(string)
	if _, err := tickets.Void(scoped, ticketID); err != nil {
		t.Fatalf("void: %v", err)
	}
	if q := quantity(onSale); q != 1 {
		t.Fatalf("quantity after void = %d, want 1", q)
	}
	if _, err := tickets.Void(scoped, ticketID); err != nil {
		t.Fatalf("second void: %v", err)
	}
	if q := quantity(onSale); q != 1 {
		t.Fatalf("quantity after second void = %d, want 1", q)
	}
}

func ptrTime(t time.Time) *time.Time { return &t }

// A stale ticket-type edit form cannot overwrite availability; an explicit
// adjustment changes it on the locked row.
func TestTicketingTicketTypeQuantityAdjustment(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	entityRepo := repository.NewPostgresEntityRepository(db)
	deps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db)})
	ticketing := ticketingservice.New(deps)
	cfg := crud.EntityConfigFor("TicketType", "ticketing")
	cfg.NormalizeUpdate = crud.UpdateHookFromHook(ticketingservice.NormalizeTicketTypeUpdate)
	cfg.BeforeUpdate = ticketing.ValidateTicketTypeUpdate
	types := crud.NewCompositeServiceFromDeps(cfg, deps)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-ticketing"})

	typeID, eventID := uuid.NewString(), seedTicketingEvent(ctx, t, db, tenantID, companyID)
	if _, err := db.Exec(ctx, `
		INSERT INTO ticket_types (id, tenant_id, company_id, name, status, event_id, quantity_available)
		VALUES ($1, $2, $3, 'GA', 'active', $4, 7)`, typeID, tenantID, companyID, eventID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(ctx, `DELETE FROM ticket_types WHERE id = $1`, typeID) })
	quantity := func() int {
		t.Helper()
		var q int
		if err := db.QueryRow(ctx, `SELECT quantity_available FROM ticket_types WHERE id = $1`, typeID).Scan(&q); err != nil {
			t.Fatal(err)
		}
		return q
	}

	if _, err := types.Update(scoped, typeID, map[string]any{"name": "General", "quantity_available": 50}); err != nil {
		t.Fatalf("stale edit: %v", err)
	}
	if q := quantity(); q != 7 {
		t.Fatalf("quantity after stale edit = %d, want 7", q)
	}
	if _, err := types.Update(scoped, typeID, map[string]any{"quantity_available": 7, "quantity_adjustment": 3}); err != nil {
		t.Fatalf("adjust: %v", err)
	}
	if q := quantity(); q != 10 {
		t.Fatalf("quantity after +3 = %d, want 10", q)
	}
	if _, err := types.Update(scoped, typeID, map[string]any{"quantity_adjustment": -11}); err == nil || !strings.Contains(err.Error(), "negative") {
		t.Fatalf("over-removal: %v", err)
	}
	if q := quantity(); q != 10 {
		t.Fatalf("quantity after refused adjustment = %d, want 10", q)
	}
}
