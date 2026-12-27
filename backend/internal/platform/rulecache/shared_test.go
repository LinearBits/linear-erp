package rulecache

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

func newShared(t *testing.T) *Shared[string] {
	t.Helper()
	shared := NewShared[string](time.Minute, 100)
	t.Cleanup(shared.Close)
	return shared
}

func read(t *testing.T, shared *Shared[string], ctx context.Context, value string) string {
	t.Helper()
	got, err := shared.Load(ctx, "live", func() (string, error) { return value, nil })
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestSharedKeepsAValueUntilItsCompanyChanges(t *testing.T) {
	shared := newShared(t)
	first, second := scoped(context.Background(), "keep", "c1"), scoped(context.Background(), "keep", "c2")
	read(t, shared, first, "v1")
	read(t, shared, second, "other")
	if got := read(t, shared, first, "v2"); got != "v1" {
		t.Fatalf("a kept value was read again: %q", got)
	}
	Forget(first)
	if got := read(t, shared, first, "v2"); got != "v2" {
		t.Fatalf("after a change the company still reads %q", got)
	}
	if got := read(t, shared, second, "v2"); got != "other" {
		t.Fatalf("a change of one company dropped another's value: %q", got)
	}
}

func TestSharedForgetsATenantWideChangeForEveryCompany(t *testing.T) {
	shared := newShared(t)
	company := scoped(context.Background(), "wide", "c1")
	read(t, shared, company, "v1")
	Forget(scoped(context.Background(), "wide", ""))
	if got := read(t, shared, company, "v2"); got != "v2" {
		t.Fatalf("a change of the workspace left %q in place", got)
	}
}

func TestSharedDoesNotKeepAReadThatAChangeOvertook(t *testing.T) {
	shared := newShared(t)
	ctx := scoped(context.Background(), "overtaken", "c1")
	got, err := shared.Load(ctx, "live", func() (string, error) {
		Forget(ctx) // published while this read was on its way
		return "old", nil
	})
	if err != nil || got != "old" {
		t.Fatalf("got %q, %v", got, err)
	}
	if got := read(t, shared, ctx, "new"); got != "new" {
		t.Fatalf("the read from before the change was kept: %q", got)
	}
}

func TestSharedDoesNotKeepWhatAnOlderTransactionReads(t *testing.T) {
	shared := newShared(t)
	ctx := scoped(context.Background(), "snapshot", "c1")
	Forget(ctx)
	inTx := db.ContextWithTx(ctx, openTx{})
	if got := read(t, shared, inTx, "old"); got != "old" {
		t.Fatalf("got %q", got)
	}
	if got := read(t, shared, ctx, "new"); got != "new" {
		t.Fatalf("what a transaction from before the change read was kept: %q", got)
	}
	if got := read(t, shared, ctx, "newer"); got != "new" {
		t.Fatalf("a read from after the change was not kept: %q", got)
	}
}

// A shop that has just changed a rule goes on selling: every sale is a
// transaction, and it must not read all its rules anew for a minute.
func TestSharedKeepsWhatATransactionFromAfterTheChangeReads(t *testing.T) {
	shared := newShared(t)
	ctx := scoped(context.Background(), "begun", "c1")
	before := db.ContextWithTx(ctx, db.BegunAt(openTx{}, time.Now()))
	Forget(ctx)
	after := db.ContextWithTx(ctx, db.BegunAt(openTx{}, time.Now()))
	if got := read(t, shared, before, "old"); got != "old" {
		t.Fatalf("got %q", got)
	}
	if got := read(t, shared, after, "new"); got != "new" {
		t.Fatalf("what a transaction from before the change read was kept: %q", got)
	}
	if got := read(t, shared, ctx, "newer"); got != "new" {
		t.Fatalf("what a transaction from after the change read was not kept: %q", got)
	}
}

func TestSharedNeverJoinsAReadFromBeforeAChange(t *testing.T) {
	shared := newShared(t)
	ctx := scoped(context.Background(), "joined", "c1")
	reading, publish := make(chan struct{}), make(chan struct{})
	var before sync.WaitGroup
	before.Add(1)
	go func() {
		defer before.Done()
		_, _ = shared.Load(ctx, "live", func() (string, error) {
			close(reading)
			<-publish
			return "old", nil
		})
	}()
	<-reading
	Forget(ctx)
	if got := read(t, shared, ctx, "new"); got != "new" {
		t.Fatalf("a request after the change waited for the read from before it: %q", got)
	}
	close(publish)
	before.Wait()
	if got := read(t, shared, ctx, "newer"); got != "new" {
		t.Fatalf("the slow read replaced the new value: %q", got)
	}
}

func TestSharedDoesNotKeepAFailure(t *testing.T) {
	shared := newShared(t)
	ctx := scoped(context.Background(), "failing", "c1")
	broken := errors.New("no connection")
	if _, err := shared.Load(ctx, "live", func() (string, error) { return "", broken }); !errors.Is(err, broken) {
		t.Fatalf("got %v", err)
	}
	if got := read(t, shared, ctx, "v1"); got != "v1" {
		t.Fatalf("got %q", got)
	}
}

func TestForgetInATransactionIsAnnouncedAgainAfterTheCommit(t *testing.T) {
	shared := newShared(t)
	ctx := scoped(context.Background(), "commit", "c1")
	txCtx, hooks := db.ContextWithCommitHooks(ctx)
	Forget(txCtx)
	// Another request reads between the write and its commit.
	recent.mu.Lock()
	delete(recent.at, scopePrefix("commit", "c1"))
	recent.mu.Unlock()
	read(t, shared, ctx, "old")
	hooks.Run()
	if got := read(t, shared, ctx, "new"); got != "new" {
		t.Fatalf("the commit left %q in place", got)
	}
}

type openTx struct{ pgx.Tx }

// Every write of a busy company asks for the same value. When the one request
// that reads it for all of them goes away, the others must not fail with it.
func TestSharedDoesNotPassOnTheFailureOfAnotherRequest(t *testing.T) {
	shared := newShared(t)
	ctx := scoped(context.Background(), "gone", "c1")
	reading, leave := make(chan struct{}), make(chan struct{})
	first := make(chan error, 1)
	go func() {
		_, err := shared.Load(ctx, "live", func() (string, error) {
			close(reading)
			<-leave
			return "", context.Canceled
		})
		first <- err
	}()
	<-reading
	second := make(chan string, 1)
	go func() {
		got, _ := shared.Load(ctx, "live", func() (string, error) { return "v1", nil })
		second <- got
	}()
	time.Sleep(20 * time.Millisecond)
	close(leave)
	if err := <-first; !errors.Is(err, context.Canceled) {
		t.Errorf("the request that went away got %v", err)
	}
	if got := <-second; got != "v1" {
		t.Errorf("the request that waited for it got %q", got)
	}
}

// A transaction holds a connection. Waiting with it for a request that waits
// for a connection would stop them both.
func TestSharedNeverMakesATransactionWait(t *testing.T) {
	shared := newShared(t)
	ctx := scoped(context.Background(), "waiting", "c1")
	reading, release := make(chan struct{}), make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = shared.Load(ctx, "live", func() (string, error) {
			close(reading)
			<-release
			return "slow", nil
		})
	}()
	<-reading
	got := make(chan string, 1)
	go func() {
		value, _ := shared.Load(db.ContextWithTx(ctx, openTx{}), "live", func() (string, error) { return "own", nil })
		got <- value
	}()
	select {
	case value := <-got:
		if value != "own" {
			t.Errorf("the transaction got %q", value)
		}
	case <-time.After(5 * time.Second):
		t.Error("the transaction waits for the other request")
	}
	close(release)
	<-done
}
