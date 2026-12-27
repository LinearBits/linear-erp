package jobs

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type monitorEventRecorder struct {
	events []events.Event
}

func (r *monitorEventRecorder) Enqueue(_ context.Context, e events.Event) error {
	r.events = append(r.events, e)
	return nil
}

// The scan reads the columns the invoices table has (due_at, total) and the
// statuses an unpaid invoice can be in; an invoice due today is not overdue yet.
func TestRunERPMonitors_EmitsInvoiceOverdue(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Tenant", map[string]any{"id": "t1"})
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1"})
	now := time.Now().UTC()
	invoice := func(id, status string, dueAt time.Time) {
		repo.Seed("Invoice", map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1",
			"status": status, "due_at": dueAt.Format(time.RFC3339), "total": 100.0,
		})
	}
	invoice("inv-sent", "sent", now.Add(-48*time.Hour))
	invoice("inv-partial", "partially_paid", now.Add(-72*time.Hour))
	invoice("inv-paid", "paid", now.Add(-48*time.Hour))
	invoice("inv-draft", "draft", now.Add(-48*time.Hour))
	invoice("inv-due-today", "sent", time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC))
	repo.Seed("Invoice", map[string]any{
		"id": "cn-sent", "tenant_id": "t1", "company_id": "c1", "invoice_type": "credit_note",
		"status": "sent", "due_at": now.Add(-48 * time.Hour).Format(time.RFC3339), "total": 50.0,
	})

	rec := &monitorEventRecorder{}
	pub := &DomainEventPublisher{Outbox: rec}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	if RunERPMonitors(ctx, repo, nil, pub, nil) {
		t.Fatal("expected no failures")
	}
	got := map[string]events.Event{}
	for _, e := range rec.events {
		if e.Type == events.InvoiceOverdue {
			got[e.EntityID] = e
		}
	}
	if len(got) != 2 || got["inv-sent"].EntityID == "" || got["inv-partial"].EntityID == "" {
		t.Fatalf("overdue events = %v, want inv-sent and inv-partial only", got)
	}
	if amount := got["inv-sent"].Payload["amount"]; amount != 100.0 {
		t.Fatalf("amount = %v, want the invoice total", amount)
	}
}

func TestRunERPMonitors_EmitsTaskOverdue(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Tenant", map[string]any{"id": "t1"})
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1"})
	past := time.Now().UTC().Add(-2 * time.Hour).Format(time.RFC3339)
	for id, status := range map[string]string{"task-open": "todo", "task-done": "completed"} {
		repo.Seed("Task", map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "status": status, "due_at": past, "title": id,
		})
	}

	rec := &monitorEventRecorder{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if RunERPMonitors(ctx, repo, nil, &DomainEventPublisher{Outbox: rec}, nil) {
		t.Fatal("expected no failures")
	}
	var ids []string
	for _, e := range rec.events {
		if e.Type == events.TaskOverdue {
			ids = append(ids, e.EntityID)
		}
	}
	if len(ids) != 1 || ids[0] != "task-open" {
		t.Fatalf("task.overdue events = %v, want task-open only", ids)
	}
}

