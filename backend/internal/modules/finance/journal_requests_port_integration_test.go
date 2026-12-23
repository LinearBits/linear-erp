//go:build integration

package finance

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/journalpost"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// scriptedPost is finance.post: it refuses while refuse is set and counts posts.
type scriptedPost struct {
	plugincaps.FinancePostPort
	mu     sync.Mutex
	refuse string
	posted []plugincaps.JournalEntryRequest
}

func (p *scriptedPost) PostJournalEntry(_ context.Context, req plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.refuse != "" {
		return plugincaps.JournalPostResult{Posted: false, ValidationErrors: []string{p.refuse}}, nil
	}
	p.posted = append(p.posted, req)
	return plugincaps.JournalPostResult{Posted: true, EntryID: "jrn-" + req.DedupeKey}, nil
}

func (p *scriptedPost) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.posted)
}

// ledgerCRUD answers the two reads the ledger makes: journals by dedupe key and
// a journal's lines.
type ledgerCRUD struct {
	plugincaps.CRUDPort
	journals map[string]string // dedupe key → journal id
	lines    map[string][]map[string]any
}

func (c ledgerCRUD) List(_ context.Context, entity string, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	switch entity {
	case "JournalEntry":
		if id, ok := c.journals[filters["dedupe_key"].(string)]; ok {
			return []map[string]any{{"id": id, "status": "posted"}}, 1, nil
		}
	case "TransactionLedger":
		rows := c.lines[filters["journal_id"].(string)]
		return rows, int64(len(rows)), nil
	}
	return nil, 0, nil
}

type ledgerFixture struct {
	port    *journalRequests
	post    *scriptedPost
	crud    ledgerCRUD
	ctx     context.Context
	enabled bool
	off     map[string]bool // companies that switched finance off
	// reports collects the EventJournalRequestPosted the ledger enqueues.
	reports *collectingOutbox
}

func newLedgerFixture(t *testing.T) *ledgerFixture {
	t.Helper()
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Ledger tenant", "Ledger company")
	f := &ledgerFixture{
		post:    &scriptedPost{},
		crud:    ledgerCRUD{journals: map[string]string{}, lines: map[string][]map[string]any{}},
		ctx:     tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID}),
		enabled: true,
		reports: &collectingOutbox{},
	}
	f.port = NewJournalRequestsPort(f.post, f.crud, pool, postgres.NewTxManager(pool),
		func(_ context.Context, _, companyID string) bool { return f.enabled && !f.off[companyID] }).(*journalRequests)
	f.port.outbox = f.reports
	return f
}

// reported is the dedupe keys reported posted so far, in order.
func (f *ledgerFixture) reported() []string {
	keys := make([]string, 0, len(f.reports.events))
	for _, ev := range f.reports.events {
		keys = append(keys, ev.Payload["dedupe_key"].(string))
	}
	return keys
}

// assertReport checks the last report: the posted request's source and
// journal, on its tenant and company, deduplicated per company and key.
func (f *ledgerFixture) assertReport(t *testing.T, sourceType, sourceID, key, journalID string) {
	t.Helper()
	if len(f.reports.events) == 0 {
		t.Fatalf("no posted report for %s", key)
	}
	ev := f.reports.events[len(f.reports.events)-1]
	scope := tenant.FromContext(f.ctx)
	if ev.Type != EventJournalRequestPosted || ev.TenantID != scope.TenantID || ev.CompanyID != scope.CompanyID ||
		ev.DedupKey != "finance.journal_request_posted:"+scope.CompanyID+":"+key ||
		ev.Payload["dedupe_key"] != key || ev.Payload["source_type"] != sourceType || ev.Payload["source_id"] != sourceID ||
		ev.Payload["journal_id"] != journalID {
		t.Fatalf("posted report = %+v, want %s %s %s → %s", ev, sourceType, sourceID, key, journalID)
	}
}

func saleRequest(saleID string) plugincaps.JournalRequest {
	return plugincaps.JournalRequest{SourceType: "sale", SourceID: saleID, SourceNumber: "INV-" + saleID,
		Entry: plugincaps.JournalEntryRequest{DedupeKey: "sale:" + saleID, Description: "POS sale",
			Lines: []plugincaps.JournalLine{{AccountID: "cash", Debit: 10}, {AccountID: "revenue", Credit: 10}}}}
}

func saleVoid(saleID string) plugincaps.JournalReversal {
	return plugincaps.JournalReversal{DedupeKey: "sale:" + saleID, ReversalKey: "sale_void:" + saleID,
		SourceType: "sale_void", SourceID: saleID, Description: "Void", Date: time.Now(), LinePrefix: "Void: "}
}

