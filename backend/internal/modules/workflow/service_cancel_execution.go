package workflow

import "context"

func (s *Service) CancelExecution(ctx context.Context, execID string) (bool, error) {
	// The row decides: its update is scoped to the caller's tenant and company
	// and to the workflows the caller may open, so a run is stopped only after
	// that update has cancelled it.
	cancelled, err := s.repo.CancelExecution(ctx, execID)
	if err != nil {
		return false, err
	}
	if !cancelled {
		// A parked run is cancelled with what it waited for.
		return s.workflowSvc().CancelWaitingRun(ctx, execID)
	}
	// A run executing in this process stops mid-graph now (the executor checks
	// its context between nodes); on another replica its heartbeat sees the row.
	if v, ok := s.cancels.Load(execID); ok {
		if cancel, ok := v.(context.CancelFunc); ok {
			cancel()
		}
	}
	return true, nil
}
