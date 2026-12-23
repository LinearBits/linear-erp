//go:build integration

package jobs

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

func replica(db *pgxpool.Pool, key string, lockKey int64, at time.Duration, job func(context.Context) error) *dailyJob {
	return &dailyJob{db: db, ledger: pgRunLedger{db: db}, key: key, lockKey: lockKey, at: at, now: time.Now, lock: withJobLock, job: job}
}

// Two servers that start hours after the scheduled time run the job once
// between them, and a third start later the same day finds it done.
func TestMissedDailyRunHappensOnceAcrossReplicas(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	key, lockKey := "it-"+uuid.NewString(), time.Now().UnixNano()
	at := time.Duration(time.Now().UTC().Add(-3*time.Hour).Hour()) * time.Hour
	var runs atomic.Int32
	job := func(context.Context) error {
		runs.Add(1)
		time.Sleep(50 * time.Millisecond)
		return nil
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			r := replica(db, key, lockKey, at, job)
			for range 3 {
				r.resume = time.Time{}
				r.look(ctx, false)
				time.Sleep(40 * time.Millisecond)
			}
		})
	}
	wg.Wait()
	restarted := replica(db, key, lockKey, at, job)
	restarted.look(ctx, false)
	if runs.Load() != 1 {
		t.Fatalf("ran %d times, want once", runs.Load())
	}
	if !restarted.resume.After(time.Now()) {
		t.Fatalf("looks again at %v", restarted.resume)
	}
	latest, err := LatestRuns(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	run := latest[key]
	if run.Status != RunOK || run.StartedBy != StartedByCatchUp || run.Attempts != 1 || run.LastSuccess == nil {
		t.Fatalf("recorded %+v", run)
	}

	// The lock is free as soon as the run ends, so an operator's run starts.
	restarted.look(ctx, true)
	if runs.Load() != 2 {
		t.Fatalf("ran %d times after an operator asked", runs.Load())
	}
}

func TestFailedAndInterruptedRunsAreRecorded(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	key := "it-" + uuid.NewString()
	job := replica(db, key, time.Now().UnixNano(), 0, func(context.Context) error { return errors.New("no rates for today") })
	job.look(ctx, false)
	latest, err := LatestRuns(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	if run := latest[key]; run.Status != RunFailed || run.Error != "no rates for today" || run.LastSuccess != nil {
		t.Fatalf("recorded %+v", run)
	}

	stopped, stop := context.WithCancel(ctx)
	job.job = func(context.Context) error { stop(); return stopped.Err() }
	job.look(stopped, true)
	slot := latestDailyRun(time.Now(), 0)
	run, err := pgRunLedger{db: db}.find(ctx, key, slot)
	if err != nil {
		t.Fatal(err)
	}
	if run == nil || run.Status != RunInterrupted || run.Attempts != 1 || run.FinishedAt == nil {
		t.Fatalf("a run stopped by a shutdown was recorded as %+v", run)
	}

	if _, err := db.Exec(ctx, `UPDATE job_runs SET started_at = now() - interval '91 days' WHERE job_key = $1`, key); err != nil {
		t.Fatal(err)
	}
	if err := purgeOldJobRuns(ctx, db); err != nil {
		t.Fatal(err)
	}
	if run, err := (pgRunLedger{db: db}).find(ctx, key, slot); err != nil || run != nil {
		t.Fatalf("an old run stayed: %+v %v", run, err)
	}
}
