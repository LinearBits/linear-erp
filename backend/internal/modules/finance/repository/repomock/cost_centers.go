package repomock

import (
	"context"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

// costCentersNoOp is a finance.CostCenterRepository of a company without cost
// centers.
type costCentersNoOp struct{}

func (costCentersNoOp) CostCenters(context.Context, string, string) ([]financetypes.CostCenter, error) {
	return nil, nil
}

func (costCentersNoOp) CostCenterDefaults(context.Context, string, string) ([]financetypes.CostCenterDefault, error) {
	return nil, nil
}

func (costCentersNoOp) SetCostCenterDefault(context.Context, string, string, financetypes.CostCenterDefault, string) error {
	return nil
}

func (costCentersNoOp) AggregateLedgersByCostCenter(context.Context, string, string, string, string) ([]financetypes.CostCenterLedgerRow, error) {
	return nil, nil
}
