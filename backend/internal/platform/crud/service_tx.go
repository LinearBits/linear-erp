package crud

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

func (s *CRUDService) withTx(ctx context.Context, fn db.TxFunc) error {
	return s.txMgr.WithTx(ctx, fn)
}
