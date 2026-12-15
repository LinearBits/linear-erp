package billing

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var billingManifest = pluginkit.New("billing").
	Title("Billing").
	Description("Platform plans, Stripe checkout and portal, invoices, payment methods and Stripe webhooks.").
	Core().
	Requires(pluginkit.Capability(plugincaps.CapAuthorization)).
	PermSet("billing", "view", "edit").
	Routes("/billing").
	PublicRoutes("/billing/webhooks/stripe").
	Functions("platformListPlans", "platformSavePlan").
	Build()

func (m *BillingModule) Manifest() pluginkit.Manifest { return billingManifest }

var _ pluginkit.Plugin = (*BillingModule)(nil)
