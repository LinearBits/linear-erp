package workflow

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration"
	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	defaultProcessWorkers   = orchestration.DefaultProcessWorkers
	defaultProcessQueueSize = orchestration.DefaultProcessQueueSize
)

// NewProcessRunWorker builds a worker over the workflow Service (ProcessRunHost).
func NewProcessRunWorker(svc *Service, workers, queueSize int) *orchestration.ProcessRunWorker {
	return orchestration.NewProcessRunWorker(svc, workers, queueSize)
}

// AdvanceLogicProcessRun implements orchestration.ProcessRunHost.
func (s *Service) AdvanceLogicProcessRun(ctx context.Context, runID string) error {
	_, err := s.advanceLogicProcessRun(ctx, runID)
	return err
}

// ListActiveProcessRuns implements orchestration.ProcessRunHost. It lists what
// the recovery pass has to hand to an advance: pending and running runs, and
// waiting runs whose wait has timed out, which the advance fails.
func (s *Service) ListActiveProcessRuns(ctx context.Context, limit int, afterID string) ([]orchestration.PendingProcessRun, error) {
	active, err := s.repo.ListActiveLogicProcessRuns(ctx, limit, afterID)
	if err != nil {
		return nil, err
	}
	expired, err := s.repo.ListExpiredLogicProcessWaits(ctx, time.Now(), limit, afterID)
	if err != nil {
		return nil, err
	}
	runs := mergeRecoveryPages(expired, active, limit)
	out := make([]orchestration.PendingProcessRun, len(runs))
	for i, run := range runs {
		out[i] = orchestration.PendingProcessRun{
			ID:        run.ID,
			TenantID:  run.TenantID,
			CompanyID: run.CompanyID,
			StartedBy: run.StartedBy,
			Status:    run.Status,
			UpdatedAt: run.UpdatedAt,
		}
	}
	return out, nil
}

// mergeRecoveryPages merges two pages that are each ordered by run ID and
// start after the same cursor into the first limit rows of their union, which
// is the page a single query over both sets would have returned. A run listed
// in both, because it changed state between the two reads, is kept once, as
// the first page has it.
func mergeRecoveryPages(first, second []workflowrepo.ProcessRunScope, limit int) []workflowrepo.ProcessRunScope {
	merged := make([]workflowrepo.ProcessRunScope, 0, len(first)+len(second))
	merged = append(append(merged, first...), second...)
	slices.SortStableFunc(merged, func(a, b workflowrepo.ProcessRunScope) int { return strings.Compare(a.ID, b.ID) })
	merged = slices.CompactFunc(merged, func(a, b workflowrepo.ProcessRunScope) bool { return a.ID == b.ID })
	if limit > 0 && len(merged) > limit {
		merged = merged[:limit]
	}
	return merged
}

// enqueueAsyncProcessRun hands a pending process run to the worker. A run the
// worker has no room for is left pending: the worker's recovery pass lists
// every pending run and submits it once a slot frees, so a burst that fills
// the queue delays runs instead of failing them (a failed approval routing
// run would leave its record without approvers). Only a service without a
// worker, which has no recovery pass either, fails the run.
func (s *Service) enqueueAsyncProcessRun(ctx context.Context, runID string) {
	scope := tenant.FromContext(ctx)
	job := orchestration.ProcessRunJob{
		RunID: runID,
		Scope: scope,
	}
	if s.processWorker != nil {
		if !s.processWorker.Submit(ctx, job) {
			logging.InfraEvent(
				ctx,
				slog.LevelWarn,
				"workflow.logic_process_worker.queue_full_run_left_pending",
				slog.String("run_id", runID),
				slog.String("failure_location", "workflow.service.enqueueAsyncProcessRun"),
				slog.String("error_kind", string(logging.ErrorKindInfra)),
			)
		}
		return
	}
	bg := tenant.DetachedScopeContext(ctx, "workflow", "logic_process_run_no_worker", scope)
	if err := s.repo.FailPendingLogicProcessRun(bg, runID, "the process could not be started: no process worker is running"); err != nil {
		logging.InfraEvent(
			bg,
			slog.LevelError,
			"workflow.logic_process_worker.fail_run_persist_failed",
			logging.ErrorAttr(err),
			slog.String("run_id", runID),
			slog.String("failure_location", "workflow.service.enqueueAsyncProcessRun"),
			slog.String("error_kind", string(logging.ErrorKindInfra)),
		)
	}
}

func (s *Service) startProcessRunWorker(ctx context.Context) {
	if s.processWorker == nil {
		return
	}
	s.processWorker.Start(ctx)
}

func (s *Service) stopProcessRunWorker(ctx context.Context) error {
	if s.processWorker == nil {
		return nil
	}
	return s.processWorker.Shutdown(ctx)
}

// StopProcessRunWorker drains the async process queue (used on app shutdown).
func (s *Service) StopProcessRunWorker(timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(logging.RootContext("workflow", "logic_process_worker_shutdown"), timeout)
	defer cancel()
	return s.stopProcessRunWorker(ctx)
}
