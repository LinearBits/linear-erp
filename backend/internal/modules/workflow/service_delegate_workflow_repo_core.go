package workflow

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// namedNotFound reports the repository's bare not-found as a 404 that names
// the missing resource. Every other error, a typed not-found included, is
// returned as it is.
func namedNotFound(err error, resource string) error {
	if errors.Is(err, errNotFound) {
		return apperr.NotFoundMsg(resource + " not found")
	}
	return err
}

type workflowRepoAdapter struct {
	*Repository
	crypto *SecretCrypto
}

func newWorkflowRepoAdapter(repo *Repository, crypto *SecretCrypto) workflowsvc.Repository {
	return &workflowRepoAdapter{Repository: repo, crypto: crypto}
}

func (a *workflowRepoAdapter) SecretMap(ctx context.Context, _ workflowsvc.Crypto) (map[string]string, error) {
	return a.Repository.SecretMap(ctx, a.crypto)
}

func (a *workflowRepoAdapter) CountWorkflows(ctx context.Context) (int, error) {
	return a.Repository.CountWorkflows(ctx)
}

func (a *workflowRepoAdapter) ListWorkflows(ctx context.Context, page, size int) ([]wftypes.Workflow, error) {
	return a.Repository.ListWorkflows(ctx, page, size)
}

func (a *workflowRepoAdapter) ListAllWorkflowsForTriggerSync(ctx context.Context, page, size int) ([]wftypes.Workflow, error) {
	return a.Repository.ListAllWorkflowsForTriggerSync(ctx, page, size)
}

func (a *workflowRepoAdapter) GetWorkflow(ctx context.Context, id string) (*wftypes.Workflow, error) {
	wf, err := a.Repository.GetWorkflow(ctx, id)
	return wf, namedNotFound(err, resource)
}

func (a *workflowRepoAdapter) CreateWorkflow(ctx context.Context, w *wftypes.Workflow) error {
	return a.Repository.CreateWorkflow(ctx, w)
}

func (a *workflowRepoAdapter) UpdateWorkflow(ctx context.Context, w *wftypes.Workflow) error {
	return a.Repository.UpdateWorkflow(ctx, w)
}

func (a *workflowRepoAdapter) SetEnabled(ctx context.Context, id string, enabled bool, expected *time.Time) (time.Time, error) {
	updatedAt, err := a.Repository.SetEnabled(ctx, id, enabled, expected)
	return updatedAt, namedNotFound(err, resource)
}

// DeleteWorkflow deletes the workflow, its trigger rows and the signing secret
// of its webhook in one transaction: nothing that could start the workflow or
// authenticate a call to it outlives it.
func (a *workflowRepoAdapter) DeleteWorkflow(ctx context.Context, id string) error {
	return postgres.RunInTx(ctx, a.Repository.Pool(), func(tx pgx.Tx) error {
		txCtx := db.ContextWithTx(ctx, tx)
		if err := a.Repository.DeleteWorkflow(txCtx, id); err != nil {
			return namedNotFound(err, resource)
		}
		return a.Repository.DeleteTriggerSecret(txCtx, webhookSecretName(id))
	})
}

func (a *workflowRepoAdapter) ListExecutions(ctx context.Context, filter wftypes.ExecutionListFilter) (wftypes.ExecutionPage, error) {
	return a.Repository.ListExecutions(ctx, filter)
}

func (a *workflowRepoAdapter) GetExecution(ctx context.Context, id string) (*wftypes.WorkflowExecution, error) {
	return a.Repository.GetExecution(ctx, id)
}

func (a *workflowRepoAdapter) CreateExecution(ctx context.Context, e *wftypes.WorkflowExecution) error {
	return a.Repository.CreateExecution(ctx, e)
}

func (a *workflowRepoAdapter) UpdateExecution(ctx context.Context, e *wftypes.WorkflowExecution) error {
	return a.Repository.UpdateExecution(ctx, e)
}
