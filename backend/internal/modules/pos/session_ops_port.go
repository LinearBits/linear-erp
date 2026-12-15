package pos

import (
	"context"

	posservice "github.com/LinearBits/linear-erp/internal/modules/pos/service"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type sessionOpsPort struct {
	svc posservice.Service
}

func NewSessionOpsPort(svc posservice.Service) plugincaps.POSSessionOpsPort {
	return sessionOpsPort{svc: svc}
}

func (p sessionOpsPort) AdjustRegisterCash(ctx context.Context, req plugincaps.AdjustRegisterCashOpsRequest) (any, error) {
	return p.svc.AdjustRegisterCash(ctx, req)
}
