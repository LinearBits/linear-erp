//go:build integration

package textqueue_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/companytext"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/sms"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/textqueue"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/twiliofake"
)

var testSID = "AC" + strings.Repeat("a", 32)

const (
	testToken = "0123456789abcdef0123456789abcdef"
	mona      = "+201001234567"
)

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

type fixture struct {
	admin   *pgxpool.Pool
	pool    db.Pool
	tx      db.TxManager
	twilio  *twiliofake.Twilio
	account *companytext.Service
	clock   *clock
	queue   *textqueue.Queue
	ctx     context.Context
	bare    context.Context
}

// newFixture runs the queue on the roles production uses: the tenant role for a
// company's own work, the bypass role for the claim. Its company is in Egypt
// and has a text account that lets it send perDay texts.
func newFixture(t *testing.T, perDay int) *fixture {
	t.Helper()
	bare, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	f := &fixture{admin: testutil.OpenIntegrationPool(t, bare), twilio: &twiliofake.Twilio{}, clock: &clock{now: time.Now().UTC().Truncate(time.Microsecond)}, bare: bare}
	f.pool = testutil.OpenIntegrationRLSDBPool(t, bare)
	f.tx = typedrepo.NewTxManager(f.pool)
	f.account = companytext.New(testutil.Config(), f.pool, audit.NullWriter{}, f.twilio).WithClock(f.clock.Now)
	f.queue = textqueue.New(f.pool, f.tx, f.account, f.clock.Now)
	_, err := f.admin.Exec(bare, `DELETE FROM outbound_texts`)
	require.NoError(t, err)
	f.ctx = f.newCompany(t, "Egypt", perDay)
	t.Cleanup(func() { _, _ = f.admin.Exec(context.Background(), `DELETE FROM outbound_texts`) })
	return f
}

func (f *fixture) newCompany(t *testing.T, country string, perDay int) context.Context {
	t.Helper()
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(f.bare, t, f.admin, tenantID, companyID, "IT Text", "Nile Cafe")
	_, err := f.admin.Exec(f.bare, `UPDATE companies SET country = $2 WHERE id = $1`, companyID, country)
	require.NoError(t, err)
	ctx := tenant.WithScope(f.bare, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-text"})
	if perDay > 0 {
		_, err = f.account.Save(ctx, "Nile Cafe", country, companytext.Change{AccountSID: testSID, AuthToken: testToken, Sender: "NileCafe", TestTo: "+201000000000", PerDay: perDay})
		require.NoError(t, err)
	}
	return ctx
}

func (f *fixture) enqueue(t *testing.T, ctx context.Context, text textqueue.Text) bool {
	t.Helper()
	var fresh bool
	require.NoError(t, f.tx.WithTx(ctx, func(ctx context.Context, _ db.Tx) (err error) {
		fresh, err = f.queue.Enqueue(ctx, text)
		return err
	}))
	return fresh
}

func (f *fixture) deliver(t *testing.T) {
	t.Helper()
	_, err := f.queue.DeliverDue(f.bare)
	require.NoError(t, err)
}

func (f *fixture) status(t *testing.T, ctx context.Context, key string) string {
	t.Helper()
	status, err := f.queue.StatusOf(ctx, key)
	require.NoError(t, err)
	return status
}

// sent are the texts Twilio took after the account's own test text.
func (f *fixture) sent() []twiliofake.Text {
	var out []twiliofake.Text
	for _, text := range f.twilio.Texts() {
		if text.To != "+201000000000" {
			out = append(out, text)
		}
	}
	return out
}

func (f *fixture) history(t *testing.T, ctx context.Context, id string) []textqueue.Delivery {
	t.Helper()
	list, err := f.queue.ForRecord(ctx, "Thing", id)
	require.NoError(t, err)
	return list
}

func hello(key string) textqueue.Text {
	return textqueue.Text{DedupeKey: key, Kind: "test", EntityType: "Thing", EntityID: "t-1", To: "010 0123 4567", Body: "Nile Cafe: Hello\nthere"}
}

func TestSameEventSendsOneText(t *testing.T) {
	f := newFixture(t, 50)
	require.True(t, f.enqueue(t, f.ctx, hello("k")))
	require.False(t, f.enqueue(t, f.ctx, hello("k")), "the second enqueue of one event was taken as new")
	// Several workers at once: the claim hands each text to one of them.
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { _, _ = f.queue.DeliverDue(f.bare) })
	}
	wg.Wait()
	require.Equal(t, []twiliofake.Text{{AccountSID: testSID, Token: testToken, To: mona, From: "NileCafe", Body: "Nile Cafe: Hello there"}}, f.sent())
	require.Equal(t, textqueue.StatusSent, f.status(t, f.ctx, "k"))
	require.False(t, f.enqueue(t, f.ctx, hello("k")), "a sent event is not sent again")
	f.deliver(t)
	require.Len(t, f.sent(), 1)

	list := f.history(t, f.ctx, "t-1")
	require.Len(t, list, 1)
	require.Equal(t, mona, list[0].To)
	require.Equal(t, textqueue.StatusSent, list[0].Status)
	require.NotNil(t, list[0].SentAt)
}

