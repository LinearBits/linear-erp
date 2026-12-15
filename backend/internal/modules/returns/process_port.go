package returns

import (
	"context"

	returnsservice "github.com/LinearBits/linear-erp/internal/modules/returns/service"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// NewReturnsProcessPort adapts return processing to plugincaps.ReturnsProcessPort.
func NewReturnsProcessPort(deps pluginkit.ServiceDeps) plugincaps.ReturnsProcessPort {
	engine := returnsservice.NewReturnEngine(
		pluginkit.SalesPolicyFromRegistry(deps.Registry),
		pluginkit.SalesLookupFromRegistry(deps.Registry),
		pluginkit.AuthorizationFromRegistry(deps.Registry),
	)
	engine.UseCompanies(deps.CRUD)
	return &returnsProcessPort{engine: engine}
}

type returnsProcessPort struct {
	engine *returnsservice.ReturnEngine
}

func (p *returnsProcessPort) ValidateReturn(
	ctx context.Context,
	req plugincaps.ValidateReturnRequest,
) (*plugincaps.ValidateReturnResponse, error) {
	return p.engine.ValidateReturn(ctx, req)
}

var _ plugincaps.ReturnsProcessPort = (*returnsProcessPort)(nil)
