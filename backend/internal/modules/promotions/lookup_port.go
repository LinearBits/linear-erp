package promotions

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type promotionsLookupPort struct {
	svc crud.Service
}

func NewPromotionsLookupPort(svc crud.Service) plugincaps.PromotionsLookupPort {
	return promotionsLookupPort{svc: svc}
}

func (p promotionsLookupPort) ListPromotions(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return p.svc.List(ctx, filters, limit, offset)
}

var _ plugincaps.PromotionsLookupPort = promotionsLookupPort{}
