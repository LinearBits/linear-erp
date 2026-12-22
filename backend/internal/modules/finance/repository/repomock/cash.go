package repomock

import (
	"context"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

func (r NoOp) InsertFundTransfer(context.Context, *financetypes.FundTransfer) error { return nil }

func (r NoOp) LockFundTransfer(context.Context, string, string, string) (*financetypes.FundTransfer, error) {
	return nil, nil
}

func (r NoOp) MarkFundTransferVoided(context.Context, *financetypes.FundTransfer) error { return nil }

func (r *Repository) InsertFundTransfer(ctx context.Context, t *financetypes.FundTransfer) error {
	return NoOp{}.InsertFundTransfer(ctx, t)
}

func (r *Repository) LockFundTransfer(ctx context.Context, tid, cid, id string) (*financetypes.FundTransfer, error) {
	return NoOp{}.LockFundTransfer(ctx, tid, cid, id)
}

func (r *Repository) MarkFundTransferVoided(ctx context.Context, t *financetypes.FundTransfer) error {
	return NoOp{}.MarkFundTransferVoided(ctx, t)
}
