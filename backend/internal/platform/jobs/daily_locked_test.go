package jobs

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
)

func TestNextDailyRun(t *testing.T) {
	at := 2 * time.Hour
	cases := []struct {
		now  string
		want string
	}{
		{"2026-09-25T00:30:00Z", "2026-09-25T02:00:00Z"},
		{"2026-09-25T02:00:00Z", "2026-09-26T02:00:00Z"},
		{"2026-09-25T13:00:00Z", "2026-09-26T02:00:00Z"},
		// Non-UTC input is normalized to the UTC wall clock.
		{"2026-09-25T04:30:00+03:00", "2026-09-25T02:00:00Z"},
	}
	for _, tc := range cases {
		now, _ := time.Parse(time.RFC3339, tc.now)
		want, _ := time.Parse(time.RFC3339, tc.want)
		// 04:30+03:00 is 01:30Z, so that day's 02:00Z is next.
		if got := nextDailyRun(now, at); !got.Equal(want) {
			t.Errorf("nextDailyRun(%s) = %s, want %s", tc.now, got, want)
		}
	}
}

// memoryLedger is the job_runs table of a test server; it outlives a "restart".
type memoryLedger map[time.Time]*JobRun

func (l memoryLedger) find(_ context.Context, _ string, slot time.Time) (*JobRun, error) {
	if run := l[slot]; run != nil {
		kept := *run
		return &kept, nil
	}
	return nil, nil
}

func (l memoryLedger) start(_ context.Context, key string, slot, now time.Time, by RunStarter) (*JobRun, error) {
	run := &JobRun{JobKey: key, ScheduledFor: slot, StartedAt: now, Status: RunRunning, StartedBy: by, Attempts: 1}
	if old := l[slot]; old != nil {
		run.Attempts = old.Attempts + 1
	}
	l[slot] = run
	kept := *run
	return &kept, nil
}

func (l memoryLedger) finish(_ context.Context, run *JobRun, status RunStatus, now time.Time, err error) error {
	run.Status, run.FinishedAt = status, &now
	if err != nil {
		run.Error = err.Error()
	}
	if status == RunInterrupted {
		run.Attempts--
	}
	kept := *run
	l[run.ScheduledFor] = &kept
	return nil
}

// dailyServer is one server process running a daily 02:00 UTC job.
type dailyServer struct {
	*dailyJob
	clock time.Time
	ran   []time.Time
	fail  error
}

func startServer(ledger memoryLedger, at time.Time) *dailyServer {
	s := &dailyServer{clock: at}
	s.dailyJob = &dailyJob{
		ledger: ledger, key: "nightly", at: 2 * time.Hour,
		now: func() time.Time { return s.clock },
		job: func(context.Context) error {
			s.ran = append(s.ran, s.clock)
			return s.fail
		},
		lock: func(ctx context.Context, _ dbpkg.Pool, _ string, _ int64, fn func(context.Context)) (bool, error) {
			fn(ctx)
			return true, nil
		},
	}
	return s
}

// upTo moves the clock minute by minute, looking each time as RunDailyAt does.
func (s *dailyServer) upTo(until time.Time) {
	for ; !s.clock.After(until); s.clock = s.clock.Add(time.Minute) {
		s.look(context.Background(), false)
	}
}

func at(day, hour, minute int) time.Time {
	return time.Date(2026, 9, day, hour, minute, 0, 0, time.UTC)
}

func assertRuns(t *testing.T, s *dailyServer, want ...time.Time) {
	t.Helper()
	if !slices.Equal(s.ran, want) {
		t.Fatalf("ran at %v, want %v", s.ran, want)
	}
}

func TestDailyJobRunsOnceADayOnTime(t *testing.T) {
	ledger := memoryLedger{at(24, 2, 0): {Status: RunOK, Attempts: 1}}
	s := startServer(ledger, at(25, 0, 0))
	s.upTo(at(27, 1, 0))
	assertRuns(t, s, at(25, 2, 0), at(26, 2, 0))
	if by := ledger[at(26, 2, 0)].StartedBy; by != StartedBySchedule {
		t.Fatalf("started by %s", by)
	}
}

func TestDailyJobCatchesUpWhenTheServerWasOff(t *testing.T) {
	ledger := memoryLedger{at(20, 2, 0): {Status: RunOK, Attempts: 1}}
	s := startServer(ledger, at(25, 9, 0))
	s.upTo(at(25, 18, 0))
	assertRuns(t, s, at(25, 9, 0))
	if by := ledger[at(25, 2, 0)].StartedBy; by != StartedByCatchUp {
		t.Fatalf("started by %s", by)
	}
	restarted := startServer(ledger, at(25, 19, 0))
	restarted.upTo(at(26, 1, 0))
	assertRuns(t, restarted)
}

