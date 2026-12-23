//go:build integration

package mailqueue_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/mailbox"
)

type fixture struct {
	admin *pgxpool.Pool
	pool  db.Pool
	tx    db.TxManager
	box   *mailbox.Box
	clock *clock
	queue *mailqueue.Queue
	ctx   context.Context
	bare  context.Context
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *clock) Add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// newFixture runs the queue on the roles production uses: the tenant role for a
// company's own work, the bypass role for the claim.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	bare, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	f := &fixture{admin: testutil.OpenIntegrationPool(t, bare), box: &mailbox.Box{}, clock: &clock{now: time.Now().UTC().Truncate(time.Microsecond)}, bare: bare}
	f.pool = testutil.OpenIntegrationRLSDBPool(t, bare)
	f.tx = typedrepo.NewTxManager(f.pool)
	f.queue = mailqueue.New(f.pool, f.tx, f.box, f.clock.Now)
	f.ctx = f.newCompany(t)
	t.Cleanup(func() { _, _ = f.admin.Exec(context.Background(), `DELETE FROM outbound_emails`) })
	return f
}

func (f *fixture) newCompany(t *testing.T) context.Context {
	t.Helper()
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(f.bare, t, f.admin, tenantID, companyID, "IT Mail", "IT Mail Co")
	return tenant.WithScope(f.bare, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-mail"})
}

func (f *fixture) enqueue(t *testing.T, ctx context.Context, m mailqueue.Mail) bool {
	t.Helper()
	var fresh bool
	err := f.tx.WithTx(ctx, func(ctx context.Context, _ db.Tx) (err error) {
		fresh, err = f.queue.Enqueue(ctx, m)
		return err
	})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	return fresh
}

func (f *fixture) deliver(t *testing.T) {
	t.Helper()
	if _, err := f.queue.DeliverDue(f.bare); err != nil {
		t.Fatalf("deliver: %v", err)
	}
}

func (f *fixture) status(t *testing.T, ctx context.Context, key string) string {
	t.Helper()
	status, err := f.queue.StatusOf(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	return status
}

func hello(key string) mailqueue.Mail {
	return mailqueue.Mail{DedupeKey: key, Kind: "test", EntityType: "Thing", EntityID: "t-1", To: "mona@example.com", Subject: "Hello\r\nBcc: x@example.com", Text: "Hi"}
}

func TestSameEventSendsOneMail(t *testing.T) {
	f := newFixture(t)
	if !f.enqueue(t, f.ctx, hello("k")) || f.enqueue(t, f.ctx, hello("k")) {
		t.Fatal("the second enqueue of one event was taken as new")
	}
	// Several workers at once: the claim hands each mail to one of them.
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { _, _ = f.queue.DeliverDue(f.bare) })
	}
	wg.Wait()
	f.deliver(t)
	sent := f.box.Sent()
	if len(sent) != 1 {
		t.Fatalf("sent %d mails, want 1", len(sent))
	}
	if sent[0].Subject != "Hello Bcc: x@example.com" || sent[0].IdempotencyKey == "" {
		t.Fatalf("message = %#v", sent[0])
	}
	if got := f.status(t, f.ctx, "k"); got != mailqueue.StatusSent {
		t.Fatalf("status = %q", got)
	}
	if f.enqueue(t, f.ctx, hello("k")) {
		t.Fatal("a sent event was queued again")
	}
}