func (f *ledgerFixture) status(t *testing.T, key string) string {
	t.Helper()
	rows, _, err := f.port.ListRequests(f.ctx, nil, "", 200, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.DedupeKey == key {
			return r.Status
		}
	}
	return ""
}

func TestJournalRequests_PostQueueRetryAndCancel(t *testing.T) {
	f := newLedgerFixture(t)

	// Accepted at once: posted, recorded as posted (the row a racing reverse
	// serializes on), and not reported (the caller has the journal).
	out, err := f.port.PostOrQueue(f.ctx, saleRequest("a"))
	if err != nil || !out.Posted || out.JournalID != "jrn-sale:a" || f.status(t, "sale:a") != "posted" {
		t.Fatalf("direct post = %+v %v (row %q)", out, err, f.status(t, "sale:a"))
	}
	if got := f.reported(); len(got) != 0 {
		t.Fatalf("a direct post was reported: %v", got)
	}

	// Refused: kept pending, attempts counted, posted once the ledger takes it.
	f.post.refuse = "period closed"
	if out, err = f.port.PostOrQueue(f.ctx, saleRequest("b")); err != nil || !out.Pending || out.LastError != "period closed" {
		t.Fatalf("refused post = %+v %v", out, err)
	}
	retried, posted, err := f.port.RetryPending(f.ctx, []string{"sale"}, 10)
	if err != nil || retried != 1 || posted != 0 {
		t.Fatalf("retry while refused = %d/%d %v", retried, posted, err)
	}
	if got := f.reported(); len(got) != 0 {
		t.Fatalf("a refused request was reported posted: %v", got)
	}
	f.post.refuse = ""
	if retried, posted, err = f.port.RetryPending(f.ctx, nil, 10); err != nil || retried != 1 || posted != 1 || f.status(t, "sale:b") != "posted" {
		t.Fatalf("retry once accepted = %d/%d %v (row %q)", retried, posted, err, f.status(t, "sale:b"))
	}
	// The retry posted a request nobody waited for: reported once.
	if got := f.reported(); len(got) != 1 {
		t.Fatalf("reports after the retry = %v, want sale:b", got)
	}
	f.assertReport(t, "sale", "b", "sale:b", "jrn-sale:b")
	// A request already posted answers without posting or reporting again.
	if out, err = f.port.PostOrQueue(f.ctx, saleRequest("b")); err != nil || !out.Posted || out.JournalID != "jrn-sale:b" || len(f.reported()) != 1 {
		t.Fatalf("repeat of a posted request = %+v %v, reports %v", out, err, f.reported())
	}
	rows, _, _ := f.port.ListRequests(f.ctx, []string{"sale"}, "posted", 10, 0)
	byKey := map[string]plugincaps.JournalRequestRecord{}
	for _, r := range rows {
		byKey[r.DedupeKey] = r
	}
	if b := byKey["sale:b"]; len(rows) != 2 || b.Attempts != 3 || b.JournalID != "jrn-sale:b" || byKey["sale:a"].JournalID != "jrn-sale:a" {
		t.Fatalf("posted rows = %+v, want sale:a (direct) and sale:b (after 3 attempts)", rows)
	}

	// A pending request reversed before it posts is cancelled, never posted.
	f.post.refuse = "missing account"
	if _, err := f.port.PostOrQueue(f.ctx, saleRequest("c")); err != nil {
		t.Fatal(err)
	}
	f.post.refuse = ""
	before := f.post.count()
	if out, err = f.port.ReverseOrCancel(f.ctx, saleVoid("c")); err != nil || !out.Cancelled || f.status(t, "sale:c") != "cancelled" {
		t.Fatalf("cancel pending = %+v %v", out, err)
	}
	if _, posted, _ := f.port.RetryPending(f.ctx, nil, 10); posted != 0 || f.post.count() != before {
		t.Fatal("a cancelled request must not post on retry")
	}

	// A void that arrives before its sale's request leaves a tombstone: the
	// late request is skipped.
	if out, err = f.port.ReverseOrCancel(f.ctx, saleVoid("d")); err != nil || !out.Cancelled {
		t.Fatalf("cancel unknown = %+v %v", out, err)
	}
	if out, err = f.port.PostOrQueue(f.ctx, saleRequest("d")); err != nil || !out.Cancelled || f.post.count() != before {
		t.Fatalf("late post after cancel = %+v %v", out, err)
	}

	// A journal posted directly is reversed with its mirror lines.
	f.crud.journals["sale:a"] = "jrn-sale:a"
	f.crud.lines["jrn-sale:a"] = []map[string]any{
		{"account_id": "cash", "debit": 10.0, "credit": 0.0, "description": "POS sale"},
		{"account_id": "revenue", "debit": 0.0, "credit": 10.0, "description": "POS sale"},
	}
	if out, err = f.port.ReverseOrCancel(f.ctx, saleVoid("a")); err != nil || !out.Posted || out.JournalID != "jrn-sale_void:a" {
		t.Fatalf("reverse posted = %+v %v", out, err)
	}
	if got := f.reported(); len(got) != 1 {
		t.Fatalf("a direct reversal was reported: %v", got)
	}
	last := f.post.posted[len(f.post.posted)-1]
	if last.DedupeKey != "sale_void:a" || last.JournalType != "reversal" || last.Lines[0].Credit != 10 || last.Lines[0].Description != "Void: POS sale" {
		t.Fatalf("reversal entry = %+v", last)
	}

	// Finance off for the tenant: kept without trying; posted once it is on.
	f.enabled = false
	if out, err = f.port.PostOrQueue(f.ctx, saleRequest("e")); err != nil || !out.Pending || f.post.count() != before+1 {
		t.Fatalf("post while off = %+v %v", out, err)
	}
	f.enabled = true
	if _, posted, _ := f.port.RetryPending(f.ctx, nil, 10); posted != 1 || f.status(t, "sale:e") != "posted" {
		t.Fatalf("retry after turning finance on posted %d (row %q)", posted, f.status(t, "sale:e"))
	}
	if got := f.reported(); len(got) != 2 || got[1] != "sale:e" {
		t.Fatalf("reports = %v, want sale:b then sale:e", got)
	}
	f.assertReport(t, "sale", "e", "sale:e", "jrn-sale:e")
}

