package workflowsvc

import (
	"context"
	"sync"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfhttp "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/http"
)

// A manual, scheduled or webhook run used to execute with no workflow origin,
// so the events its own writes caused carried none and the event listener
// started the same workflow again from them. Every run's steps now execute as
// the head of a chain (depth 1) of their own workflow, which is what the
// listener drops as the workflow's own write.
func TestRunStepsCarryTheirWorkflowAsEventOrigin(t *testing.T) {
	starts := map[string]func(*Service) error{
		"manual": func(svc *Service) error {
			_, err := svc.ExecuteAsync(userCtx(), "wf-1", nil)
			return err
		},
		"schedule": func(svc *Service) error {
			_, err := svc.ExecuteTrigger(systemCtx(), "wf-1", nodes.Env{CronTrigger: &nodes.CronTriggerData{ScheduledAt: "2026-10-05T09:00:00Z", Expression: "0 9 * * *"}})
			return err
		},
		"webhook": func(svc *Service) error {
			_, err := svc.ExecuteTrigger(systemCtx(), "wf-1", nodes.Env{HTTPTrigger: &wfhttp.HTTPTriggerData{Method: "POST"}})
			return err
		},
	}
	for name, start := range starts {
		t.Run(name, func(t *testing.T) {
			executor := &scriptedExecutor{}
			svc, repo := newRunService(executor)
			feed := &originFeed{}
			svc.cfg.RunFeed = feed
			if err := start(svc); err != nil {
				t.Fatal(err)
			}
			waitForRuns(t, svc)
			want := events.WorkflowOrigin{WorkflowID: "wf-1", Depth: 1}
			got, ok := events.WorkflowOriginFromContext(executor.ctx(0))
			if !ok || got != want {
				t.Fatalf("run step origin = %+v (set %v), want %+v", got, ok, want)
			}
			// A rule a step asks is kept with the run that asked it.
			if asks := nodes.RunOf(executor.ctx(0)); asks != (nodes.Run{ID: repo.onlyExecution().ID, WorkflowID: "wf-1"}) {
				t.Fatalf("the step works for run %+v, want the one that is stored", asks)
			}
			payload := map[string]any{}
			events.StampWorkflowOrigin(executor.ctx(0), payload)
			if stamped, ok := events.WorkflowOriginFromPayload(payload); !ok || stamped != want {
				t.Fatalf("event stamped by a step = %+v (set %v), want %+v", stamped, ok, want)
			}
			// The run's own workflow.run.completed/failed event is the run's
			// write too: a workflow listening for run outcomes must not
			// start again from its own.
			if ended := feed.origin(); ended != want {
				t.Fatalf("run-ended event origin = %+v, want %+v", ended, want)
			}
		})
	}
}

// originFeed records the workflow origin the run-ended event is raised under.
type originFeed struct {
	mu    sync.Mutex
	ended events.WorkflowOrigin
}

func (*originFeed) RunUpdated(RunUpdate) {}

func (f *originFeed) RunEnded(ctx context.Context, _ RunEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ended, _ = events.WorkflowOriginFromContext(ctx)
	return nil
}

func (f *originFeed) origin() events.WorkflowOrigin {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ended
}
