package logic

import (
	"context"
)

func (s *Service) ListLogicExecutions(ctx context.Context, logicKey string, limit int) ([]LogicExecution, error) {
	if s.hooks.CatalogEntryByKey(logicKey) == nil {
		return nil, s.hooks.ErrNotFound()
	}
	return s.repo.ListLogicExecutions(ctx, logicKey, limit)
}

func (s *Service) GetLogicExecution(ctx context.Context, id string) (*LogicExecution, error) {
	return s.repo.GetLogicExecution(ctx, id)
}
