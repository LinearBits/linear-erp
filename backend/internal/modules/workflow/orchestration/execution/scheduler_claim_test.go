package execution

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

type fakeSchedulerHost struct {
	mu       sync.Mutex
	jobs     []ScheduledJob
	getErr   error
	claimed  map[string]bool
	executed int
	// inFlight makes the host report a scheduled run still in progress.
	inFlight bool
	// zones is the schedule timezone per workflow id (default Africa/Cairo).
	zones map[string]string
	// envs records the env each ExecuteTrigger call received.
	envs []nodes.Env
	// run, when set, is the run ExecuteTrigger waits for.
	run func(ctx context.Context) error
	// skipped records every skipped run the scheduler asked the host to store.
	skipped []skippedTick
}

type skippedTick struct {
	workflowID string
	fireAt     time.Time
	reason     string
}

func (h *fakeSchedulerHost) RecordSkippedScheduledRun(_ context.Context, workflowID string, fireAt time.Time, reason string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.skipped = append(h.skipped, skippedTick{workflowID, fireAt, reason})
	return nil
}

func (h *fakeSchedulerHost) RecordUnstartedScheduledRun(_ context.Context, workflowID string, fireAt, _ time.Time, cause error) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.skipped = append(h.skipped, skippedTick{workflowID, fireAt, "not started: " + cause.Error()})
	return nil
}

func (h *fakeSchedulerHost) SyncAllWorkflowsTriggers(context.Context) error { return nil }
func (h *fakeSchedulerHost) ListActiveScheduledTriggers(context.Context) ([]ScheduledJob, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]ScheduledJob(nil), h.jobs...), nil
}
func (h *fakeSchedulerHost) GetWorkflow(context.Context, string) (*wftypes.Workflow, error) {
	if h.getErr != nil {
		return nil, h.getErr
	}
	return &wftypes.Workflow{Enabled: true}, nil
}
func (h *fakeSchedulerHost) EnvForContext(context.Context) nodes.Env { return nodes.Env{} }
func (h *fakeSchedulerHost) ExecuteTrigger(ctx context.Context, _ string, env nodes.Env) (*wftypes.WorkflowExecution, error) {
	h.mu.Lock()
	h.executed++
	h.envs = append(h.envs, env)
	run := h.run
	h.mu.Unlock()
	if run != nil {
		return nil, run(ctx)
	}
	return nil, nil
}
func (h *fakeSchedulerHost) ScheduleTimezone(_ context.Context, workflowID, _, _ string) (string, error) {
	if zone, ok := h.zones[workflowID]; ok {
		return zone, nil
	}
	return "Africa/Cairo", nil
}
func (h *fakeSchedulerHost) ScheduledRunInFlight(context.Context, string) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.inFlight, nil
}
func (h *fakeSchedulerHost) ClaimScheduledRun(_ context.Context, id, _, _ string, at time.Time) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	key := id + at.UTC().String()
	if h.claimed[key] {
		return false, nil
	}
	h.claimed[key] = true
	return true, nil
}

func TestSchedulerTickRunsOncePerFireTime(t *testing.T) {
	host := &fakeSchedulerHost{claimed: map[string]bool{}}
	a, b := NewScheduler(host), NewScheduler(host)
	defer a.Stop()
	defer b.Stop()
	fire := time.Date(2026, 9, 25, 9, 0, 0, 0, time.UTC)
	job := &scheduledJob{workflowID: "wf1", tenantID: "t", companyID: "c"}
	a.execute(job, fire)
	b.execute(job, fire) // second replica, same tick
	a.execute(job, fire.Add(time.Hour))
	if host.executed != 2 {
		t.Fatalf("executed %d times, want 2 (one per tick)", host.executed)
	}
}

// A scheduled run is detached from the scheduler and can take minutes. Stop
// used to sit out its full ten seconds on a tick whose run was still going,
// which at a deploy used up the shutdown budget before in-flight runs could be
// interrupted and recorded. The host's ExecuteTrigger returns when the context
// it was given ends (the run itself goes on), and Stop ends that context.
func TestSchedulerStopDoesNotWaitForARunInFlight(t *testing.T) {
	started := make(chan struct{})
	host := &fakeSchedulerHost{claimed: map[string]bool{}, run: func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}}
	sch := NewScheduler(host)
	job := &scheduledJob{workflowID: "wf1", tenantID: "t", companyID: "c"}
	sch.startTick(context.Background(), job, time.Date(2026, 9, 25, 9, 0, 0, 0, time.UTC))
	<-started

	stopped := make(chan struct{})
	go func() {
		sch.Stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(stopWait / 5):
		t.Fatal("Stop is waiting for a scheduled run that is still in flight")
	}
}

