package plugincaps

import (
	"context"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// CRUDCustomerLookup adapts platform.crud for customer-domain reads without
// importing feature modules.
type CRUDCustomerLookup struct {
	crud CRUDPort
}

// NewCRUDCustomerLookup returns a CustomerLookupPort backed by CRUDPort.
func NewCRUDCustomerLookup(crud CRUDPort) CustomerLookupPort {
	return &CRUDCustomerLookup{crud: crud}
}

func (p *CRUDCustomerLookup) GetCustomer(ctx context.Context, customerID string) (*CustomerInfo, error) {
	row, err := crudGetRecord(ctx, p.crud, "Customer", customerID, "customer_id is required", "plugincaps.customer.get_failed", "plugincaps.CRUDCustomerLookup.GetCustomer")
	if err != nil {
		return nil, err
	}
	return customerInfoFromRow(row), nil
}

func (p *CRUDCustomerLookup) GetCustomerByEmail(ctx context.Context, email string) (*CustomerInfo, error) {
	if email == "" {
		return nil, apperr.Validation("email is required")
	}
	items, _, err := p.crud.List(ctx, "Customer", map[string]any{"email": email}, 5, 0)
	if err != nil {
		logCRUDFailure(ctx, "plugincaps.customer.get_by_email_failed", "plugincaps.CRUDCustomerLookup.GetCustomerByEmail", "crud_list", err)
		return nil, err
	}
	for _, row := range items {
		if crudStringify(row["email"]) == email {
			return customerInfoFromRow(row), nil
		}
	}
	return nil, apperr.NotFound("Customer", email)
}

func (p *CRUDCustomerLookup) SearchCustomers(ctx context.Context, query string, limit int) ([]CustomerInfo, error) {
	if limit <= 0 {
		limit = 25
	}
	items, _, err := p.crud.List(ctx, "Customer", map[string]any{"search": query}, int32(limit), 0)
	if err != nil {
		logCRUDFailure(ctx, "plugincaps.customer.search_failed", "plugincaps.CRUDCustomerLookup.SearchCustomers", "crud_list", err)
		return nil, err
	}
	out := make([]CustomerInfo, 0, len(items))
	for _, row := range items {
		out = append(out, *customerInfoFromRow(row))
	}
	return out, nil
}

func (p *CRUDCustomerLookup) ListCustomers(ctx context.Context, limit int) ([]map[string]any, error) {
	return crudListCapped(ctx, p.crud, "Customer", "plugincaps.customer.list_failed", "plugincaps.CRUDCustomerLookup.ListCustomers", limit)
}

func (p *CRUDCustomerLookup) CountCustomers(ctx context.Context, tenantID, companyID string) (int64, error) {
	return crudCountScoped(ctx, p.crud, "Customer", "plugincaps.customer.count_failed", "plugincaps.CRUDCustomerLookup.CountCustomers", tenantID, companyID)
}

func customerInfoFromRow(row map[string]any) *CustomerInfo {
	return &CustomerInfo{
		CustomerID:      crudStringify(row["id"]),
		Name:            crudStringify(row["full_name"]),
		Email:           crudStringify(row["email"]),
		Phone:           crudStringify(row["phone"]),
		CustomerGroupID: crudStringify(row["customer_group_id"]),
		PriceListID:     crudStringify(row["price_list_id"]),
		AllowCredit:     row["allow_credit"] == true || crudStringify(row["allow_credit"]) == "true",
		CreditLimit:     crudToFloat64(row["credit_limit"]),
		CreditUsed:      crudToFloat64(row["account_balance"]),
		StoreCredit:     crudToFloat64(row["store_credit_balance"]),
		IsActive:        row["archived"] != true && !strings.EqualFold(strings.TrimSpace(crudStringify(row["status"])), "blocked"),
	}
}

func (p *CRUDCustomerLookup) ValidateCustomerCredit(ctx context.Context, customerID string, amount float64) (bool, error) {
	info, err := p.GetCustomer(ctx, customerID)
	if err != nil {
		return false, err
	}
	if info == nil || (!info.AllowCredit && info.CreditLimit <= 0) {
		return false, nil
	}
	if info.CreditLimit <= 0 {
		return false, nil
	}
	return info.CreditUsed+amount <= info.CreditLimit, nil
}

var _ CustomerLookupPort = (*CRUDCustomerLookup)(nil)
