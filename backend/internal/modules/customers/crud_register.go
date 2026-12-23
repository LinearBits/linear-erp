package customers

import (
	"github.com/LinearBits/linear-erp/internal/modules/customers/service"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// RegisterCRUDServices binds customers entity CRUD services onto the composition-root binder.
func RegisterCRUDServices(binder pluginkit.EntityCRUDBinder, svc service.Service) {
	binder.Register("Customer", svc)
	binder.Register("CustomerInteraction", svc.Interactions())
	binder.Register("CustomerSegment", svc.Segments())
	binder.Register("CustomerGroup", svc.Groups())
	binder.Register("CustomerTransaction", svc.Transactions())
	binder.Register("CustomerEnquiry", svc.Enquiries())
	binder.Register("CustomerCampaign", svc.Campaigns())
}
