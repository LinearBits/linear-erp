package repomock

import (
	"context"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// depositsNoOp is a company that never took a deposit.
type depositsNoOp struct{}

func (depositsNoOp) CreateDepositUse(context.Context, *financetypes.DepositUse) error { return nil }

func (depositsNoOp) DepositUses(context.Context, string, string, []string) ([]financetypes.DepositUse, error) {
	return nil, nil
}

func (depositsNoOp) LiveDepositUsesOfInvoice(context.Context, string, string, string) ([]financetypes.DepositUse, error) {
	return nil, nil
}

func (depositsNoOp) LiveDepositUsesOfRefund(context.Context, string, string, string) ([]financetypes.DepositUse, error) {
	return nil, nil
}

func (depositsNoOp) VoidDepositUse(context.Context, string, string, string, string) (bool, error) {
	return false, nil
}

func (depositsNoOp) VoidInvoiceAllocation(context.Context, string, string, string) (*financetypes.InvoiceAllocation, error) {
	return nil, nil
}

func (depositsNoOp) MoveDeposits(context.Context, string, string, string, string, string, string, string) error {
	return nil
}

func (depositsNoOp) OrderSettlement(context.Context, string, string, string) (financetypes.OrderSettlement, error) {
	return financetypes.OrderSettlement{}, nil
}

func (depositsNoOp) DocumentsMoney(context.Context, string, string, string, []string) (map[string]plugincaps.DocumentMoney, error) {
	return nil, nil
}
