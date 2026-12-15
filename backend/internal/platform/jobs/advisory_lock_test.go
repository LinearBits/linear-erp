package jobs

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

type jobEventRecorder struct {
	mu     sync.Mutex
	events []string
}

func (recorder *jobEventRecorder) Enabled(context.Context, slog.Level) bool { return true }

func (recorder *jobEventRecorder) Handle(_ context.Context, record slog.Record) error {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	recorder.events = append(recorder.events, record.Message)
	return nil
}

func (recorder *jobEventRecorder) WithAttrs([]slog.Attr) slog.Handler { return recorder }
func (recorder *jobEventRecorder) WithGroup(string) slog.Handler      { return recorder }

func (recorder *jobEventRecorder) has(event string) bool {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	for _, recorded := range recorder.events {
		if recorded == event {
			return true
		}
	}
	return false
}

func newJobEventTestContext() (context.Context, *jobEventRecorder) {
	recorder := &jobEventRecorder{}
	return logging.WithLogger(context.Background(), slog.New(recorder)), recorder
}

func unlockFailingJobLock(unlockErr error) jobLockRunner {
	return func(
		ctx context.Context,
		_ dbpkg.Pool,
		_ string,
		_ int64,
		fn func(context.Context),
	) (bool, error) {
		fn(ctx)
		return true, unlockErr
	}
}

type blockingAdvisoryLockRow struct {
	ctx context.Context
}

func (row blockingAdvisoryLockRow) Scan(...any) error {
	<-row.ctx.Done()
	return row.ctx.Err()
}

type blockingAdvisoryLockSession struct {
	execInitialErr error
}

func (session *blockingAdvisoryLockSession) QueryRow(
	ctx context.Context,
	_ string,
	_ ...any,
) pgx.Row {
	return blockingAdvisoryLockRow{ctx: ctx}
}

func (session *blockingAdvisoryLockSession) Exec(
	ctx context.Context,
	_ string,
	_ ...any,
) (pgconn.CommandTag, error) {
	session.execInitialErr = ctx.Err()
	<-ctx.Done()
	return pgconn.CommandTag{}, ctx.Err()
}

func TestWithJobLock_NilPoolRunsForTests(t *testing.T) {
	called := false
	ran, err := withJobLock(context.Background(), nil, "test", 1, func(context.Context) {
		called = true
	})
	if err != nil || !ran || !called {
		t.Fatalf("withJobLock = (ran=%v, err=%v, called=%v), want successful run", ran, err, called)
	}
}

func TestWithJobLock_UnsupportedPoolFailsClosed(t *testing.T) {
	called := false
	ran, err := withJobLock(
		context.Background(),
		&softDeletePurgePool{},
		"test",
		1,
		func(context.Context) { called = true },
	)
	if err == nil || ran || called {
		t.Fatalf("withJobLock = (ran=%v, err=%v, called=%v), want closed failure", ran, err, called)
	}
}

func TestRecordJobLockFailure_MarksJobUnhealthy(t *testing.T) {
	health := NewJobHealthStore()
	recordJobLockFailure(context.Background(), "archival", errors.New("lock failed"), health)
	if got := health.Statuses()["archival"]; got != "recent_failure" {
		t.Fatalf("health status = %q, want recent_failure", got)
	}
}

func TestTryJobAdvisoryLock_RespectsParentCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	locked, err := tryJobAdvisoryLock(ctx, &blockingAdvisoryLockSession{}, 1, time.Second)
	if !errors.Is(err, context.Canceled) || locked {
		t.Fatalf("tryJobAdvisoryLock = (locked=%v, err=%v), want cancelled and unlocked", locked, err)
	}
}

func TestTryJobAdvisoryLock_HasOwnDeadline(t *testing.T) {
	started := time.Now()
	locked, err := tryJobAdvisoryLock(
		context.Background(),
		&blockingAdvisoryLockSession{},
		1,
		10*time.Millisecond,
	)
	if !errors.Is(err, context.DeadlineExceeded) || locked {
		t.Fatalf("tryJobAdvisoryLock = (locked=%v, err=%v), want deadline and unlocked", locked, err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("lock query exceeded bounded deadline: %v", elapsed)
	}
}

func TestReleaseJobAdvisoryLock_IgnoresParentCancellationButHasOwnDeadline(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	session := &blockingAdvisoryLockSession{}
	started := time.Now()
	err := releaseJobAdvisoryLock(ctx, session, 1, 10*time.Millisecond)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("releaseJobAdvisoryLock error = %v, want deadline exceeded", err)
	}
	if session.execInitialErr != nil {
		t.Fatalf("unlock inherited parent cancellation: %v", session.execInitialErr)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("unlock query exceeded bounded deadline: %v", elapsed)
	}
}
