//go:build integration

package mailqueue_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/mailallowance"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/mailbox"
)

// wholeMail is a mailbox as the installation's own sender.
type wholeMail struct{ *mailbox.Box }

func (w wholeMail) Send(ctx context.Context, to, subject, html string) error {
	_, err := w.SendMessage(ctx, email.Message{To: []string{to}, Subject: subject, HTML: html})
	return err
}

func (f *fixture) countToday(t *testing.T, ctx context.Context) int {
	t.Helper()
	var n int
	if err := f.admin.QueryRow(f.bare, `SELECT COALESCE(sum(sent), 0) FROM workspace_mail_days WHERE tenant_id = $1`, tenant.FromContext(ctx).TenantID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A workspace at its number for the day stops, others go on, and two senders at
// once do not get past it.
func TestAWorkspaceSendsAsManyAsItMayInADay(t *testing.T) {
	f := newFixture(t)
	allowance := mailallowance.New(f.pool, 5)
	other := f.newCompany(t)

	var wg sync.WaitGroup
	var taken, refused atomic.Int32
	for range 12 {
		wg.Go(func() {
			err := allowance.Take(f.ctx, 1)
			var refusal *email.Refusal
			switch {
			case err == nil:
				taken.Add(1)
			case errors.As(err, &refusal) && refusal.Again.After(time.Now()) && strings.Contains(refusal.Reason, "5 emails"):
				refused.Add(1)
			default:
				t.Errorf("take: %v", err)
			}
		})
	}
	wg.Wait()
	if taken.Load() != 5 || refused.Load() != 7 || f.countToday(t, f.ctx) != 5 {
		t.Fatalf("taken %d, refused %d, stored %d", taken.Load(), refused.Load(), f.countToday(t, f.ctx))
	}
	if err := allowance.Take(other, 6); err == nil {
		t.Error("one mail to more people than a day allows went through")
	}
	if err := allowance.Take(other, 5); err != nil {
		t.Errorf("another workspace: %v", err)
	}
	allowance.GiveBack(f.ctx, 2)
	if err := allowance.Take(f.ctx, 2); err != nil {
		t.Errorf("after two came back: %v", err)
	}
	if err := allowance.Take(f.bare, 100); err != nil {
		t.Errorf("the installation's own mail: %v", err)
	}

	var seen int
	if err := f.pool.QueryRow(other, `SELECT count(*) FROM workspace_mail_days`).Scan(&seen); err != nil || seen != 1 {
		t.Errorf("a workspace sees %d counts: %v", seen, err)
	}
	if err := mailallowance.Purge(tenant.BypassContext(f.bare), f.pool, time.Now().Add(91*24*time.Hour), 90*24*time.Hour); err != nil || f.countToday(t, f.ctx) != 0 {
		t.Errorf("purge: %v, %d left", err, f.countToday(t, f.ctx))
	}
}

// A mail can leave in the middle of a save, as an order's does when it is
// approved. It stays counted when that save is undone.
func TestAMailInTheMiddleOfASaveIsCounted(t *testing.T) {
	f := newFixture(t)
	allowance, undone := mailallowance.New(f.pool, 5), errors.New("undone")
	err := f.tx.WithTx(f.ctx, func(ctx context.Context, _ db.Tx) error {
		if err := allowance.Take(ctx, 2); err != nil {
			return err
		}
		allowance.GiveBack(ctx, 1)
		return undone
	})
	if !errors.Is(err, undone) || f.countToday(t, f.ctx) != 1 {
		t.Fatalf("answered %v, counted %d", err, f.countToday(t, f.ctx))
	}
}

// What waits in the queue leaves the next day and loses no attempt over it. A
// mail under the installation's own name never leaves, and says why.
func TestTheQueueWaitsForTheNextDay(t *testing.T) {
	f := newFixture(t)
	f.queue = mailqueue.New(f.pool, f.tx, email.NewService(wholeMail{f.box}).WithSharedRules(mailallowance.New(f.pool, 1), []string{"LinearBits"}), f.clock.Now)
	first, second, posing := hello("first"), hello("second"), hello("false")
	second.SendAt = f.clock.Now().Add(time.Second)
	posing.FromName = "Linear-Bits Support"
	f.enqueue(t, f.ctx, first)
	f.enqueue(t, f.ctx, second)
	f.enqueue(t, f.ctx, posing)
	f.clock.Add(2 * time.Second)
	f.deliver(t)

	var status, reason string
	var attempts int
	var wait time.Duration
	read := func(key string) {
		t.Helper()
		var at time.Time
		if err := f.admin.QueryRow(f.bare, `SELECT status, error, attempts, send_at FROM outbound_emails WHERE dedupe_key = $1 AND tenant_id = $2`,
			key, tenant.FromContext(f.ctx).TenantID).Scan(&status, &reason, &attempts, &at); err != nil {
			t.Fatal(err)
		}
		wait = at.Sub(f.clock.Now())
	}
	if len(f.box.Sent()) != 1 {
		t.Fatalf("sent %d, want 1", len(f.box.Sent()))
	}
	read("second")
	if f.status(t, f.ctx, "first") != mailqueue.StatusSent {
		read("first")
	}
	if status != mailqueue.StatusQueued || attempts != 0 || wait <= 0 || wait > 24*time.Hour || !strings.Contains(reason, "1 emails it may send in a day") {
		t.Fatalf("the one over the limit: %s after %d attempts, in %s: %s", status, attempts, wait, reason)
	}
	read("false")
	if status != mailqueue.StatusFailed || !strings.Contains(reason, `"LinearBits"`) {
		t.Fatalf("the one with a false name: %s: %s", status, reason)
	}
}
