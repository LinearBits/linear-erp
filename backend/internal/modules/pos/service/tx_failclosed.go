package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

func (s *DefaultService) withTx(ctx context.Context, fn db.TxFunc) error {
	return s.deps.TxMgr.WithTx(ctx, fn)
}

func (s *DefaultService) withSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return s.deps.TxMgr.WithSerializableTx(ctx, fn)
}
