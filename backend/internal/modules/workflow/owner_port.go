package workflow

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// workflowOwnerPort tells other suites who owns a workflow (workflow.owner):
// the system module's failed-run alert goes to the owner.
type workflowOwnerPort struct {
	pool db.Pool
}

// NewWorkflowOwnerPort returns the workflow.owner adapter over pool.
func NewWorkflowOwnerPort(pool db.Pool) plugincaps.WorkflowOwnerPort {
	return &workflowOwnerPort{pool: pool}
}

func (p *workflowOwnerPort) WorkflowOwner(ctx context.Context, tenantID, workflowID string) (string, error) {
	var owner string
	err := postgres.Querier(ctx, p.pool).QueryRow(ctx, `SELECT COALESCE(created_by, '') FROM workflows
		WHERE id = $1 AND tenant_id = $2::uuid AND deleted_at IS NULL`, workflowID, tenantID).Scan(&owner)
	if err != nil {
		return "", err
	}
	return owner, nil
}