func TestRolledBackChangeSendsNothing(t *testing.T) {
	f := newFixture(t)
	boom := errors.New("boom")
	err := f.tx.WithTx(f.ctx, func(ctx context.Context, _ db.Tx) error {
		if _, err := f.queue.Enqueue(ctx, hello("rolled-back")); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatal(err)
	}
	f.deliver(t)
	if n := len(f.box.Sent()); n != 0 {
		t.Fatalf("sent %d mails for a change that was rolled back", n)
	}
}

func TestAnotherTenantNeitherSeesNorTouchesAMail(t *testing.T) {
	f := newFixture(t)
	f.enqueue(t, f.ctx, hello("mine"))
	other := f.newCompany(t)
	var seen int
	if err := f.pool.QueryRow(other, `SELECT count(*) FROM outbound_emails`).Scan(&seen); err != nil || seen != 0 {
		t.Fatalf("another tenant reads %d mails (err %v)", seen, err)
	}
	if tag, err := f.pool.Exec(other, `UPDATE outbound_emails SET recipient = 'thief@example.com'`); err != nil || tag.RowsAffected() != 0 {
		t.Fatalf("another tenant changed %d mails (err %v)", tag.RowsAffected(), err)
	}
	if err := f.queue.Cancel(other, "mine"); err != nil {
		t.Fatal(err)
	}
	if got := f.status(t, other, "mine"); got != "" {
		t.Fatalf("another tenant reads status %q", got)
	}
	// Another company of the same tenant is refused too.
	mine := tenant.FromContext(f.ctx)
	sibling := uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(f.bare, t, f.admin, mine.TenantID, sibling, "IT Mail", "IT Mail Two")
	siblingCtx := tenant.WithScope(f.bare, tenant.Scope{TenantID: mine.TenantID, CompanyID: sibling})
	if err := f.queue.Cancel(siblingCtx, "mine"); err != nil {
		t.Fatal(err)
	}
	f.deliver(t)
	if n := len(f.box.To("mona@example.com")); n != 1 {
		t.Fatalf("mona got %d mails, want 1", n)
	}
}

func TestPassingFailureIsRetriedAndAFinalOneIsNot(t *testing.T) {
	f := newFixture(t)
	var outcomes []mailqueue.Outcome
	f.queue.Handle("test", mailqueue.Handler{Settled: func(ctx context.Context, m mailqueue.Stored, o mailqueue.Outcome) error {
		if scope := tenant.FromContext(ctx); scope.TenantID != m.TenantID || scope.CompanyID != m.CompanyID || db.TxFromContext(ctx) == nil {
			return fmt.Errorf("settled outside the mail's scope or transaction: %+v", scope)
		}
		outcomes = append(outcomes, o)
		return nil
	}})
	var keys []string
	down := true
	f.box.Fail(func(m email.Message) error {
		keys = append(keys, m.IdempotencyKey)
		if down {
			return errors.New("dial tcp: timeout")
		}
		return nil
	})
	f.enqueue(t, f.ctx, hello("retry"))
	f.deliver(t)
	f.deliver(t) // not due yet
	if len(keys) != 1 || f.status(t, f.ctx, "retry") != mailqueue.StatusQueued {
		t.Fatalf("attempts = %d, status = %q", len(keys), f.status(t, f.ctx, "retry"))
	}
	down = false
	f.clock.Add(61 * time.Second)
	f.deliver(t)
	if len(keys) != 2 || keys[0] != keys[1] || f.status(t, f.ctx, "retry") != mailqueue.StatusSent {
		t.Fatalf("attempts = %v, status = %q", keys, f.status(t, f.ctx, "retry"))
	}

	f.box.Fail(func(email.Message) error { return email.Permanent(errors.New("550 no such mailbox")) })
	f.enqueue(t, f.ctx, hello("refused"))
	f.deliver(t)
	f.clock.Add(24 * time.Hour)
	f.deliver(t)
	if got := f.status(t, f.ctx, "refused"); got != mailqueue.StatusFailed {
		t.Fatalf("status = %q", got)
	}
	if len(outcomes) != 2 || outcomes[0].Status != mailqueue.StatusSent || outcomes[1].Status != mailqueue.StatusFailed || outcomes[1].Reason == "" {
		t.Fatalf("outcomes = %+v", outcomes)
	}

	// Sent again on request, to a corrected address, under a new key.
	f.box.Fail(nil)
	corrected := hello("refused")
	corrected.To = "right@example.com"
	again, err := f.queue.Schedule(f.ctx, corrected)
	if err != nil || !again {
		t.Fatalf("sent again = %v, %v", again, err)
	}
	f.deliver(t)
	if got := f.box.To("right@example.com"); len(got) != 1 {
		t.Fatalf("the corrected address got %d mails", len(got))
	}
	if again, _ = f.queue.Schedule(f.ctx, corrected); again {
		t.Fatal("a sent mail was queued again")
	}
}

func TestGivesUpAfterTheLastRetry(t *testing.T) {
	f := newFixture(t)
	attempts := 0
	f.box.Fail(func(email.Message) error { attempts++; return errors.New("connection refused") })
	f.enqueue(t, f.ctx, hello("down"))
	for range 12 {
		f.deliver(t)
		f.clock.Add(4 * time.Hour)
	}
	if attempts != 6 || f.status(t, f.ctx, "down") != mailqueue.StatusFailed {
		t.Fatalf("attempts = %d, status = %q", attempts, f.status(t, f.ctx, "down"))
	}
}

func TestReminderMovesAndIsWithdrawn(t *testing.T) {
	f := newFixture(t)
	reminder := hello("reminder:1")
	reminder.SendAt = f.clock.Now().Add(24 * time.Hour)
	f.enqueue(t, f.ctx, reminder)
	f.deliver(t)
	reminder.Subject, reminder.SendAt = "Moved", f.clock.Now().Add(48*time.Hour)
	if moved, err := f.queue.Schedule(f.ctx, reminder); err != nil || !moved {
		t.Fatalf("schedule = %v, %v", moved, err)
	}
	f.clock.Add(25 * time.Hour)
	f.deliver(t)
	if n := len(f.box.Sent()); n != 0 {
		t.Fatalf("the old reminder was sent (%d)", n)
	}
	f.clock.Add(24 * time.Hour)
	f.deliver(t)
	if sent := f.box.Sent(); len(sent) != 1 || sent[0].Subject != "Moved" {
		t.Fatalf("sent = %+v", sent)
	}
	if again, err := f.queue.Schedule(f.ctx, reminder); err != nil || again {
		t.Fatalf("a sent reminder was scheduled again: %v, %v", again, err)
	}

	second := hello("reminder:2")
	second.SendAt = f.clock.Now().Add(time.Hour)
	f.enqueue(t, f.ctx, second)
	if err := f.queue.Cancel(f.ctx, "reminder:2"); err != nil {
		t.Fatal(err)
	}
	f.clock.Add(2 * time.Hour)
	f.deliver(t)
	if n := len(f.box.Sent()); n != 1 {
		t.Fatalf("a withdrawn reminder was sent (%d mails)", n)
	}
}

func TestUnwantedAndLateMailsAreNotSent(t *testing.T) {
	f := newFixture(t)
	f.queue.Handle("test", mailqueue.Handler{StillWanted: func(context.Context, mailqueue.Stored) (bool, error) { return false, nil }})
	f.enqueue(t, f.ctx, hello("unwanted"))
	f.deliver(t)
	if got := f.status(t, f.ctx, "unwanted"); got != mailqueue.StatusCancelled {
		t.Fatalf("status = %q", got)
	}
	f.queue.Handle("test", mailqueue.Handler{})
	f.box.Off(true)
	f.enqueue(t, f.ctx, hello("late"))
	f.deliver(t)
	if got := f.status(t, f.ctx, "late"); got != mailqueue.StatusQueued {
		t.Fatalf("a mail did not wait for email to be set up: %q", got)
	}
	f.box.Off(false)
	f.clock.Add(mailqueue.DefaultLifetime + time.Minute)
	f.deliver(t)
	if got := f.status(t, f.ctx, "late"); got != mailqueue.StatusFailed || len(f.box.Sent()) != 0 {
		t.Fatalf("status = %q, sent %d", got, len(f.box.Sent()))
	}
}

// A worker that died after claiming leaves the mail in sending; the next one
// sends it under the same idempotency key once the lease is over.
func TestAbandonedClaimIsTakenOver(t *testing.T) {
	f := newFixture(t)
	f.enqueue(t, f.ctx, hello("abandoned"))
	if _, err := f.admin.Exec(f.bare, `UPDATE outbound_emails SET status = 'sending', claimed_at = $1, attempts = 1`, f.clock.Now()); err != nil {
		t.Fatal(err)
	}
	f.deliver(t)
	if len(f.box.Sent()) != 0 {
		t.Fatal("a mail another worker is sending was sent")
	}
	f.clock.Add(6 * time.Minute)
	f.deliver(t)
	if len(f.box.Sent()) != 1 || f.status(t, f.ctx, "abandoned") != mailqueue.StatusSent {
		t.Fatalf("sent %d, status %q", len(f.box.Sent()), f.status(t, f.ctx, "abandoned"))
	}
}

// A deleted or suspended workspace writes to nobody; when it comes back, what is
// still in time goes out.
func TestClosedWorkspaceSendsNothing(t *testing.T) {
	f := newFixture(t)
	tenantID, companyID := tenant.FromContext(f.ctx).TenantID, tenant.FromContext(f.ctx).CompanyID
	f.enqueue(t, f.ctx, hello("waits"))
	set := func(sql, id string) {
		t.Helper()
		if _, err := f.admin.Exec(f.bare, sql, id); err != nil {
			t.Fatal(err)
		}
	}
	for _, closed := range []struct{ close, open, id string }{
		{`UPDATE tenants SET deleted_at = now() WHERE id = $1`, `UPDATE tenants SET deleted_at = NULL WHERE id = $1`, tenantID},
		{`UPDATE tenants SET is_active = false WHERE id = $1`, `UPDATE tenants SET is_active = true WHERE id = $1`, tenantID},
		{`UPDATE companies SET is_active = false WHERE id = $1`, `UPDATE companies SET is_active = true WHERE id = $1`, companyID},
	} {
		set(closed.close, closed.id)
		f.deliver(t)
		if got := f.status(t, f.ctx, "waits"); got != mailqueue.StatusQueued || len(f.box.Sent()) != 0 {
			t.Fatalf("after %s: status %q, sent %d", closed.close, got, len(f.box.Sent()))
		}
		set(closed.open, closed.id)
	}
	f.deliver(t)
	if got := f.status(t, f.ctx, "waits"); got != mailqueue.StatusSent || len(f.box.Sent()) != 1 {
		t.Fatalf("after it came back: status %q, sent %d", got, len(f.box.Sent()))
	}
}

func TestPurgeKeepsWaitingMails(t *testing.T) {
	f := newFixture(t)
	f.enqueue(t, f.ctx, hello("old"))
	f.deliver(t)
	later := hello("later")
	later.SendAt = f.clock.Now().Add(200 * 24 * time.Hour)
	f.enqueue(t, f.ctx, later)
	if err := mailqueue.PurgeSettled(tenant.BypassContext(f.bare), f.pool, time.Now().Add(91*24*time.Hour), 90*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	if f.status(t, f.ctx, "old") != "" || f.status(t, f.ctx, "later") != mailqueue.StatusQueued {
		t.Fatalf("old %q, later %q", f.status(t, f.ctx, "old"), f.status(t, f.ctx, "later"))
	}
}

// A suspended workspace and a closed company are not written for: what waits
// goes when they come back.
func TestMailsOfASuspendedWorkspaceWait(t *testing.T) {
	for name, stop := range map[string][2]string{
		"suspended workspace": {`UPDATE tenants SET is_active = false WHERE id = $1`, `UPDATE tenants SET is_active = true WHERE id = $1`},
		"deleted workspace":   {`UPDATE tenants SET deleted_at = now() WHERE id = $1`, `UPDATE tenants SET deleted_at = NULL WHERE id = $1`},
		"closed company":      {`UPDATE companies SET is_active = false WHERE tenant_id = $1`, `UPDATE companies SET is_active = true WHERE tenant_id = $1`},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.enqueue(t, f.ctx, hello("waits"))
			set := func(sql string) {
				t.Helper()
				if _, err := f.admin.Exec(f.bare, sql, tenant.FromContext(f.ctx).TenantID); err != nil {
					t.Fatal(err)
				}
			}
			set(stop[0])
			f.deliver(t)
			if n := len(f.box.Sent()); n != 0 {
				t.Fatalf("%d mails left", n)
			}
			if got := f.status(t, f.ctx, "waits"); got != mailqueue.StatusQueued {
				t.Fatalf("status = %q", got)
			}
			set(stop[1])
			f.deliver(t)
			if n := len(f.box.Sent()); n != 1 {
				t.Fatalf("%d mails left after it came back, want 1", n)
			}
		})
	}
}