func TestSchedulerDropsDeletedWorkflow(t *testing.T) {
	host := &fakeSchedulerHost{claimed: map[string]bool{}, getErr: workflowrepo.NotFound()}
	sch := NewScheduler(host)
	defer sch.Stop()
	sch.addJob(ScheduledJob{WorkflowID: "wf1", TenantID: "t", CompanyID: "c", ScheduleExpression: "0 9 * * *"}, false)
	sch.mu.Lock()
	job := sch.jobs["wf1"]
	sch.mu.Unlock()
	sch.execute(job, time.Now())
	sch.mu.Lock()
	_, still := sch.jobs["wf1"]
	sch.mu.Unlock()
	if still || host.executed != 0 {
		t.Fatalf("deleted workflow job kept=%v executed=%d", still, host.executed)
	}
}

func TestSchedulerReconcileAndTimezone(t *testing.T) {
	host := &fakeSchedulerHost{claimed: map[string]bool{}, jobs: []ScheduledJob{
		{WorkflowID: "wf1", TenantID: "t", CompanyID: "c", ScheduleExpression: "0 9 * * *", Timezone: "Africa/Cairo"},
	}}
	sch := NewScheduler(host)
	defer sch.Stop()
	if n := sch.reconcile(context.Background(), false); n != 1 {
		t.Fatalf("reconcile=%d", n)
	}
	sch.mu.Lock()
	job := sch.jobs["wf1"]
	sch.mu.Unlock()
	if job == nil || job.loc.String() != "Africa/Cairo" {
		t.Fatalf("job not loaded in company timezone: %+v", job)
	}
	next, err := job.schedule.nextRun(time.Date(2026, 1, 10, 3, 0, 0, 0, time.UTC).In(job.loc))
	if err != nil || next.UTC().Hour() != 7 { // 09:00 Cairo (UTC+2 in January)
		t.Fatalf("next=%v err=%v", next.UTC(), err)
	}

	host.mu.Lock()
	host.jobs = nil
	host.mu.Unlock()
	sch.reconcile(context.Background(), false)
	sch.mu.Lock()
	_, still := sch.jobs["wf1"]
	sch.mu.Unlock()
	if still {
		t.Fatal("reconcile kept a job whose trigger was removed on another replica")
	}
}

// The studio's timezone on the trigger node used to be ignored: the job ran in
// the company timezone. AddJob must register the job in the zone the host
// resolves for the workflow.
func TestSchedulerAddJobUsesTheWorkflowScheduleTimezone(t *testing.T) {
	if _, err := time.LoadLocation("Asia/Riyadh"); err != nil {
		t.Skip("tzdata unavailable")
	}
	host := &fakeSchedulerHost{claimed: map[string]bool{}, zones: map[string]string{"wf1": "Asia/Riyadh"}}
	sch := NewScheduler(host)
	defer sch.Stop()
	sch.AddJob("wf1", "t", "c", "0 9 * * *")
	sch.mu.Lock()
	job := sch.jobs["wf1"]
	sch.mu.Unlock()
	if job == nil || job.loc.String() != "Asia/Riyadh" {
		t.Fatalf("job zone = %+v, want Asia/Riyadh", job)
	}
	next, err := job.schedule.nextRun(time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC).In(job.loc))
	if err != nil || next.UTC().Hour() != 6 { // 09:00 Riyadh is 06:00 UTC
		t.Fatalf("next=%v err=%v, want 06:00 UTC", next.UTC(), err)
	}
}

// A tick hands the workflow the cron tick it was started for, so the trigger
// node reports the scheduled time (and a retry replays it).
func TestSchedulerTickCarriesTheCronTrigger(t *testing.T) {
	riyadh, err := time.LoadLocation("Asia/Riyadh")
	if err != nil {
		t.Skip("tzdata unavailable")
	}
	host := &fakeSchedulerHost{claimed: map[string]bool{}}
	sch := NewScheduler(host)
	defer sch.Stop()
	fire := time.Date(2026, 10, 5, 9, 0, 0, 0, riyadh)
	sch.execute(&scheduledJob{workflowID: "wf1", tenantID: "t", companyID: "c", cronExpr: "0 9 * * *"}, fire)
	if len(host.envs) != 1 || host.envs[0].CronTrigger == nil {
		t.Fatalf("envs = %+v, want one run with a cron trigger", host.envs)
	}
	got := *host.envs[0].CronTrigger
	want := nodes.CronTriggerData{ScheduledAt: "2026-10-05T09:00:00+03:00", Expression: "0 9 * * *", Timezone: "Asia/Riyadh"}
	if got != want {
		t.Fatalf("cron trigger = %+v, want %+v", got, want)
	}
}

