package logic

import (
	"context"
)

func (s *Service) ListLogicExecutions(ctx context.Context, logicKey string, limit int) ([]LogicExecution, error) {
	if s.hooks.CatalogEntryByKey(logicKey) == nil {
		return nil, s.hooks.ErrNotFound()
	}
	_ = s.FlushAudit(ctx)
	runs, err := s.repo.ListLogicExecutions(ctx, logicKey, limit)
	return readAskedBy(runs), err
}

// ListRecordDecisions returns the recent decisions about one record.
func (s *Service) ListRecordDecisions(ctx context.Context, entityType, entityID string, limit int) ([]LogicExecution, error) {
	_ = s.FlushAudit(ctx)
	runs, err := s.repo.ListRecordDecisions(ctx, entityType, entityID, limit)
	return readAskedBy(runs), err
}

func (s *Service) GetLogicExecution(ctx context.Context, id string) (*LogicExecution, error) {
	_ = s.FlushAudit(ctx)
	run, err := s.repo.GetLogicExecution(ctx, id)
	if err != nil {
		return nil, err
	}
	return &readAskedBy([]LogicExecution{*run})[0], nil
}
