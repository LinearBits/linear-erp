package pos

import (
	"context"
	"time"

	posservice "github.com/LinearBits/linear-erp/internal/modules/pos/service"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// NewPOSLookupPort adapts the POS service to plugincaps.POSLookupPort.
func NewPOSLookupPort(svc posservice.Service) plugincaps.POSLookupPort {
	return &posLookupPort{svc: svc}
}

type posLookupPort struct {
	svc posservice.Service
}

func (p *posLookupPort) IncrementSessionTotals(ctx context.Context, tenantID, companyID, sessionID string, total float64, count int, cashDelta, cardDelta, mobileDelta float64) error {
	return p.svc.IncrementSessionTotals(ctx, tenantID, companyID, sessionID, total, count, cashDelta, cardDelta, mobileDelta)
}

func (p *posLookupPort) AuthorizeSaleSession(ctx context.Context, sessionID string, queuedAt *time.Time) (plugincaps.SaleSession, error) {
	return p.svc.AuthorizeSaleSession(ctx, sessionID, queuedAt)
}

func (p *posLookupPort) AdjustSessionTotalsForVoid(ctx context.Context, tenantID, companyID, sessionID string, saleTotal, cashDelta, cardDelta, mobileDelta float64) error {
	return p.svc.AdjustSessionTotalsForVoid(ctx, tenantID, companyID, sessionID, saleTotal, cashDelta, cardDelta, mobileDelta)
}

func (p *posLookupPort) AddSessionRefund(ctx context.Context, tenantID, companyID, sessionID string, amount float64) error {
	return p.svc.AddSessionRefund(ctx, tenantID, companyID, sessionID, amount)
}

func (p *posLookupPort) GetRegister(ctx context.Context, registerID string) (map[string]any, error) {
	return p.svc.Registers().Get(ctx, registerID)
}

func (p *posLookupPort) IncrementRegisterBalance(ctx context.Context, tenantID, companyID, registerID string, delta float64) error {
	return p.svc.IncrementRegisterBalance(ctx, tenantID, companyID, registerID, delta)
}

var _ plugincaps.POSLookupPort = (*posLookupPort)(nil)