// Scheduled runs of one workflow never overlap: a tick that falls due while
// the previous scheduled run is still in progress is skipped, not run beside
// it, and the skip is stored as a skipped run that says why, so the owner sees
// it on the runs page instead of wondering why a run is missing.
func TestSchedulerSkipsTickWhileThePreviousRunIsInFlight(t *testing.T) {
	host := &fakeSchedulerHost{claimed: map[string]bool{}, inFlight: true}
	sch := NewScheduler(host)
	defer sch.Stop()
	job := &scheduledJob{workflowID: "wf1", tenantID: "t", companyID: "c"}
	fire := time.Date(2026, 9, 25, 9, 0, 0, 0, time.UTC)
	sch.execute(job, fire)
	if host.executed != 0 {
		t.Fatalf("executed %d runs while one was in flight, want 0", host.executed)
	}
	if len(host.skipped) != 1 || host.skipped[0].workflowID != "wf1" || !host.skipped[0].fireAt.Equal(fire) {
		t.Fatalf("skipped traces = %+v, want one for wf1 at %s", host.skipped, fire)
	}
	if reason := host.skipped[0].reason; !strings.HasPrefix(reason, "Skipped: the run due at 09:00 on Fri 25 Sep (UTC)") || !strings.Contains(reason, "previous scheduled run was still in progress") {
		t.Fatalf("skip reason = %q", reason)
	}
	host.mu.Lock()
	host.inFlight = false
	host.mu.Unlock()
	sch.execute(job, fire.Add(time.Minute))
	if host.executed != 1 {
		t.Fatalf("executed %d runs after the previous one finished, want 1", host.executed)
	}
}

// A stored schedule the parser rejects is parked: it is not run and reconcile
// does not re-register (and re-log) it every minute.
func TestSchedulerParksAnInvalidSchedule(t *testing.T) {
	host := &fakeSchedulerHost{claimed: map[string]bool{}, jobs: []ScheduledJob{
		{WorkflowID: "bad", TenantID: "t", CompanyID: "c", ScheduleExpression: "61 * * * *"},
	}}
	sch := NewScheduler(host)
	defer sch.Stop()
	sch.reconcile(context.Background(), false)
	sch.mu.Lock()
	first := sch.jobs["bad"]
	sch.mu.Unlock()
	if first == nil || first.schedule != nil {
		t.Fatalf("invalid schedule job = %+v, want a parked job without a schedule", first)
	}
	sch.reconcile(context.Background(), false)
	sch.mu.Lock()
	second := sch.jobs["bad"]
	sch.mu.Unlock()
	if second != first {
		t.Fatal("reconcile re-registered an unchanged invalid schedule")
	}

	host.mu.Lock()
	host.jobs[0].ScheduleExpression = "*/5 * * * *"
	host.mu.Unlock()
	sch.reconcile(context.Background(), false)
	sch.mu.Lock()
	fixed := sch.jobs["bad"]
	sch.mu.Unlock()
	if fixed == first || fixed.schedule == nil {
		t.Fatal("a corrected schedule must replace the parked job")
	}
}

// An unknown timezone (a company setting that is not an IANA name) must not
// stop the schedule: it runs in UTC.
func TestSchedulerUnknownTimezoneFallsBackToUTC(t *testing.T) {
	host := &fakeSchedulerHost{claimed: map[string]bool{}}
	sch := NewScheduler(host)
	defer sch.Stop()
	sch.addJob(ScheduledJob{WorkflowID: "wf1", TenantID: "t", CompanyID: "c", ScheduleExpression: "0 9 * * *", Timezone: "Cairo time"}, false)
	sch.mu.Lock()
	job := sch.jobs["wf1"]
	sch.mu.Unlock()
	if job == nil || job.schedule == nil || job.loc != time.UTC {
		t.Fatalf("job = %+v, want a running job in UTC", job)
	}
}

