package plugincaps

import "context"

// PromotionsLookupPort exposes promotion-owned read models to other modules.
type PromotionsLookupPort interface {
	ListPromotions(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
}
