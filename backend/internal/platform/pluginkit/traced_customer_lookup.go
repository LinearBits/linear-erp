package pluginkit

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// TracedCustomerLookup forwards customer lookups and keeps the existing span names.
type TracedCustomerLookup struct {
	Resolve func(context.Context) (plugincaps.CustomerLookupPort, error)
}

func (p TracedCustomerLookup) GetCustomer(ctx context.Context, customerID string) (*plugincaps.CustomerInfo, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyCustomerLookupPort.GetCustomer")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetCustomer(ctx, customerID)
}

func (p TracedCustomerLookup) GetCustomerByEmail(ctx context.Context, email string) (*plugincaps.CustomerInfo, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyCustomerLookupPort.GetCustomerByEmail")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.GetCustomerByEmail(ctx, email)
}

func (p TracedCustomerLookup) SearchCustomers(ctx context.Context, query string, limit int) ([]plugincaps.CustomerInfo, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyCustomerLookupPort.SearchCustomers")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.SearchCustomers(ctx, query, limit)
}

func (p TracedCustomerLookup) ValidateCustomerCredit(ctx context.Context, customerID string, amount float64) (bool, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyCustomerLookupPort.ValidateCustomerCredit")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return false, err
	}
	return port.ValidateCustomerCredit(ctx, customerID, amount)
}

func (p TracedCustomerLookup) ListCustomers(ctx context.Context, limit int) ([]map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyCustomerLookupPort.ListCustomers")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return port.ListCustomers(ctx, limit)
}

func (p TracedCustomerLookup) CountCustomers(ctx context.Context, tenantID, companyID string) (int64, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.lazyCustomerLookupPort.CountCustomers")
	defer span.End()
	port, err := p.Resolve(ctx)
	if err != nil {
		return 0, err
	}
	return port.CountCustomers(ctx, tenantID, companyID)
}

// CustomerLookupFromRegistry returns a CustomerLookupPort that resolves CapCustomerLookup through
// registry on every call.
func CustomerLookupFromRegistry(registry ServiceRegistry) plugincaps.CustomerLookupPort {
	return TracedCustomerLookup{Resolve: NewPort(registry, CustomerLookupCapability).Resolve}
}
