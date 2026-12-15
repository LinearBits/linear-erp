package workflow

import (
	"context"

	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
)

func (s *Service) DeleteSecret(ctx context.Context, id string) error {
	return s.workflowSvc().DeleteSecret(ctx, id)
}

func (s *Service) ListSecrets(ctx context.Context) ([]Secret, error) {
	return cloneSliceResult[workflowsvc.Secret, Secret](s.workflowSvc().ListSecrets(ctx))
}

func (s *Service) CreateSecret(ctx context.Context, name, value string) (*Secret, error) {
	return clonePtrResult[workflowsvc.Secret, Secret](s.workflowSvc().CreateSecret(ctx, name, value))
}

func (s *Service) UpdateSecret(ctx context.Context, id, name, value string) (*Secret, error) {
	return clonePtrResult[workflowsvc.Secret, Secret](s.workflowSvc().UpdateSecret(ctx, id, name, value))
}

func (s *Service) GetSecret(ctx context.Context, id string) (*Secret, error) {
	return clonePtrResult[workflowsvc.Secret, Secret](s.workflowSvc().GetSecret(ctx, id))
}
