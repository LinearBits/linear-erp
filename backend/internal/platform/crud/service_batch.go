package crud

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func (s *CRUDService) BatchCreate(ctx context.Context, items []map[string]any) ([]map[string]any, error) {
	ctx = logging.WithOperation(ctx, s.cfg.Module, "BatchCreate"+s.cfg.EntityName)
	results := make([]map[string]any, 0, len(items))

	createAll := func(runCtx context.Context) error {
		results = results[:0]
		for _, item := range items {
			res, err := s.Create(runCtx, item)
			if err != nil {
				return err
			}
			results = append(results, res)
		}
		return nil
	}

	// Mirror the single-op fallback: when no TxManager is wired, run the loop
	// directly (s.Create self-guards txMgr) instead of dereferencing a nil txMgr.
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		return createAll(txCtx)
	})
	if err != nil {
		return nil, logging.LogAndReturn(ctx, "crud.batch_create.failed", err)
	}
	return results, nil
}

func (s *CRUDService) BatchDelete(ctx context.Context, ids []string) error {
	ctx = logging.WithOperation(ctx, s.cfg.Module, "BatchDelete"+s.cfg.EntityName)

	deleteAll := func(runCtx context.Context) error {
		for _, id := range ids {
			if err := s.Delete(runCtx, id); err != nil {
				return err
			}
		}
		return nil
	}

	// Mirror the single-op fallback: when no TxManager is wired, run the loop
	// directly (s.Delete self-guards txMgr) instead of dereferencing a nil txMgr.
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		return deleteAll(txCtx)
	})
	if err != nil {
		return logging.LogAndReturn(ctx, "crud.batch_delete.failed", err)
	}
	return nil
}
