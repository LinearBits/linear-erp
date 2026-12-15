package billing

import (
	billinghttp "github.com/LinearBits/linear-erp/internal/modules/billing/handlers/http"
	billingrepo "github.com/LinearBits/linear-erp/internal/modules/billing/repository"
	billingservice "github.com/LinearBits/linear-erp/internal/modules/billing/service"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// BillingModule implements pluginkit.Module for Stripe billing integration.
type BillingModule struct {
	deps pluginkit.ServiceDeps
	pluginkit.NoOpMethods
}

// NewModule creates a new billing module.
func NewModule(deps pluginkit.ServiceDeps) *BillingModule {
	return &BillingModule{
		deps: deps,
	}
}

func buildService(deps pluginkit.ServiceDeps) billingservice.Service {
	stripe := billingservice.NewStripeClient(deps.EgressPort, deps.Config.StripeSecretKey, billingservice.StripeAPIBase)
	return billingservice.NewService(billingrepo.NewRepository(deps.DB), stripe)
}

func buildHandler(deps pluginkit.ServiceDeps) *billinghttp.Routes {
	auth := pluginkit.AuthorizationFromRegistry(deps.Registry)
	return billinghttp.NewRoutes(buildService(deps), deps.Config.StripeWebhookSecret, auth)
}

func init() {

	pluginkit.RegisterModule(billingManifest, func(deps pluginkit.ServiceDeps, _ any) pluginkit.Module {
		return NewModule(deps)
	})
}

func (m *BillingModule) Name() string { return "billing" }

func (m *BillingModule) RegisterRoutes(r any) {
	router := pluginkit.MustChiRouter(r, "billing")
	h := buildHandler(m.deps)
	router.Get("/billing/subscription", h.HandleGetSubscription)
	router.Get("/billing/invoices", h.HandleListInvoices)
	router.Get("/billing/payment-methods", h.HandleListPaymentMethods)
	router.Get("/billing/customer", h.HandleGetCustomer)
	router.Get("/billing/plans", h.HandleListPlans)
	router.Post("/billing/checkout", h.HandleCheckout)
	router.Post("/billing/portal", h.HandlePortal)
}

func (m *BillingModule) RegisterFunctions(registry any) {
	registerPlanFunctions(functions.MustRegistry(registry, "billing"), buildService(m.deps))
}

func (m *BillingModule) RegisterPublicRoutes(r any) {
	h := buildHandler(m.deps)
	router := pluginkit.MustChiRouter(r, "billing")
	router.With(ratelimit.RateLimitMiddleware(30)).Post("/billing/webhooks/stripe", h.HandleStripeWebhook)
}
