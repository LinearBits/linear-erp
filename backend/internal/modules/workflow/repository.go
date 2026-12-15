package workflow

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// errNotFound is returned when a scoped workflow record does not exist.
var errNotFound = workflowrepo.NotFound()

// Repository handles persistence for workflows, executions, and templates.
// Every query is scoped to the authenticated tenant and company.
type Repository struct {
	pool db.Pool
	*workflowrepo.WorkflowStore
	*workflowrepo.TemplateStore
	*workflowrepo.LogicStore
	*workflowrepo.TriggerStore
}

// NewRepository creates a new workflow repository.
func NewRepository(pool db.Pool) *Repository {
	return &Repository{
		pool:          pool,
		WorkflowStore: workflowrepo.NewWorkflowStore(pool),
		TemplateStore: workflowrepo.NewTemplateStore(pool),
		LogicStore:    workflowrepo.NewLogicStore(pool),
		TriggerStore:  workflowrepo.NewTriggerStore(pool),
	}
}

func (r *Repository) querier(ctx context.Context) db.DBTX {
	return postgres.Querier(ctx, r.pool)
}

// Pool exposes the database pool for auxiliary stores (code revisions, etc.).
func (r *Repository) Pool() db.Pool { return r.pool }