// A scheduler that starts after a tick fell due runs it once: the latest
// missed tick inside the catch-up window, never one from before the workflow
// was last saved or switched on, and never one a replica already ran.
func TestMissedTickIsTheLatestTickNobodyRan(t *testing.T) {
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Fatal(err)
	}
	daily, _ := parseCron("0 0 * * *")
	everyMinute, _ := parseCron("* * * * *")
	midnight := time.Date(2026, 10, 12, 0, 0, 0, 0, cairo)
	at := func(d time.Duration) time.Time { return midnight.Add(d) }
	cases := []struct {
		name string
		job  scheduledJob
		now  time.Time
		want time.Time // zero: nothing missed
	}{
		{"deploy across midnight", scheduledJob{schedule: daily, lastFiredAt: at(-24 * time.Hour), changedAt: at(-72 * time.Hour)}, at(5 * time.Minute), midnight},
		{"already ran by another replica", scheduledJob{schedule: daily, lastFiredAt: midnight, changedAt: at(-72 * time.Hour)}, at(5 * time.Minute), time.Time{}},
		{"never fired, enabled before the tick", scheduledJob{schedule: daily, changedAt: at(-time.Hour)}, at(5 * time.Minute), midnight},
		{"switched on after the tick", scheduledJob{schedule: daily, lastFiredAt: at(-30 * 24 * time.Hour), changedAt: at(2 * time.Minute)}, at(5 * time.Minute), time.Time{}},
		{"down longer than the window", scheduledJob{schedule: daily, lastFiredAt: at(-24 * time.Hour), changedAt: at(-72 * time.Hour)}, at(7 * time.Hour), time.Time{}},
		{"many missed ticks run once, the latest", scheduledJob{schedule: everyMinute, lastFiredAt: at(-3 * time.Hour), changedAt: at(-72 * time.Hour)}, at(90 * time.Second), at(time.Minute)},
		{"nothing due yet", scheduledJob{schedule: daily, lastFiredAt: midnight, changedAt: at(-72 * time.Hour)}, at(23 * time.Hour), time.Time{}},
	}
	for _, tc := range cases {
		tc.job.loc = cairo
		got, missed := tc.job.missedTick(tc.now)
		if missed != !tc.want.IsZero() || !got.Equal(tc.want) {
			t.Errorf("%s: missedTick = %v (%v), want %v", tc.name, got, missed, tc.want)
		}
	}
}

// Only the scheduler's first pass catches up; the tick it runs is claimed
// like any other, so a second replica starting at the same time does not run
// it again.
func TestSchedulerStartRunsAMissedTickOnce(t *testing.T) {
	host := &fakeSchedulerHost{claimed: map[string]bool{}}
	now := time.Now().UTC()
	// Daily, two minutes ago: an every-minute job also runs its own next tick
	// when the test crosses a minute.
	missed := now.Add(-2 * time.Minute)
	host.jobs = []ScheduledJob{{
		WorkflowID: "wf1", TenantID: "t", CompanyID: "c", Timezone: "UTC",
		ScheduleExpression: fmt.Sprintf("%d %d * * *", missed.Minute(), missed.Hour()),
		LastFiredAt:        now.Add(-10 * time.Minute), ChangedAt: now.Add(-time.Hour),
	}}
	first, second := NewScheduler(host), NewScheduler(host)
	defer first.Stop()
	defer second.Stop()
	first.reconcile(context.Background(), true)
	second.reconcile(context.Background(), true)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		host.mu.Lock()
		executed := host.executed
		host.mu.Unlock()
		if executed > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	host.mu.Lock()
	defer host.mu.Unlock()
	if host.executed != 1 {
		t.Fatalf("the missed tick ran %d times, want once", host.executed)
	}
	if got := host.envs[0].CronTrigger.ScheduledAt; got == "" {
		t.Fatal("the caught-up run does not say which tick it is")
	}
}

// A tick that is claimed and then cannot be started is not tried again: it
// leaves a skipped run that says so.
func TestSchedulerTickThatFailsToStartLeavesASkippedRun(t *testing.T) {
	host := &fakeSchedulerHost{claimed: map[string]bool{}, run: func(context.Context) error { return errors.New("database unavailable") }}
	sch := NewScheduler(host)
	defer sch.Stop()
	fire := time.Date(2026, 9, 25, 9, 0, 0, 0, time.UTC)
	sch.execute(&scheduledJob{workflowID: "wf1", tenantID: "t", companyID: "c"}, fire)
	if len(host.skipped) != 1 || host.skipped[0].workflowID != "wf1" || !host.skipped[0].fireAt.Equal(fire) ||
		host.skipped[0].reason != "not started: database unavailable" {
		t.Fatalf("want one skipped run for the tick that failed to start, got %#v", host.skipped)
	}
}
