package repomock

import (
	"context"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

// collectionNoticesNoOp is a finance.CollectionNoticeRepository of a company
// that never wrote to a late payer.
type collectionNoticesNoOp struct{}

func (collectionNoticesNoOp) LockCollectionCustomer(context.Context, string, string, string) error {
	return nil
}

func (collectionNoticesNoOp) CollectionNoticeByKey(context.Context, string, string, string) (*financetypes.CollectionNotice, error) {
	return nil, nil
}

func (collectionNoticesNoOp) SaveCollectionNotice(context.Context, *financetypes.CollectionNotice) error {
	return nil
}

func (collectionNoticesNoOp) FinishCollectionNotice(context.Context, string, string, string, string, string, bool) error {
	return nil
}

func (collectionNoticesNoOp) CollectionNotices(context.Context, string, string, []string, int, bool) ([]financetypes.CollectionNotice, error) {
	return nil, nil
}