func TestDailyJobRetriesAFailureThenWaitsForTheNextDay(t *testing.T) {
	ledger := memoryLedger{}
	s := startServer(ledger, at(25, 2, 0))
	s.fail = errors.New("database away")
	s.upTo(at(26, 1, 0))
	assertRuns(t, s, at(25, 2, 0), at(25, 2, 5), at(25, 2, 20), at(25, 3, 20))
	if run := ledger[at(25, 2, 0)]; run.Status != RunFailed || run.Attempts != 4 || run.Error != "database away" {
		t.Fatalf("recorded %+v", run)
	}
	s.fail = nil
	s.upTo(at(26, 12, 0))
	assertRuns(t, s, at(25, 2, 0), at(25, 2, 5), at(25, 2, 20), at(25, 3, 20), at(26, 2, 0))
}

func TestDailyJobStopsRetryingOnceItSucceeds(t *testing.T) {
	s := startServer(memoryLedger{}, at(25, 2, 0))
	s.fail = errors.New("busy")
	s.upTo(at(25, 2, 1))
	s.fail = nil
	s.upTo(at(26, 1, 0))
	assertRuns(t, s, at(25, 2, 0), at(25, 2, 5))
}

func TestDailyJobResumesAfterAShutdownOrACrash(t *testing.T) {
	ledger := memoryLedger{}
	s := startServer(ledger, at(25, 2, 0))
	ctx, stop := context.WithCancel(context.Background())
	s.fail = context.Canceled
	stop()
	s.look(ctx, false)
	if run := ledger[at(25, 2, 0)]; run.Status != RunInterrupted || run.Attempts != 0 {
		t.Fatalf("a stopped run was recorded as %+v", run)
	}
	restarted := startServer(ledger, at(25, 2, 1))
	restarted.upTo(at(25, 2, 1))
	assertRuns(t, restarted, at(25, 2, 1))

	crashed := memoryLedger{at(25, 2, 0): {ScheduledFor: at(25, 2, 0), StartedAt: at(25, 2, 0), Status: RunRunning, Attempts: 1}}
	again := startServer(crashed, at(25, 2, 1))
	again.upTo(at(25, 6, 0))
	assertRuns(t, again, at(25, 2, 5))
}

func TestDailyJobRunsWhenAnOperatorAsks(t *testing.T) {
	ledger := memoryLedger{at(25, 2, 0): {Status: RunOK, Attempts: 1}}
	s := startServer(ledger, at(25, 9, 0))
	s.look(context.Background(), true)
	s.upTo(at(26, 1, 0))
	assertRuns(t, s, at(25, 9, 0))
	if by := ledger[at(25, 2, 0)].StartedBy; by != StartedByOperator {
		t.Fatalf("started by %s", by)
	}
}

func TestDailyJobRecordsAPanicAsAFailure(t *testing.T) {
	ledger := memoryLedger{}
	s := startServer(ledger, at(25, 2, 0))
	s.job = func(context.Context) error { panic("nil map") }
	s.look(context.Background(), false)
	if run := ledger[at(25, 2, 0)]; run.Status != RunFailed || run.Error != "panic: nil map" {
		t.Fatalf("recorded %+v", run)
	}
}

func TestDailyJobLooksAgainWhenAnotherReplicaHoldsTheLock(t *testing.T) {
	s := startServer(memoryLedger{}, at(25, 2, 0))
	lock := s.lock
	s.lock = func(context.Context, dbpkg.Pool, string, int64, func(context.Context)) (bool, error) {
		return false, nil
	}
	s.upTo(at(25, 2, 3))
	assertRuns(t, s)
	s.lock = lock
	s.upTo(at(25, 2, 10))
	assertRuns(t, s, at(25, 2, 4))
}

func TestRunNowReachesOnlyJobsOfThisProcess(t *testing.T) {
	if RunNow("not-here") || CanRunNow("not-here") {
		t.Fatal("an unknown job took a run")
	}
	daily := 2 * time.Hour
	wake, unregister := registerRunnable("by-hand", &daily)
	first, second := RunNow("by-hand"), RunNow("by-hand")
	if !first || !second || len(wake) != 1 {
		t.Fatalf("%d runs waiting, want one", len(wake))
	}
	failed := &JobRun{ScheduledFor: at(25, 2, 0), StartedAt: at(25, 2, 0), Status: RunFailed, Attempts: 2}
	for _, tc := range []struct {
		last *JobRun
		want time.Time
	}{
		{failed, at(25, 2, 15)},
		{&JobRun{ScheduledFor: at(25, 2, 0), Status: RunOK}, at(26, 2, 0)},
		{&JobRun{ScheduledFor: at(24, 2, 0), Status: RunOK}, at(25, 2, 10)},
	} {
		if next, ok := NextDailyRun("by-hand", tc.last, at(25, 2, 10)); !ok || !next.Equal(tc.want) {
			t.Errorf("after %+v the next run is %v, want %v", tc.last, next, tc.want)
		}
	}
	unregister()
	if CanRunNow("by-hand") {
		t.Fatal("a stopped job still takes runs")
	}
}

func TestRunDailyAt_StopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		RunDailyAt(ctx, nil, "test-daily", AdvisoryLockKeyPOSReconciliation, 2*time.Hour, func(context.Context) error { return nil })
		close(done)
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("RunDailyAt did not return after cancel")
	}
}
