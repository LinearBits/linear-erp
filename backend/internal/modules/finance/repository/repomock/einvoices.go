package repomock

import (
	"context"

	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

// einvoiceNoOp is a finance.EInvoiceRepository of a company that never made an
// electronic invoice.
type einvoiceNoOp struct {
	financerepo.EInvoiceRepository
}

func (einvoiceNoOp) CurrentEInvoice(context.Context, string, string, string) (*financetypes.EInvoiceRecord, error) {
	return nil, nil
}
