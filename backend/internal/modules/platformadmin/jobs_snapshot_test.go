package platformadmin

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/jobs"
)

func TestSnapshotsMergesRunnerAndHealthStore(t *testing.T) {
	started := time.Date(2026, 10, 2, 1, 2, 3, 0, time.UTC)
	got := Snapshots([]jobs.JobInfo{
		{Name: "outbox", Status: jobs.StatusRunning, StartedAt: started, Critical: true},
		{Name: "reports", Status: jobs.StatusFailed, LastError: "boom", Panicked: true},
	}, map[string]string{
		"reports":   "recent_failure",
		"retention": "ok",
	})
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3: %#v", len(got), got)
	}
	if got[0].Name != "outbox" || got[0].Status != "running" || !got[0].Critical || got[0].StartedAt == "" {
		t.Fatalf("outbox snapshot = %#v", got[0])
	}
	if got[1].Name != "reports" || got[1].Health != "recent_failure" || !got[1].Panicked || got[1].LastError != "boom" {
		t.Fatalf("reports snapshot = %#v", got[1])
	}
	if got[2].Name != "retention" || got[2].Status != "running" || got[2].Health != "ok" {
		t.Fatalf("retention snapshot = %#v", got[2])
	}
}

func TestAJobOnHoldSaysSo(t *testing.T) {
	if err := jobs.Hold([]string{"depreciation-run"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = jobs.Hold(nil) })
	got := withRecordedRuns([]BackgroundJobSnapshot{{Name: "depreciation-run"}, {Name: "subscription-renewals"}}, nil, time.Now())
	if !got[0].OnHold || got[1].OnHold {
		t.Fatalf("jobs = %+v, want only the first on hold", got)
	}
}

func TestListBackgroundJobsUsesLister(t *testing.T) {
	if got := listBackgroundJobs(); len(got) != 0 {
		t.Fatalf("unset lister = %#v", got)
	}
	SetBackgroundJobsLister(func() []BackgroundJobSnapshot {
		return []BackgroundJobSnapshot{{Name: "zeta"}, {Name: "alpha"}}
	})
	t.Cleanup(func() {
		SetBackgroundJobsLister(func() []BackgroundJobSnapshot { return nil })
	})
	got := listBackgroundJobs()
	if len(got) != 2 || got[0].Name != "alpha" || got[1].Name != "zeta" {
		t.Fatalf("sorted list = %#v", got)
	}
}