func TestANumberThatCannotBeDialedIsNeverSent(t *testing.T) {
	f := newFixture(t, 50)
	bad := hello("bad")
	bad.To = "12 34"
	require.False(t, f.enqueue(t, f.ctx, bad))
	f.deliver(t)
	require.Empty(t, f.sent())
	list := f.history(t, f.ctx, "t-1")
	require.Len(t, list, 1)
	require.Equal(t, textqueue.StatusFailed, list[0].Status)
	require.Equal(t, textqueue.ReasonBadNumber, list[0].Error)
	require.Equal(t, "12 34", list[0].To, "staff see the number as it was typed")

	// A company in no country this server knows dials only numbers that name theirs.
	nowhere := f.newCompany(t, "", 50)
	require.False(t, f.enqueue(t, nowhere, hello("local")))
	abroad := hello("abroad")
	abroad.To = "+20 100 123 4567"
	require.True(t, f.enqueue(t, nowhere, abroad))
}

func TestAPassingFailureIsTriedAgainLater(t *testing.T) {
	f := newFixture(t, 50)
	f.twilio.Down(true)
	require.True(t, f.enqueue(t, f.ctx, hello("k")))
	f.deliver(t)
	require.Equal(t, textqueue.StatusQueued, f.status(t, f.ctx, "k"))
	require.Equal(t, sms.ReasonUnreachable, f.history(t, f.ctx, "t-1")[0].Error)
	calls := f.twilio.Calls()
	f.deliver(t)
	require.Equal(t, calls, f.twilio.Calls(), "it waits before the next attempt")

	f.twilio.Down(false)
	f.clock.Add(61 * time.Second)
	f.deliver(t)
	require.Equal(t, textqueue.StatusSent, f.status(t, f.ctx, "k"))
	require.Len(t, f.sent(), 1)
	account, err := f.account.Get(f.ctx)
	require.NoError(t, err)
	require.Equal(t, 1, account.SentToday, "a failed attempt is not counted")
}

func TestItGivesUpAfterTheLastAttemptOrWhenTooLate(t *testing.T) {
	f := newFixture(t, 50)
	f.twilio.Down(true)
	late := hello("late")
	late.ExpiresAt = f.clock.Now().Add(3 * time.Minute)
	require.True(t, f.enqueue(t, f.ctx, late))
	f.deliver(t)
	require.Equal(t, textqueue.StatusQueued, f.status(t, f.ctx, "late"))
	f.clock.Add(61 * time.Second)
	f.deliver(t)
	require.Equal(t, textqueue.StatusFailed, f.status(t, f.ctx, "late"), "the next attempt would come after it expires")

	old := hello("old")
	old.ExpiresAt = f.clock.Now().Add(time.Minute)
	require.True(t, f.enqueue(t, f.ctx, old))
	f.clock.Add(2 * time.Minute)
	f.twilio.Down(false)
	f.deliver(t)
	require.Equal(t, textqueue.StatusFailed, f.status(t, f.ctx, "old"))
	require.Empty(t, f.sent())
}

func TestARefusedNumberFailsAtOnce(t *testing.T) {
	f := newFixture(t, 50)
	f.twilio.Refuse(mona, 21614, "'To' number is not a valid mobile number")
	require.True(t, f.enqueue(t, f.ctx, hello("k")))
	f.deliver(t)
	require.Equal(t, textqueue.StatusFailed, f.status(t, f.ctx, "k"))
	require.Equal(t, sms.ReasonNumber, f.history(t, f.ctx, "t-1")[0].Error)
	f.clock.Add(24 * time.Hour)
	calls := f.twilio.Calls()
	f.deliver(t)
	require.Equal(t, calls, f.twilio.Calls(), "it is not tried again")
}