func TestJournalRequests_TakesOutboxEventsAndSerializesByKey(t *testing.T) {
	f := newLedgerFixture(t)
	outbox := &collectingOutbox{}
	// Finance unreachable from the caller: the request rides the outbox.
	if _, err := journalpost.Submit(f.ctx, nil, outbox, saleRequest("o")); err != nil {
		t.Fatal(err)
	}
	if len(outbox.events) != 1 {
		t.Fatalf("outbox = %+v", outbox.events)
	}
	if err := f.port.handleOutboxEvent(context.Background(), outbox.events[0]); err != nil {
		t.Fatal(err)
	}
	if f.post.count() != 1 || f.post.posted[0].DedupeKey != "sale:o" {
		t.Fatalf("outbox delivery posted %+v", f.post.posted)
	}
	// Posted for a caller that did not wait: reported in the posting.
	if got := f.reported(); len(got) != 1 {
		t.Fatalf("reports after the outbox delivery = %v, want sale:o", got)
	}
	f.assertReport(t, "sale", "o", "sale:o", "jrn-sale:o")

	// A post and a void of the same sale racing end in one consistent state:
	// either the sale journal never posts, or it posts and its reversal does.
	f.crud.journals["sale:r"] = "jrn-sale:r"
	f.crud.lines["jrn-sale:r"] = []map[string]any{
		{"account_id": "cash", "debit": 10.0, "credit": 0.0, "description": "POS sale"},
		{"account_id": "revenue", "debit": 0.0, "credit": 10.0, "description": "POS sale"},
	}
	f.post.refuse = "slow ledger"
	if _, err := f.port.PostOrQueue(f.ctx, saleRequest("r")); err != nil {
		t.Fatal(err)
	}
	f.post.refuse = ""
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	wg.Add(2)
	go func() { defer wg.Done(); _, _, err := f.port.RetryPending(f.ctx, nil, 10); errs <- err }()
	go func() { defer wg.Done(); _, err := f.port.ReverseOrCancel(f.ctx, saleVoid("r")); errs <- err }()
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	postedKeys := map[string]bool{}
	for _, p := range f.post.posted {
		postedKeys[p.DedupeKey] = true
	}
	switch status := f.status(t, "sale:r"); {
	case status == "cancelled" && !postedKeys["sale:r"] && !postedKeys["sale_void:r"]:
		// The void won: nothing posted.
	case status == "posted" && postedKeys["sale:r"] && postedKeys["sale_void:r"]:
		// The retry won: the sale posted and the void reversed it.
	default:
		t.Fatalf("racing post and void left %q with sale posted=%v, reversal posted=%v",
			status, postedKeys["sale:r"], postedKeys["sale_void:r"])
	}
}

