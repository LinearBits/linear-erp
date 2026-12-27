package service

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

var errConnection = errors.New("connection reset")

// unreadable is a repository that cannot read one kind of record.
type unreadable struct {
	plugincaps.CRUDPort
	entity string
}

func (u unreadable) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	if entity == u.entity {
		return nil, errConnection
	}
	return u.CRUDPort.Get(ctx, entity, id)
}

type unreadableCustomers struct{ plugincaps.CustomerLookupPort }

func (unreadableCustomers) GetCustomer(context.Context, string) (*plugincaps.CustomerInfo, error) {
	return nil, errConnection
}

// A customer whose group and price list cannot be read is not charged the
// list price as if they had none.
func TestResolvePriceStopsWhenTheCustomerCannotBeRead(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Product", map[string]any{"id": "p1", "price": 100.0, "tenant_id": "t1", "company_id": "c1"})
	port := crud.NewCRUDPort(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	engine := NewPricingEngine(port, unreadableCustomers{}, plugincaps.NewCRUDCatalogLookup(port))

	if out, err := engine.ResolvePrice(ctx, types.ResolvePriceRequest{ProductID: "p1", CustomerID: "cust-1", Quantity: 1}); !errors.Is(err, errConnection) {
		t.Fatalf("priced at %+v, err %v", out, err)
	}
	if _, _, _, err := engine.ApplyPriceList(ctx, "p1", "cust-1", "", 100); !errors.Is(err, errConnection) {
		t.Fatalf("price list: err = %v", err)
	}
	// A customer who is gone has no price of their own.
	if _, err := testPricingEngine(port).ResolvePrice(ctx, types.ResolvePriceRequest{ProductID: "p1", CustomerID: "gone", Quantity: 1}); err != nil {
		t.Fatalf("deleted customer: %v", err)
	}
}

func TestResolvePriceTellsAMissingProductFromAFailedRead(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	port := crud.NewCRUDPort(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	req := types.ResolvePriceRequest{ProductID: "p1", Quantity: 1}

	if _, err := testPricingEngine(port).ResolvePrice(ctx, req); !apperr.IsNotFound(err) {
		t.Fatalf("missing product: err = %v", err)
	}
	if _, err := testPricingEngine(unreadable{port, "Product"}).ResolvePrice(ctx, req); !errors.Is(err, errConnection) {
		t.Fatalf("failed read: err = %v", err)
	}
}

func TestPriceListCurrencyIsNotTakenUnchecked(t *testing.T) {
	port := unreadable{crud.NewCRUDPort(testutil.NewMockEntityRepository()), "Company"}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if err := validatePriceListRecord(ctx, port, map[string]any{"name": "Trade", "currency": "EUR"}); !errors.Is(err, errConnection) {
		t.Fatalf("err = %v", err)
	}
}

// A discount the customer has is not dropped because it could not be read.
func TestResolvePriceStopsWhenACustomerDiscountCannotBeRead(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	ids := map[string]any{"tenant_id": "t1", "company_id": "c1", "status": "active"}
	row := func(fields map[string]any) map[string]any {
		for k, v := range ids {
			fields[k] = v
		}
		return fields
	}
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	repo.Seed("Product", row(map[string]any{"id": "p1", "price": 100.0}))
	repo.Seed("B2bContract", row(map[string]any{"id": "k1", "customer_id": "b2b", "tier_id": "gold"}))
	repo.Seed("B2bTier", row(map[string]any{"id": "gold", "discount_percent": 20.0}))
	repo.Seed("Member", row(map[string]any{"id": "m1", "customer_id": "member", "tier_id": "silver"}))
	repo.Seed("MembershipTier", row(map[string]any{"id": "silver", "discount_percent": 10.0}))
	repo.Seed("Customer", row(map[string]any{"id": "grouped", "customer_group_id": "g1"}))
	repo.Seed("CustomerGroup", row(map[string]any{"id": "g1", "discount_percentage": 5.0, "is_active": true}))
	port := crud.NewCRUDPort(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	for _, tc := range []struct{ customer, group, entity string }{
		{"b2b", "", "B2bTier"},
		{"b2b", "", "Company"},
		{"member", "", "MembershipTier"},
		{"grouped", "g1", "CustomerGroup"},
	} {
		req := types.ResolvePriceRequest{ProductID: "p1", CustomerID: tc.customer, CustomerGroupID: tc.group, Quantity: 1}
		if out, err := testPricingEngine(unreadable{port, tc.entity}).ResolvePrice(ctx, req); !errors.Is(err, errConnection) {
			t.Errorf("%s with an unreadable %s: priced at %+v, err %v", tc.customer, tc.entity, out, err)
		}
		if _, err := testPricingEngine(port).ResolvePrice(ctx, req); err != nil {
			t.Errorf("%s: %v", tc.customer, err)
		}
	}
}