func TestAStoppedNumberGetsNoText(t *testing.T) {
	f := newFixture(t, 50)
	// Twilio knows of a STOP this server never saw.
	f.twilio.Refuse(mona, 21610, "Attempt to send to unsubscribed recipient")
	require.True(t, f.enqueue(t, f.ctx, hello("first")))
	f.deliver(t)
	require.Equal(t, textqueue.StatusFailed, f.status(t, f.ctx, "first"))
	stopped, err := f.account.Stopped(f.ctx, mona)
	require.NoError(t, err)
	require.True(t, stopped, "Twilio's refusal puts the number on the stop list")

	calls := f.twilio.Calls()
	require.True(t, f.enqueue(t, f.ctx, hello("second")))
	f.deliver(t)
	require.Equal(t, calls, f.twilio.Calls(), "Twilio is not asked about a stopped number")
	list := f.history(t, f.ctx, "t-1")
	require.Len(t, list, 2)
	require.Equal(t, textqueue.StatusFailed, list[0].Status)
	require.Equal(t, sms.ReasonStopped, list[0].Error)

	// Another company may still text the same phone.
	other := f.newCompany(t, "EG", 50)
	require.True(t, f.enqueue(t, other, hello("theirs")))
	stopped, err = f.account.Stopped(other, mona)
	require.NoError(t, err)
	require.False(t, stopped)

	require.NoError(t, f.account.Start(f.ctx, mona))
	require.True(t, f.enqueue(t, f.ctx, hello("third")))
	f.deliver(t)
	require.Greater(t, f.twilio.Calls(), calls, "after START the number is asked for again")
}

func TestTheCompanysDailyNumberHoldsTextsUntilTomorrow(t *testing.T) {
	f := newFixture(t, 2)
	for _, key := range []string{"a", "b", "c"} {
		text := hello(key)
		text.ExpiresAt = f.clock.Now().Add(48 * time.Hour)
		require.True(t, f.enqueue(t, f.ctx, text))
		if key == "c" {
			soon := hello("soon")
			soon.ExpiresAt = f.clock.Now().Add(time.Minute)
			require.True(t, f.enqueue(t, f.ctx, soon))
		}
		f.deliver(t)
	}
	require.Len(t, f.sent(), 2)
	require.Equal(t, textqueue.StatusSent, f.status(t, f.ctx, "a"))
	require.Equal(t, textqueue.StatusSent, f.status(t, f.ctx, "b"))
	require.Equal(t, textqueue.StatusQueued, f.status(t, f.ctx, "c"))
	require.Equal(t, textqueue.StatusFailed, f.status(t, f.ctx, "soon"), "one that cannot wait for tomorrow has failed")
	var reason string
	var attempts int
	require.NoError(t, f.admin.QueryRow(f.bare, `SELECT error, attempts FROM outbound_texts WHERE dedupe_key = 'c'`).Scan(&reason, &attempts))
	require.Contains(t, reason, "reached the 2 texts")
	require.Zero(t, attempts, "waiting for tomorrow costs no attempt")

	f.clock.Add(24 * time.Hour)
	f.deliver(t)
	require.Len(t, f.sent(), 3)
	require.Equal(t, textqueue.StatusSent, f.status(t, f.ctx, "c"))
}

func TestWithoutAnAccountNothingLeaves(t *testing.T) {
	f := newFixture(t, 0)
	on, err := f.queue.Available(f.ctx)
	require.NoError(t, err)
	require.False(t, on)
	require.True(t, f.enqueue(t, f.ctx, hello("k")))
	f.deliver(t)
	require.Equal(t, textqueue.StatusFailed, f.status(t, f.ctx, "k"))
	require.Contains(t, f.history(t, f.ctx, "t-1")[0].Error, "no longer has a text message account")
	require.Zero(t, f.twilio.Calls())
}

func TestScheduleMovesAReminderAndCancelWithdrawsIt(t *testing.T) {
	f := newFixture(t, 50)
	reminder := hello("reminder")
	reminder.SendAt = f.clock.Now().Add(time.Hour)
	schedule := func(text textqueue.Text) {
		require.NoError(t, f.tx.WithTx(f.ctx, func(ctx context.Context, _ db.Tx) error {
			_, err := f.queue.Schedule(ctx, text)
			return err
		}))
	}
	schedule(reminder)
	f.deliver(t)
	require.Empty(t, f.sent(), "it is not due yet")

	reminder.SendAt, reminder.Body = f.clock.Now().Add(2*time.Hour), "Nile Cafe: See you at 5"
	schedule(reminder)
	f.clock.Add(90 * time.Minute)
	f.deliver(t)
	require.Empty(t, f.sent(), "it moved with its booking")
	f.clock.Add(time.Hour)
	f.deliver(t)
	require.Len(t, f.sent(), 1)
	require.Equal(t, "Nile Cafe: See you at 5", f.sent()[0].Body)
	schedule(reminder)
	f.clock.Add(3 * time.Hour)
	f.deliver(t)
	require.Len(t, f.sent(), 1, "a sent reminder is not sent again")

	require.True(t, f.enqueue(t, f.ctx, hello("withdrawn")))
	require.NoError(t, f.queue.Cancel(f.ctx, "withdrawn"))
	f.deliver(t)
	require.Equal(t, textqueue.StatusCancelled, f.status(t, f.ctx, "withdrawn"))
	require.Len(t, f.sent(), 1)
}

