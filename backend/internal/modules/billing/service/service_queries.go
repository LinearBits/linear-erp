package service

import (
	"context"
	"regexp"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/billing/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// GetCustomer returns the Stripe customer for a tenant, or nil.
func (s *DefaultService) GetCustomer(ctx context.Context, tenantID string) (*types.StripeCustomer, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.billing.GetCustomer")
	defer span.End()
	return s.repo.GetCustomerByTenant(ctx, tenantID)
}

// GetActiveSubscription returns the tenant's live subscription, or nil.
func (s *DefaultService) GetActiveSubscription(ctx context.Context, tenantID string) (*types.StripeSubscription, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.billing.GetActiveSubscription")
	defer span.End()
	return s.repo.GetActiveSubscription(ctx, tenantID)
}

// ListInvoices returns a page of the tenant's invoices.
func (s *DefaultService) ListInvoices(ctx context.Context, tenantID string, limit, offset int) ([]types.StripeInvoice, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.billing.ListInvoices")
	defer span.End()
	invoices, err := s.repo.ListInvoices(ctx, tenantID, limit, offset)
	if err != nil {
		return nil, err
	}
	if invoices == nil {
		invoices = []types.StripeInvoice{}
	}
	return invoices, nil
}

// CountInvoices returns the number of invoices the tenant has.
func (s *DefaultService) CountInvoices(ctx context.Context, tenantID string) (int, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.billing.CountInvoices")
	defer span.End()
	return s.repo.CountInvoices(ctx, tenantID)
}

// ListPaymentMethods returns the tenant's saved payment methods.
func (s *DefaultService) ListPaymentMethods(ctx context.Context, tenantID string) ([]types.StripePaymentMethod, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.billing.ListPaymentMethods")
	defer span.End()
	methods, err := s.repo.ListPaymentMethods(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if methods == nil {
		methods = []types.StripePaymentMethod{}
	}
	return methods, nil
}

// ListPlans returns the plans a tenant can buy: active plans with a Stripe
// price on at least one cycle. A cycle without a Stripe price shows no price,
// since checkout refuses it, and the Stripe price ids stay on the server.
func (s *DefaultService) ListPlans(ctx context.Context) ([]types.Plan, error) {
	plans, err := s.repo.ListPlans(ctx, true)
	if err != nil {
		return nil, err
	}
	out := make([]types.Plan, 0, len(plans))
	for _, p := range plans {
		if p.StripePriceMonthly == "" && p.StripePriceYearly == "" {
			continue
		}
		if p.StripePriceMonthly == "" {
			p.PriceMonthlyCents = 0
		}
		if p.StripePriceYearly == "" {
			p.PriceYearlyCents = 0
		}
		p.StripePriceMonthly, p.StripePriceYearly = "", ""
		out = append(out, p)
	}
	return out, nil
}

// ListAllPlans returns the whole catalog, inactive plans included.
func (s *DefaultService) ListAllPlans(ctx context.Context) ([]types.Plan, error) {
	plans, err := s.repo.ListPlans(ctx, false)
	if plans == nil && err == nil {
		plans = []types.Plan{}
	}
	return plans, err
}

var (
	planCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,39}$`)
	currencyPattern = regexp.MustCompile(`^[a-z]{3}$`)
)

// maxPlanLimit is the largest limit a plan can set; anything near it is no
// limit in practice, which is what an empty one means.
const maxPlanLimit = 1_000_000

// CreatePlan stores a new plan. A code already in the catalog is refused, so
// "New plan" can never replace a plan workspaces are subscribed to. The insert
// itself decides: two operators creating the same code get one plan and one refusal.
func (s *DefaultService) CreatePlan(ctx context.Context, p types.Plan) (*types.Plan, error) {
	p, err := s.validPlan(ctx, p)
	if err != nil {
		return nil, err
	}
	created, err := s.repo.InsertPlan(ctx, p)
	if err != nil {
		return nil, err
	}
	if !created {
		return nil, apperr.Conflict("a plan with the code " + p.Code + " already exists; edit that plan or pick another code")
	}
	return s.repo.GetPlan(ctx, p.Code)
}

// SavePlan validates p and replaces the plan with the same code. A code that
// names no plan is refused: only CreatePlan adds to the catalog.
func (s *DefaultService) SavePlan(ctx context.Context, p types.Plan) (*types.Plan, error) {
	p, err := s.validPlan(ctx, p)
	if err != nil {
		return nil, err
	}
	found, err := s.repo.UpdatePlan(ctx, p)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, apperr.NotFoundMsg("there is no plan with the code " + p.Code)
	}
	return s.repo.GetPlan(ctx, p.Code)
}

// validPlan trims a plan's fields and checks them.
func (s *DefaultService) validPlan(ctx context.Context, p types.Plan) (types.Plan, error) {
	p.Code = strings.ToLower(strings.TrimSpace(p.Code))
	p.Name = strings.TrimSpace(p.Name)
	p.Description = strings.TrimSpace(p.Description)
	p.Currency = strings.ToLower(strings.TrimSpace(p.Currency))
	p.StripePriceMonthly = strings.TrimSpace(p.StripePriceMonthly)
	p.StripePriceYearly = strings.TrimSpace(p.StripePriceYearly)
	if p.Currency == "" {
		p.Currency = "usd"
	}
	switch {
	case !planCodePattern.MatchString(p.Code):
		return p, apperr.Validation("code must be 2-40 lowercase letters, digits, '-' or '_', starting with a letter")
	case p.Name == "":
		return p, apperr.Validation("name is required")
	case !currencyPattern.MatchString(p.Currency):
		return p, apperr.Validation("currency must be a 3-letter ISO code")
	case p.PriceMonthlyCents < 0 || p.PriceYearlyCents < 0:
		return p, apperr.Validation("prices cannot be negative")
	case p.StripePriceMonthly != "" && !strings.HasPrefix(p.StripePriceMonthly, "price_"),
		p.StripePriceYearly != "" && !strings.HasPrefix(p.StripePriceYearly, "price_"):
		return p, apperr.Validation("Stripe price ids start with price_")
	}
	for _, limit := range []*int{p.PeopleLimit, p.CompanyLimit, p.TillLimit} {
		if limit != nil && (*limit < 1 || *limit > maxPlanLimit) {
			return p, apperr.Validation("a limit is a whole number from 1 to 1000000; leave it empty for no limit")
		}
	}
	modules := make([]string, 0, len(p.IncludedModules))
	seen := map[string]bool{}
	for _, m := range p.IncludedModules {
		m = strings.TrimSpace(m)
		if m != "" && !seen[m] {
			seen[m] = true
			modules = append(modules, m)
		}
	}
	p.IncludedModules = modules
	unknown, err := s.repo.UnknownModuleCodes(ctx, modules)
	if err != nil {
		return p, err
	}
	if len(unknown) > 0 {
		return p, apperr.Validation("unknown modules: " + strings.Join(unknown, ", "))
	}
	return p, nil
}

// StartCheckout opens a Stripe Checkout session for a new subscription. A
// tenant that already has a live subscription changes plans in the portal.
func (s *DefaultService) StartCheckout(ctx context.Context, tenantID string, req types.CheckoutRequest) (string, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.billing.StartCheckout")
	defer span.End()
	if s.stripe == nil {
		return "", apperr.ServiceUnavailable("billing is not configured")
	}
	plan, err := s.repo.GetPlan(ctx, strings.ToLower(strings.TrimSpace(req.PlanCode)))
	if err != nil {
		return "", err
	}
	if plan == nil || !plan.IsActive {
		return "", apperr.Validation("unknown plan")
	}
	var priceID string
	switch req.Cycle {
	case types.CycleMonthly:
		priceID = plan.StripePriceMonthly
	case types.CycleYearly:
		priceID = plan.StripePriceYearly
	default:
		return "", apperr.Validation("cycle must be monthly or yearly")
	}
	if priceID == "" {
		return "", apperr.Validation("this plan is not sold " + string(req.Cycle))
	}
	sub, err := s.repo.GetActiveSubscription(ctx, tenantID)
	if err != nil {
		return "", err
	}
	if sub != nil {
		if sub.Status == "incomplete" {
			return "", apperr.Conflict("the workspace's first subscription payment is still pending; check the billing portal before starting another checkout")
		}
		return "", apperr.Conflict("the workspace already has a subscription; change plans from the billing portal")
	}

	customerID, err := s.ensureCustomer(ctx, tenantID)
	if err != nil {
		return "", err
	}
	url, err := s.stripe.CreateCheckoutSession(ctx, checkoutParams{
		CustomerID: customerID,
		PriceID:    priceID,
		TenantID:   tenantID,
		PlanCode:   plan.Code,
		SuccessURL: req.SuccessURL,
		CancelURL:  req.CancelURL,
	})
	if err != nil {
		logging.LogErrorEvent(ctx, "billing.checkout.stripe_failed", err)
		return "", apperr.ServiceUnavailable("could not start checkout; try again")
	}
	return url, nil
}

// ensureCustomer returns the tenant's Stripe customer, creating it first.
func (s *DefaultService) ensureCustomer(ctx context.Context, tenantID string) (string, error) {
	cust, err := s.repo.GetCustomerByTenant(ctx, tenantID)
	if err != nil {
		return "", err
	}
	if cust != nil {
		return cust.StripeCustomerID, nil
	}
	name, err := s.repo.TenantName(ctx, tenantID)
	if err != nil {
		return "", err
	}
	id, err := s.stripe.CreateCustomer(ctx, tenantID, name)
	if err != nil {
		logging.LogErrorEvent(ctx, "billing.checkout.create_customer_failed", err)
		return "", apperr.ServiceUnavailable("could not start checkout; try again")
	}
	if err := s.repo.UpsertCustomer(ctx, &types.StripeCustomer{TenantID: tenantID, StripeCustomerID: id, Name: name}); err != nil {
		return "", err
	}
	return id, nil
}

// OpenPortal opens the Stripe customer portal for the tenant's customer.
func (s *DefaultService) OpenPortal(ctx context.Context, tenantID, returnURL string) (string, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.billing.OpenPortal")
	defer span.End()
	if s.stripe == nil {
		return "", apperr.ServiceUnavailable("billing is not configured")
	}
	cust, err := s.repo.GetCustomerByTenant(ctx, tenantID)
	if err != nil {
		return "", err
	}
	if cust == nil {
		return "", apperr.NotFound("billing_customer", tenantID)
	}
	url, err := s.stripe.CreatePortalSession(ctx, cust.StripeCustomerID, returnURL)
	if err != nil {
		logging.LogErrorEvent(ctx, "billing.portal.stripe_failed", err)
		return "", apperr.ServiceUnavailable("could not open the billing portal; try again")
	}
	return url, nil
}
