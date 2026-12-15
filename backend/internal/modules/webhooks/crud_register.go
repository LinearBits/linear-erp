package webhooks

import (
	"github.com/LinearBits/linear-erp/internal/modules/webhooks/types"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// RegisterCRUDServices binds webhook entity CRUD services onto the composition-root
// EntityCRUD binder.
func RegisterCRUDServices(binder pluginkit.EntityCRUDBinder, svc types.WebhookService) {
	binder.Register("Webhook", svc)
	binder.Register("WebhookLog", svc.Logs())
	binder.Register("WebhookDeliveryQueue", svc.DeliveryQueue())
}
