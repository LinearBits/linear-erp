package workflowsvc

import (
	"context"
	"fmt"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// retryLedger is the part of the repository that knows the retries of a run
// (repository.WorkflowStore.RetriesOf).
type retryLedger interface {
	RetriesOf(ctx context.Context, workflowID, originalID string) (active string, count int, err error)
}

// retrySlot is the idempotency key of the next retry of original. A run is
// retried by one run at a time: while a retry of it is in progress, another
// is refused with that retry's id. The key names the retry's place in the
// run's sequence of retries, so two requests that both found none in progress
// claim the same key, and the second is answered with the run the first
// started instead of starting another. "" when the repository keeps no ledger.
func (s *Service) retrySlot(ctx context.Context, original *wftypes.WorkflowExecution) (string, error) {
	ledger, ok := s.repo().(retryLedger)
	if !ok {
		return "", nil
	}
	active, count, err := ledger.RetriesOf(ctx, original.WorkflowID, original.ID)
	if err != nil {
		return "", err
	}
	if active != "" {
		return "", apperr.Conflict("this run is already being retried; open that retry to follow it").
			WithDetails(map[string]any{"executionId": active})
	}
	return fmt.Sprintf("retry:%s:%d", original.ID, count+1), nil
}
