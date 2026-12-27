package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// withTx keeps no audit entry of a change that a rule of the company refuses.
func (s *DefaultService) withTx(ctx context.Context, fn db.TxFunc) error {
	return s.deps.TxMgr.WithTx(audit.OnlyCommitted(ctx), fn)
}

// withSerializableTx is withTx for a change that must not run beside another.
func (s *DefaultService) withSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return s.deps.TxMgr.WithSerializableTx(audit.OnlyCommitted(ctx), fn)
}
