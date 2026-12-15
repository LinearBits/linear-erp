package plugincaps

import (
	"context"
)

// ---------------------------------------------------------------------------
// webhooks.delivery
// ---------------------------------------------------------------------------

// WebhooksDeliveryPort starts the outbound webhook delivery worker without
// importing the webhooks module from the composition root / jobs runner.
type WebhooksDeliveryPort interface {
	StartDeliveryWorker(ctx context.Context)
}