func TestRunERPMonitors_ExpiresPromotions(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Tenant", map[string]any{"id": "t1"})
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1"})
	now := time.Now().UTC()
	repo.Seed("Promotion", map[string]any{
		"id": "promo-expired", "tenant_id": "t1", "company_id": "c1",
		"name": "Winter Sale", "status": "active", "ends_at": now.Add(-2 * time.Hour).Format(time.RFC3339),
	})
	repo.Seed("Promotion", map[string]any{
		"id": "promo-active", "tenant_id": "t1", "company_id": "c1",
		"name": "Spring Sale", "status": "active", "ends_at": now.Add(24 * time.Hour).Format(time.RFC3339),
	})
	repo.Seed("Promotion", map[string]any{
		"id": "promo-draft", "tenant_id": "t1", "company_id": "c1",
		"name": "Draft Sale", "status": "draft", "ends_at": now.Add(-2 * time.Hour).Format(time.RFC3339),
	})

	rec := &monitorEventRecorder{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if RunERPMonitors(ctx, repo, nil, &DomainEventPublisher{Outbox: rec}, nil) {
		t.Fatal("expected no failures")
	}
	var ids []string
	for _, e := range rec.events {
		if e.Type == events.PromotionExpired {
			ids = append(ids, e.EntityID)
		}
	}
	if len(ids) != 1 || ids[0] != "promo-expired" {
		t.Fatalf("promotion.expired events = %v, want promo-expired only", ids)
	}
	updated, err := repo.Get(ctx, "Promotion", "promo-expired")
	if err != nil || updated["status"] != "expired" {
		t.Fatalf("promo-expired status = %v (err=%v), want expired", updated["status"], err)
	}
}

func TestRunERPMonitors_ExpiresMemberships(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Tenant", map[string]any{"id": "t1"})
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1"})
	now := time.Now().UTC()
	repo.Seed("Member", map[string]any{
		"id": "mem-expired", "tenant_id": "t1", "company_id": "c1",
		"customer_id": "cust-1", "status": "active", "expires_at": now.Add(-48 * time.Hour).Format(time.DateOnly),
		"membership_tier_id": "tier-gold",
	})
	repo.Seed("Member", map[string]any{
		"id": "mem-active", "tenant_id": "t1", "company_id": "c1",
		"customer_id": "cust-2", "status": "active", "expires_at": now.Add(48 * time.Hour).Format(time.DateOnly),
	})

	rec := &monitorEventRecorder{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if RunERPMonitors(ctx, repo, nil, &DomainEventPublisher{Outbox: rec}, nil) {
		t.Fatal("expected no failures")
	}
	var told []events.Event
	for _, e := range rec.events {
		if e.Type == events.EntityStatusChanged && e.Payload["entity_type"] == "Member" {
			told = append(told, e)
		}
	}
	if len(told) != 1 || told[0].EntityID != "mem-expired" {
		t.Fatalf("expired member events = %v, want mem-expired only", told)
	}
	for field, want := range map[string]any{
		"membership_tier_id": "tier-gold", "customer_id": "cust-1", "reason": "membership_expired",
		events.PayloadOldStatus: "active", events.PayloadNewStatus: "inactive",
	} {
		if got := told[0].Payload[field]; got != want {
			t.Errorf("the event tells %v as %s, want %v", got, field, want)
		}
	}
	updated, err := repo.Get(ctx, "Member", "mem-expired")
	if err != nil || updated["status"] != "inactive" {
		t.Fatalf("mem-expired status = %v (err=%v), want inactive", updated["status"], err)
	}
}

// refusingOutbox stands for a rule of the company on the status of a record.
type refusingOutbox struct{ refuses string }

func (o refusingOutbox) Enqueue(_ context.Context, e events.Event) error {
	if e.EntityID != o.refuses {
		return nil
	}
	return apperr.Domain(apperr.CodeValidation, "Founders stay.", http.StatusUnprocessableEntity).
		WithDetails(map[string]any{rulehooks.RefusedBy: "record.member.status"})
}

// A membership or a promotion that a rule of the company keeps is no failure
// of the run, and the others still end.
func TestRunERPMonitors_KeepsWhatARuleKeeps(t *testing.T) {
	for entity, ends := range map[string]struct{ column, status string }{
		"Member":    {"expires_at", "inactive"},
		"Promotion": {"ends_at", "expired"},
	} {
		t.Run(entity, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("Tenant", map[string]any{"id": "t1"})
			repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1"})
			for _, id := range []string{"kept", "other"} {
				repo.Seed(entity, map[string]any{
					"id": id, "tenant_id": "t1", "company_id": "c1", "status": "active", "name": id,
					ends.column: time.Now().UTC().Add(-48 * time.Hour).Format(time.RFC3339),
				})
			}
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
			txs := restoreStatusTx{repo: repo, records: map[string]string{entity: "kept"}}
			if RunERPMonitors(ctx, repo, txs, &DomainEventPublisher{Outbox: refusingOutbox{refuses: "kept"}}, nil) {
				t.Fatal("a record that a rule keeps counts as a failure of the run")
			}
			for id, want := range map[string]string{"kept": "active", "other": ends.status} {
				if row, err := repo.Get(ctx, entity, id); err != nil || row["status"] != want {
					t.Errorf("%s is %v (%v), want %s", id, row["status"], err, want)
				}
			}
		})
	}
}

// Every run (and every replica) enqueues the same key for a record on a given
// day, so the outbox keeps one event per record and day.
func TestRunERPMonitors_OverdueEventsCarryDailyDedupKey(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Tenant", map[string]any{"id": "t1"})
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1"})
	repo.Seed("Invoice", map[string]any{
		"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "status": "sent",
		"due_at": time.Now().UTC().Add(-48 * time.Hour).Format(time.RFC3339), "total": 10.0,
	})
	rec := &monitorEventRecorder{}
	pub := &DomainEventPublisher{Outbox: rec}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	RunERPMonitors(ctx, repo, nil, pub, nil)
	RunERPMonitors(ctx, repo, nil, pub, nil)

	keys := map[events.Type][]string{}
	for _, e := range rec.events {
		keys[e.Type] = append(keys[e.Type], e.DedupKey)
	}
	if len(keys[events.InvoiceOverdue]) != 2 {
		t.Fatalf("recorded %v, want one daily event per run", keys)
	}
	first, second := keys[events.InvoiceOverdue][0], keys[events.InvoiceOverdue][1]
	if first == "" || first != second {
		t.Fatalf("dedup keys = %q and %q, want one stable non-empty key", first, second)
	}
	day := time.Now().UTC()
	if other := overdueDedupKey(events.InvoiceOverdue, "c1", "inv-1", day.AddDate(0, 0, 1)); other == first {
		t.Fatalf("the next day's key %q must differ", other)
	}
}

// An invoice announces once that it became overdue, however many days the
// monitor runs while it stays unpaid, and again only when a new due day passes.
func TestScanOverdueInvoices_AnnouncesOnceThatAnInvoiceBecameOverdue(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	today := time.Now().UTC().Truncate(24 * time.Hour)
	seed := func(id string, daysAgo int) {
		repo.Seed("Invoice", map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "status": "sent", "invoice_number": id, "currency": "KWD",
			"due_at": today.AddDate(0, 0, -daysAgo).Format(time.RFC3339), "total": 12.5, "balance_due": 2.5,
		})
	}
	seed("new", 1)
	seed("old", becameOverdueDays+1)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	announced := func() map[string]events.Event {
		rec := &monitorEventRecorder{}
		scanOverdueInvoices(ctx, repo, &DomainEventPublisher{Outbox: rec}, time.UTC)
		out := map[string]events.Event{}
		for _, e := range rec.events {
			if e.Type == events.InvoiceBecameOverdue {
				out[e.EntityID] = e
			}
		}
		return out
	}
	first := announced()
	if len(first) != 1 || first["new"].DedupKey == "" {
		t.Fatalf("announced %v, want the invoice that just became overdue", first)
	}
	if p := first["new"].Payload; p["balance_due_text"] != "KWD 2.500" || p["due_date_text"] != today.AddDate(0, 0, -1).Format("2 Jan 2006") {
		t.Fatalf("payload = %v, want the money and the day written out", p)
	}
	if _, err := repo.Update(ctx, "Invoice", "new", map[string]any{"due_at": today.AddDate(0, 0, -2).Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	if again := announced()["new"].DedupKey; again == first["new"].DedupKey {
		t.Fatalf("key %q must differ for another due day", again)
	}
}

type failingOutbox struct{}

func (failingOutbox) Enqueue(context.Context, events.Event) error { return errors.New("outbox down") }

// restoreStatusTx puts the records' status back when the body fails, as a
// rolled-back transaction does.
type restoreStatusTx struct {
	db.TxManager
	repo    *testutil.MockEntityRepository
	records map[string]string
}

func (r restoreStatusTx) WithTx(ctx context.Context, fn db.TxFunc) error {
	err := fn(ctx, nil)
	if err != nil {
		for entity, id := range r.records {
			if _, updateErr := r.repo.Update(ctx, entity, id, map[string]any{"status": "active"}); updateErr != nil {
				return updateErr
			}
		}
	}
	return err
}

// An expiry whose event is lost is undone, so the next scan announces it.
func TestRunERPMonitors_LostExpiryEventIsSentByTheNextScan(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Tenant", map[string]any{"id": "t1"})
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1"})
	past := time.Now().UTC().Add(-48 * time.Hour)
	repo.Seed("Promotion", map[string]any{
		"id": "promo", "tenant_id": "t1", "company_id": "c1", "status": "active", "ends_at": past.Format(time.RFC3339),
	})
	repo.Seed("Member", map[string]any{
		"id": "member", "tenant_id": "t1", "company_id": "c1", "status": "active", "expires_at": past.Format(time.DateOnly),
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	txs := restoreStatusTx{repo: repo, records: map[string]string{"Promotion": "promo", "Member": "member"}}

	if !RunERPMonitors(ctx, repo, txs, &DomainEventPublisher{Outbox: failingOutbox{}}, nil) {
		t.Fatal("a lost event must fail the scan")
	}
	rec := &monitorEventRecorder{}
	if RunERPMonitors(ctx, repo, txs, &DomainEventPublisher{Outbox: rec}, nil) {
		t.Fatal("expected no failures")
	}
	sent := map[string]bool{}
	for _, e := range rec.events {
		sent[e.EntityID] = true
	}
	if !sent["promo"] || !sent["member"] {
		t.Fatalf("events sent = %v, want promo and member", sent)
	}
}

// batchRecorder is an outbox that takes batches, refusing those that hold refuse.
type batchRecorder struct {
	monitorEventRecorder
	refuse  string
	batches int
}

func (r *batchRecorder) Enqueue(ctx context.Context, e events.Event) error {
	if e.EntityID == r.refuse {
		return errors.New("refused")
	}
	return r.monitorEventRecorder.Enqueue(ctx, e)
}

func (r *batchRecorder) EnqueueBatch(_ context.Context, batch []events.Event) error {
	r.batches++
	for _, e := range batch {
		if e.EntityID == r.refuse {
			return errors.New("refused")
		}
	}
	r.events = append(r.events, batch...)
	return nil
}

// Overdue invoices go out in one write, and an event the outbox refuses fails the
// run without holding back the others.
func TestRunERPMonitors_SendsOverdueInvoicesInOneBatch(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Tenant", map[string]any{"id": "t1"})
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1"})
	for _, id := range []string{"inv-1", "inv-2", "inv-3"} {
		repo.Seed("Invoice", map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "status": "sent",
			"due_at": time.Now().UTC().Add(-48 * time.Hour).Format(time.RFC3339), "total": 10.0,
		})
	}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	rec := &batchRecorder{}
	if RunERPMonitors(ctx, repo, nil, &DomainEventPublisher{Outbox: rec}, nil) {
		t.Fatal("expected no failures")
	}
	if rec.batches != 1 || len(rec.events) != 6 {
		t.Fatalf("batches = %d with %d events, want 1 with today's event and the once-only one of each invoice", rec.batches, len(rec.events))
	}

	rec = &batchRecorder{refuse: "inv-2"}
	if !RunERPMonitors(ctx, repo, nil, &DomainEventPublisher{Outbox: rec}, nil) {
		t.Fatal("a refused event must fail the run")
	}
	if len(rec.events) != 4 {
		t.Fatalf("recorded %d events, want both events of the two invoices the outbox accepts", len(rec.events))
	}
}

// A ticket past its target is published once per target: every later scan
// repeats the same dedupe key, and an answered or closed ticket has none.
func TestRunERPMonitors_EmitsSLABreaches(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Tenant", map[string]any{"id": "t1"})
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1"})
	now := time.Now().UTC()
	add := func(entity, id string, age time.Duration, more map[string]any) {
		row := map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "status": "open", "priority": "urgent",
			"opened_at": now.Add(-age).Format(time.RFC3339),
		}
		for k, v := range more {
			row[k] = v
		}
		repo.Seed(entity, row)
	}
	add("Ticket", "new", time.Minute, nil)
	add("Ticket", "unanswered", 90*time.Minute, nil)
	add("Ticket", "answered", 90*time.Minute, map[string]any{"first_response_at": now.Format(time.RFC3339)})
	add("Ticket", "host", 90*time.Minute, map[string]any{"ticket_origin": "platform"})
	add("Ticket", "closed", 90*time.Hour, map[string]any{"status": "closed"})
	add("SupportCase", "case", 90*time.Minute, nil)
	add("SupportCase", "late-case", 90*time.Hour, nil)
	// The outbox forgets a delivered event after a week: one that stays open is
	// not announced again then.
	add("Ticket", "forgotten", 10*24*time.Hour, nil)
	add("SupportCase", "forgotten-case", 10*24*time.Hour, nil)

	rec := &monitorEventRecorder{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for range 2 {
		if RunERPMonitors(ctx, repo, nil, &DomainEventPublisher{Outbox: rec}, nil) {
			t.Fatal("expected no failures")
		}
	}
	keys := map[string]int{}
	for _, e := range rec.events {
		if e.Type == events.TicketSLABreached || e.Type == events.SupportCaseSLABreached {
			keys[e.DedupKey]++
			if e.EntityID != "unanswered" && e.EntityID != "late-case" {
				t.Fatalf("event for %s: %+v", e.EntityID, e.Payload)
			}
		}
	}
	if len(keys) != 2 {
		t.Fatalf("keys = %v, want one per late record", keys)
	}
}

func TestScanOverdueTasks_SkipsClosedAndResolved(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Tenant", map[string]any{"id": "t1"})
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1"})
	pastDue := time.Now().UTC().Add(-48 * time.Hour).Format(time.RFC3339)
	for _, tc := range []struct {
		id, status string
	}{
		{"task-open", "open"},
		{"task-todo", "todo"},
		{"task-completed", "completed"},
		{"task-done", "done"},
		{"task-cancelled", "cancelled"},
		{"task-resolved", "resolved"},
		{"task-closed", "closed"},
	} {
		repo.Seed("Task", map[string]any{
			"id": tc.id, "tenant_id": "t1", "company_id": "c1",
			"status": tc.status, "title": tc.id, "due_at": pastDue,
		})
	}
	rec := &monitorEventRecorder{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if scanOverdueTasks(ctx, repo, &DomainEventPublisher{Outbox: rec}, time.UTC) {
		t.Fatal("expected no failures")
	}
	got := map[string]bool{}
	for _, e := range rec.events {
		if e.Type == events.TaskOverdue {
			got[e.EntityID] = true
		}
	}
	if len(got) != 2 || !got["task-open"] || !got["task-todo"] {
		t.Fatalf("task.overdue emitted for %v, want only task-open and task-todo", got)
	}
}
