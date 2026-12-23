package customers

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/customers/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// customerReader is the part of the customers service the lookup port reads.
type customerReader interface {
	GetCustomerTyped(ctx context.Context, req types.GetCustomerRequest) (*types.CustomerResponse, error)
	ListCustomersTyped(ctx context.Context, req types.ListCustomersRequest) (*types.ListCustomersResponse, error)
}

// NewCustomerLookupPort adapts the customers service to plugincaps.CustomerLookupPort.
func NewCustomerLookupPort(svc customerReader) plugincaps.CustomerLookupPort {
	return &customerLookupPort{svc: svc}
}

type customerLookupPort struct {
	svc customerReader
}

func (p *customerLookupPort) GetCustomer(ctx context.Context, customerID string) (*plugincaps.CustomerInfo, error) {
	resp, err := p.svc.GetCustomerTyped(ctx, types.GetCustomerRequest{ID: customerID})
	if err != nil {
		return nil, err
	}
	if resp == nil || resp.Customer == nil {
		return nil, apperr.NotFoundMsg("customer not found")
	}
	return toCustomerInfo(resp.Customer), nil
}

func (p *customerLookupPort) GetCustomerByEmail(ctx context.Context, email string) (*plugincaps.CustomerInfo, error) {
	email = strings.TrimSpace(email)
	if email == "" {
		return nil, apperr.Validation("email is required")
	}
	res, err := p.svc.ListCustomersTyped(ctx, types.ListCustomersRequest{
		Search: email,
		Page:   1,
		Size:   5,
	})
	if err != nil {
		return nil, err
	}
	for i := range res.Customers {
		c := &res.Customers[i]
		if strings.EqualFold(strings.TrimSpace(c.Email), email) {
			return toCustomerInfo(c), nil
		}
	}
	return nil, apperr.NotFoundMsg("customer not found")
}

func (p *customerLookupPort) SearchCustomers(ctx context.Context, query string, limit int) ([]plugincaps.CustomerInfo, error) {
	if limit <= 0 {
		limit = 20
	}
	res, err := p.svc.ListCustomersTyped(ctx, types.ListCustomersRequest{
		Search: query,
		Page:   1,
		Size:   limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]plugincaps.CustomerInfo, 0, len(res.Customers))
	for i := range res.Customers {
		out = append(out, *toCustomerInfo(&res.Customers[i]))
	}
	return out, nil
}

func (p *customerLookupPort) CountCustomers(ctx context.Context, tenantID, companyID string) (int64, error) {
	lookupCtx := ctx
	if tenantID != "" {
		lookupCtx = tenant.WithScope(lookupCtx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	}
	res, err := p.svc.ListCustomersTyped(lookupCtx, types.ListCustomersRequest{
		Page: 1,
		Size: 1,
	})
	if err != nil {
		return 0, err
	}
	return res.Total, nil
}

func (p *customerLookupPort) ListCustomers(ctx context.Context, limit int) ([]map[string]any, error) {
	if limit <= 0 {
		limit = 100
	}
	res, err := p.svc.ListCustomersTyped(ctx, types.ListCustomersRequest{
		Page: 1,
		Size: limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(res.Customers))
	for i := range res.Customers {
		c := &res.Customers[i]
		out = append(out, map[string]any{
			"id":                   c.ID,
			"tenant_id":            c.TenantID,
			"company_id":           c.CompanyID,
			"full_name":            c.FullName,
			"email":                c.Email,
			"phone":                c.Phone,
			"customer_type":        c.CustomerType,
			"credit_limit":         c.CreditLimit,
			"account_balance":      c.AccountBalance,
			"store_credit_balance": c.StoreCreditBalance,
			"status":               c.Status,
			"archived":             c.Archived,
		})
	}
	return out, nil
}

func (p *customerLookupPort) ValidateCustomerCredit(ctx context.Context, customerID string, amount float64) (bool, error) {
	resp, err := p.svc.GetCustomerTyped(ctx, types.GetCustomerRequest{ID: customerID})
	if err != nil {
		return false, err
	}
	if resp == nil || resp.Customer == nil {
		return false, apperr.NotFoundMsg("customer not found")
	}
	c := resp.Customer
	if c.CreditLimit <= 0 {
		return false, nil
	}
	creditUsed := c.AccountBalance
	if creditUsed < 0 {
		creditUsed = 0
	}
	available := c.CreditLimit - creditUsed
	return amount <= available, nil
}

func toCustomerInfo(c *types.Customer) *plugincaps.CustomerInfo {
	if c == nil {
		return nil
	}
	name := strings.TrimSpace(c.FullName)
	// A customer may trade unless archived or blocked (VIP and inactive
	// customers still buy).
	isActive := !c.Archived && !strings.EqualFold(strings.TrimSpace(c.Status), "blocked")
	creditUsed := c.AccountBalance
	if creditUsed < 0 {
		creditUsed = 0
	}
	return &plugincaps.CustomerInfo{
		CustomerID:      c.ID,
		Name:            name,
		Email:           c.Email,
		Phone:           c.Phone,
		CustomerType:    c.CustomerType,
		CustomerGroupID: c.CustomerGroupID,
		PriceListID:     c.PriceListID,
		AllowCredit:     c.AllowCredit,
		CreditLimit:     c.CreditLimit,
		CreditUsed:      creditUsed,
		StoreCredit:     c.StoreCreditBalance,
		IsActive:        isActive,
		MergedInto:      c.MergedIntoID,
	}
}

var _ plugincaps.CustomerLookupPort = (*customerLookupPort)(nil)
