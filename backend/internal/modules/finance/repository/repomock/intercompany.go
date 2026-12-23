package repomock

import (
	"context"

	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
)

// intercompanyNoOp is a finance.IntercompanyRepository of a workspace whose
// companies have nothing to do with each other. What only the functions between
// companies call is left to a test that needs it.
type intercompanyNoOp struct {
	financerepo.IntercompanyRepository
}

func (intercompanyNoOp) IntercompanyPaymentOf(context.Context, string, string, string) (string, error) {
	return "", nil
}
