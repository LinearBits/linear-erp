package repository

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// RetriesOf reports the retries of one run in the caller's company: how many
// were ever started (deleted rows too: each holds the idempotency key of its
// place in the sequence) and the id of one still in progress (submitted,
// executing or waiting), or "".
func (s *WorkflowStore) RetriesOf(ctx context.Context, workflowID, originalID string) (string, int, error) {
	scope := tenant.FromContext(ctx)
	const q = `SELECT COUNT(*),
		COALESCE(MAX(id) FILTER (WHERE deleted_at IS NULL AND status = ANY($5::text[])), '')
		FROM workflow_executions
		WHERE tenant_id = $1 AND company_id = $2 AND workflow_id = $3 AND retry_of = $4`
	live := []string{wftypes.StatusSubmitted, wftypes.StatusExecuting, wftypes.StatusWaiting}
	var count int
	var active string
	if err := s.querier(ctx).QueryRow(ctx, q, scope.TenantID, scope.CompanyID, workflowID, originalID, live).Scan(&count, &active); err != nil {
		return "", 0, fmt.Errorf("count retries of execution %s: %w", originalID, err)
	}
	return active, count, nil
}
