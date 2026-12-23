package finance

import (
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// depositHoldingPort shows a module with its own deposit rules nothing but
// holding and releasing.
type depositHoldingPort struct {
	plugincaps.DepositHoldingPort
}

// NewDepositHoldingPort adapts finance to plugincaps.DepositHoldingPort.
func NewDepositHoldingPort(svc financeservice.Service) plugincaps.DepositHoldingPort {
	return depositHoldingPort{svc}
}