func TestHandlerIsAskedBeforeATextLeavesAndToldAfter(t *testing.T) {
	f := newFixture(t, 50)
	wanted := true
	var outcomes []string
	f.queue.Handle("asked", textqueue.Handler{
		StillWanted: func(_ context.Context, m textqueue.Stored) (bool, error) {
			require.Equal(t, mona, m.To)
			return wanted, nil
		},
		Settled: func(_ context.Context, m textqueue.Stored, outcome textqueue.Outcome) error {
			outcomes = append(outcomes, m.DedupeKey+"="+outcome.Status)
			return nil
		},
		Forget: true,
	})
	text := hello("yes")
	text.Kind, text.Body = "asked", "Nile Cafe: your link https://example.com/#secret"
	require.True(t, f.enqueue(t, f.ctx, text))
	f.deliver(t)
	wanted = false
	text.DedupeKey = "no"
	require.True(t, f.enqueue(t, f.ctx, text))
	f.deliver(t)
	require.Equal(t, []string{"yes=sent", "no=cancelled"}, outcomes)
	require.Len(t, f.sent(), 1)
	var kept int
	require.NoError(t, f.admin.QueryRow(f.bare, `SELECT count(*) FROM outbound_texts WHERE body <> ''`).Scan(&kept))
	require.Zero(t, kept, "a text with a link does not keep its words once it is settled")
}

func TestAnotherWorkspaceSeesNoText(t *testing.T) {
	f := newFixture(t, 50)
	require.True(t, f.enqueue(t, f.ctx, hello("k")))
	other := f.newCompany(t, "EG", 50)
	require.Empty(t, f.history(t, other, "t-1"))
	require.Empty(t, f.status(t, other, "k"))
	require.NoError(t, f.queue.Cancel(other, "k"))
	require.Equal(t, textqueue.StatusQueued, f.status(t, f.ctx, "k"))
}

func TestOneNumberGetsOnlySoManyTextsADay(t *testing.T) {
	f := newFixture(t, 50)
	for i := range textqueue.MaxToOneNumberADay {
		require.True(t, f.enqueue(t, f.ctx, hello(fmt.Sprint("k", i))))
	}
	require.False(t, f.enqueue(t, f.ctx, hello("one too many")))
	list := f.history(t, f.ctx, "t-1")
	require.Equal(t, textqueue.StatusFailed, list[0].Status)
	require.Equal(t, textqueue.ReasonTooMany, list[0].Error)
	someoneElse := hello("someone else")
	someoneElse.To = "+20 100 765 4321"
	require.True(t, f.enqueue(t, f.ctx, someoneElse))
	f.deliver(t)
	require.Len(t, f.sent(), textqueue.MaxToOneNumberADay+1)
}

func TestConcurrentTextsShareTheLastSlotForANumber(t *testing.T) {
	f := newFixture(t, 50)
	for i := range textqueue.MaxToOneNumberADay - 1 {
		require.True(t, f.enqueue(t, f.ctx, hello(fmt.Sprint("earlier-", i))))
	}
	var wg sync.WaitGroup
	var results [4]struct {
		queued bool
		err    error
	}
	start := make(chan struct{})
	for i := range results {
		wg.Go(func() {
			msg := hello(fmt.Sprint("simultaneous-", i))
			if i%2 == 0 {
				msg.To = mona
			}
			<-start
			results[i].queued, results[i].err = f.queue.Enqueue(f.ctx, msg)
		})
	}
	close(start)
	wg.Wait()
	accepted := 0
	for _, result := range results {
		require.NoError(t, result.err)
		if result.queued {
			accepted++
		}
	}
	require.Equal(t, 1, accepted)
	f.deliver(t)
	require.Len(t, f.sent(), textqueue.MaxToOneNumberADay)
}