// Under REPEATABLE READ the advisory lock orders a post and a reverse of a key
// that has no row yet, but the one that waited still reads its older
// snapshot. Both write the request row, so the late one fails to serialize
// (and its transaction retries) instead of acting on a stale read: a void can
// no longer leave its sale's journal posted without a reversal, nor a post
// land after its cancel.
func TestJournalRequests_RepeatableReadPostAndReverseSerializeOnTheRow(t *testing.T) {
	f := newLedgerFixture(t)
	pool := testutil.OpenIntegrationPool(t, context.Background())
	begin := func() (context.Context, pgx.Tx) {
		tx, err := pool.BeginTx(context.Background(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(context.Background(), "SELECT 1"); err != nil { // take the snapshot
			t.Fatal(err)
		}
		return db.ContextWithTx(f.ctx, tx), tx
	}
	serializationFailure := func(err error) bool {
		var pgErr *pgconn.PgError
		return errors.As(err, &pgErr) && pgErr.Code == "40001"
	}
	f.crud.lines["jrn-sale:rr1"] = []map[string]any{
		{"account_id": "cash", "debit": 10.0, "credit": 0.0, "description": "POS sale"},
		{"account_id": "revenue", "debit": 0.0, "credit": 10.0, "description": "POS sale"},
	}

	// The void's snapshot predates the post's commit, and the journal lookup
	// cannot see the journal either.
	voidCtx, voidTx := begin()
	if out, err := f.port.PostOrQueue(f.ctx, saleRequest("rr1")); err != nil || !out.Posted {
		t.Fatalf("post = %+v, %v", out, err)
	}
	out, err := f.port.ReverseOrCancel(voidCtx, saleVoid("rr1"))
	_ = voidTx.Rollback(context.Background())
	if !serializationFailure(err) {
		t.Fatalf("stale void = %+v, %v; want a serialization failure, not a cancel", out, err)
	}
	f.crud.journals["sale:rr1"] = "jrn-sale:rr1"
	if out, err := f.port.ReverseOrCancel(f.ctx, saleVoid("rr1")); err != nil || !out.Posted {
		t.Fatalf("retried void = %+v, %v; want the reversal posted", out, err)
	}

	// The post's snapshot predates the void's cancel.
	postCtx, postTx := begin()
	if out, err := f.port.ReverseOrCancel(f.ctx, saleVoid("rr2")); err != nil || !out.Cancelled {
		t.Fatalf("early void = %+v, %v", out, err)
	}
	out, err = f.port.PostOrQueue(postCtx, saleRequest("rr2"))
	_ = postTx.Rollback(context.Background())
	if !serializationFailure(err) {
		t.Fatalf("stale post = %+v, %v; want a serialization failure, not a post after the cancel", out, err)
	}
	if out, err := f.port.PostOrQueue(f.ctx, saleRequest("rr2")); err != nil || !out.Cancelled {
		t.Fatalf("retried post = %+v, %v; want cancelled", out, err)
	}
}

// The background job gives up on a request the ledger keeps refusing; a
// person's retry, once the cause is fixed, still posts it.
func TestJournalRequests_ExhaustedRequestsPostOnAPersonsRetry(t *testing.T) {
	f := newLedgerFixture(t)
	f.post.refuse = "missing account"
	if _, err := f.port.PostOrQueue(f.ctx, saleRequest("x")); err != nil {
		t.Fatal(err)
	}
	scope := tenant.FromContext(f.ctx)
	if _, err := f.port.pool.Exec(tenant.BypassContext(context.Background()), `UPDATE journal_post_requests SET attempts = $1
		WHERE tenant_id = $2 AND company_id = $3 AND dedupe_key = 'sale:x'`, journalRequestRetryMaxAttempts, scope.TenantID, scope.CompanyID); err != nil {
		t.Fatal(err)
	}
	f.post.refuse = ""
	if _, err := f.port.retryAllPending(context.Background()); err != nil {
		t.Fatal(err)
	}
	// The job sweeps every tenant in the database; only this one's request
	// matters here.
	for _, p := range f.post.posted {
		if p.DedupeKey == "sale:x" && p.CompanyID == scope.CompanyID {
			t.Fatal("the job retried an exhausted request")
		}
	}
	if f.status(t, "sale:x") != "pending" {
		t.Fatalf("exhausted request is %q after the job, want pending", f.status(t, "sale:x"))
	}
	if retried, posted, err := f.port.RetryPending(f.ctx, nil, 10); err != nil || retried != 1 || posted != 1 || f.status(t, "sale:x") != "posted" {
		t.Fatalf("a person's retry = %d/%d %v (%q), want it posted", retried, posted, err, f.status(t, "sale:x"))
	}
}

type collectingOutbox struct{ events []events.Event }

func (o *collectingOutbox) Enqueue(_ context.Context, ev events.Event) error {
	if ev.Type == "" {
		return errors.New("event without a type")
	}
	o.events = append(o.events, ev)
	return nil
}

// A strict request the ledger refuses fails, keeping nothing to retry; while
// finance is off it is still kept.
func TestJournalRequests_StrictRequestFailsOnARefusal(t *testing.T) {
	f := newLedgerFixture(t)
	f.post.refuse = "the fiscal period is closed"
	req := saleRequest("strict")
	req.Strict = true
	if out, err := f.port.PostOrQueue(f.ctx, req); err == nil || out.Pending || !strings.Contains(err.Error(), "the fiscal period is closed") {
		t.Fatalf("strict refused post = %+v %v, want a refusal", out, err)
	}
	if got := f.status(t, "sale:strict"); got != "" {
		t.Fatalf("a refused strict request was kept as %q", got)
	}
	f.enabled = false
	if out, err := f.port.PostOrQueue(f.ctx, req); err != nil || !out.Pending {
		t.Fatalf("strict request while finance is off = %+v %v, want it kept", out, err)
	}
}

func TestJournalRequests_LateRequestsCountsTenantsWithFinanceOn(t *testing.T) {
	f := newLedgerFixture(t)
	f.post.refuse = "period closed"
	for _, id := range []string{"old", "older", "fresh"} {
		if _, err := f.port.PostOrQueue(f.ctx, saleRequest(id)); err != nil {
			t.Fatal(err)
		}
	}
	tenantID := tenant.FromContext(f.ctx).TenantID
	pool := testutil.OpenIntegrationPool(t, context.Background())
	if _, err := pool.Exec(context.Background(), `UPDATE journal_post_requests SET created_at = now() - interval '2 hours'
		WHERE tenant_id = $1 AND source_id <> 'fresh'`, tenantID); err != nil {
		t.Fatal(err)
	}
	mine := func() (int, int64) {
		t.Helper()
		late, err := f.port.LateRequests(context.Background(), time.Hour, 1000)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, req := range late.Newest {
			if req.TenantID == tenantID {
				n++
			}
		}
		return n, late.Count
	}
	if n, total := mine(); n != 2 || total < 2 {
		t.Fatalf("%d late of this tenant, %d in all; want 2", n, total)
	}
	f.enabled = false
	if n, total := mine(); n != 0 || total != 0 {
		t.Fatalf("finance off: %d late, %d in all; want none", n, total)
	}
}

// Two companies of one workspace, one with finance off: its journals wait, the
// operator is not told they are late, and they are posted once it is on again.
func TestJournalRequests_ACompanyWithFinanceOffWaits(t *testing.T) {
	ctx := context.Background()
	f := newLedgerFixture(t)
	tenantID, companyID := tenant.FromContext(f.ctx).TenantID, tenant.FromContext(f.ctx).CompanyID
	pool := testutil.OpenIntegrationPool(t, ctx)
	other := uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, other, "Ledger tenant", "Without finance")
	f.post.refuse = "period closed"
	if _, err := f.port.PostOrQueue(f.ctx, saleRequest("on")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.port.PostOrQueue(tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: other}), saleRequest("off")); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE journal_post_requests SET created_at = now() - interval '2 hours' WHERE tenant_id = $1`, tenantID); err != nil {
		t.Fatal(err)
	}
	f.off = map[string]bool{other: true}
	late, err := f.port.LateRequests(ctx, time.Hour, 1000)
	if err != nil {
		t.Fatal(err)
	}
	mine := 0
	for _, req := range late.Newest {
		if req.TenantID == tenantID {
			mine++
		}
	}
	if mine != 1 {
		t.Fatalf("%d late requests of this workspace, want the one of the company with finance on", mine)
	}

	f.post.refuse = ""
	posted := func(company string) bool {
		t.Helper()
		if _, err := f.port.retryAllPending(ctx); err != nil {
			t.Fatal(err)
		}
		var status string
		if err := pool.QueryRow(ctx, `SELECT status FROM journal_post_requests WHERE tenant_id = $1 AND company_id = $2`, tenantID, company).Scan(&status); err != nil {
			t.Fatal(err)
		}
		return status == journalRequestPosted
	}
	if !posted(companyID) || posted(other) {
		t.Fatal("only the company with finance on should have its journal posted")
	}
	f.off = nil
	if !posted(other) {
		t.Fatal("finance is on again and the journal still waits")
	}
}
