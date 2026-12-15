package workflow

import (
	"context"

	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
)

func (a *workflowRepoAdapter) ListSecrets(ctx context.Context) ([]workflowsvc.Secret, error) {
	return cloneRepoSliceResult[Secret, workflowsvc.Secret](a.Repository.ListSecrets(ctx))
}

func (a *workflowRepoAdapter) GetSecret(ctx context.Context, id string) (*workflowsvc.Secret, error) {
	return cloneRepoPtrResult[Secret, workflowsvc.Secret](a.Repository.GetSecret(ctx, id))
}

func (a *workflowRepoAdapter) CreateSecret(ctx context.Context, sec *workflowsvc.Secret, encrypted string) error {
	root, err := clonePtrViaJSON[workflowsvc.Secret, Secret](sec)
	if err != nil {
		return err
	}
	root.TenantID = sec.TenantID
	root.CompanyID = sec.CompanyID
	return a.Repository.CreateSecret(ctx, root, encrypted)
}

func (a *workflowRepoAdapter) UpdateSecret(ctx context.Context, id, name, encrypted string) error {
	return a.Repository.UpdateSecret(ctx, id, name, encrypted)
}

func (a *workflowRepoAdapter) DeleteSecret(ctx context.Context, id string) error {
	return a.Repository.DeleteSecret(ctx, id)
}
