package customers

import (
	"context"
	"testing"

	customerstypes "github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/store"
)

type mockCustomersService struct {
	crud.Service
	customer *customerstypes.Customer
	list     []customerstypes.Customer
}

func (m *mockCustomersService) ListCustomersTyped(_ context.Context, req customerstypes.ListCustomersRequest) (*customerstypes.ListCustomersResponse, error) {
	return &customerstypes.ListCustomersResponse{Customers: m.list, Total: int64(len(m.list))}, nil
}

func (m *mockCustomersService) GetCustomerTyped(_ context.Context, req customerstypes.GetCustomerRequest) (*customerstypes.CustomerResponse, error) {
	if m.customer == nil || (req.ID != "" && m.customer.ID != req.ID) {
		return &customerstypes.CustomerResponse{}, nil
	}
	return &customerstypes.CustomerResponse{Customer: m.customer}, nil
}

func (m *mockCustomersService) Interactions() crud.Service { return m }
func (m *mockCustomersService) Segments() crud.Service     { return m }
func (m *mockCustomersService) Groups() crud.Service       { return m }
func (m *mockCustomersService) Transactions() crud.Service { return m }
func (m *mockCustomersService) LogInteraction(context.Context, customerstypes.LogInteractionRequest) (*customerstypes.InteractionResponse, error) {
	return nil, nil
}
func (m *mockCustomersService) ListInteractions(context.Context, customerstypes.ListInteractionsRequest) (*customerstypes.ListInteractionsResponse, error) {
	return nil, nil
}
func (m *mockCustomersService) IssueGoodwillStoreCredit(context.Context, customerstypes.IssueGoodwillStoreCreditRequest) (*customerstypes.IssueGoodwillStoreCreditResponse, error) {
	return nil, nil
}

func TestCustomerLookupPortGetCustomer(t *testing.T) {
	svc := &mockCustomersService{
		customer: &customerstypes.Customer{
			BaseModel: store.BaseModel{ID: "cust-1"},
			FullName:  "Acme Retail",
			Email:     "buyer@acme.test",
			Status:    "active",
		},
	}
	port := NewCustomerLookupPort(svc)

	info, err := port.GetCustomer(context.Background(), "cust-1")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if info.Name != "Acme Retail" {
		t.Fatalf("expected name Acme Retail, got %q", info.Name)
	}
}

// The customer's own price list reaches sales pricing through the lookup port.
func TestCustomerLookupPortCarriesPriceList(t *testing.T) {
	stored, err := conv.ToStructResult[customerstypes.Customer](map[string]any{
		"id": "cust-1", "full_name": "Acme Retail", "status": "active",
		"customer_group_id": "grp-1", "price_list_id": "pl-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	info, err := NewCustomerLookupPort(&mockCustomersService{customer: &stored}).GetCustomer(context.Background(), "cust-1")
	if err != nil {
		t.Fatal(err)
	}
	if info.PriceListID != "pl-1" || info.CustomerGroupID != "grp-1" {
		t.Fatalf("price list %q group %q, want pl-1 and grp-1", info.PriceListID, info.CustomerGroupID)
	}
}

func TestCustomerLookupPortValidateCredit(t *testing.T) {
	svc := &mockCustomersService{
		customer: &customerstypes.Customer{
			BaseModel:      store.BaseModel{ID: "cust-1"},
			CreditLimit:    100,
			AccountBalance: 40,
			Status:         "active",
		},
	}
	port := NewCustomerLookupPort(svc)

	ok, err := port.ValidateCustomerCredit(context.Background(), "cust-1", 50)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !ok {
		t.Fatal("expected credit validation to pass")
	}
}

var _ plugincaps.CustomerLookupPort = (*customerLookupPort)(nil)
