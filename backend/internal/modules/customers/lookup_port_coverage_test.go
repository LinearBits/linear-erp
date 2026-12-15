package customers

import (
	"context"
	"errors"
	"testing"

	customerstypes "github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type lookupPushService struct {
	crud.Service
	customer *customerstypes.Customer
	list     []customerstypes.Customer
	listErr  error
	getErr   error
}

func (m *lookupPushService) ListCustomersTyped(_ context.Context, _ customerstypes.ListCustomersRequest) (*customerstypes.ListCustomersResponse, error) {
	if m.listErr != nil {
		return nil, m.listErr
	}
	return &customerstypes.ListCustomersResponse{Customers: m.list, Total: int64(len(m.list))}, nil
}

func (m *lookupPushService) GetCustomerTyped(_ context.Context, req customerstypes.GetCustomerRequest) (*customerstypes.CustomerResponse, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	if m.customer == nil || (req.ID != "" && m.customer.ID != req.ID) {
		return &customerstypes.CustomerResponse{}, nil
	}
	return &customerstypes.CustomerResponse{Customer: m.customer}, nil
}

func (m *lookupPushService) Interactions() crud.Service { return m }
func (m *lookupPushService) Segments() crud.Service     { return m }
func (m *lookupPushService) Groups() crud.Service       { return m }
func (m *lookupPushService) Transactions() crud.Service { return m }
func (m *lookupPushService) LogInteraction(context.Context, customerstypes.LogInteractionRequest) (*customerstypes.InteractionResponse, error) {
	return nil, nil
}
func (m *lookupPushService) ListInteractions(context.Context, customerstypes.ListInteractionsRequest) (*customerstypes.ListInteractionsResponse, error) {
	return nil, nil
}
func (m *lookupPushService) IssueGoodwillStoreCredit(context.Context, customerstypes.IssueGoodwillStoreCreditRequest) (*customerstypes.IssueGoodwillStoreCreditResponse, error) {
	return nil, nil
}

func TestCustomerLookupPortCoverage(t *testing.T) {
	t.Parallel()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "admin"})

	svc := &lookupPushService{
		customer: &customerstypes.Customer{
			BaseModel:      store.BaseModel{ID: "cust-1", TenantID: "t1", CompanyID: "c1"},
			FullName:       "Acme Retail",
			Email:          "buyer@acme.test",
			Status:         "active",
			CreditLimit:    100,
			AccountBalance: 40,
		},
		list: []customerstypes.Customer{
			{BaseModel: store.BaseModel{ID: "cust-1"}, FullName: "Acme Retail", Email: "buyer@acme.test", Status: "active"},
			{BaseModel: store.BaseModel{ID: "cust-2", Archived: true}, FullName: "Other", Email: "other@test.com", Status: "inactive", AccountBalance: -5},
		},
	}
	port := NewCustomerLookupPort(svc)

	if _, err := port.GetCustomerByEmail(ctx, ""); err == nil {
		t.Fatal("expected validation for empty email")
	}
	info, err := port.GetCustomerByEmail(ctx, "buyer@acme.test")
	if err != nil || info == nil || info.Name != "Acme Retail" {
		t.Fatalf("GetCustomerByEmail info=%+v err=%v", info, err)
	}
	if _, err := port.GetCustomerByEmail(ctx, "missing@test.com"); err == nil {
		t.Fatal("expected not found")
	}

	results, err := port.SearchCustomers(ctx, "acme", 0)
	if err != nil || len(results) != 2 {
		t.Fatalf("SearchCustomers=%d err=%v", len(results), err)
	}

	count, err := port.CountCustomers(ctx, "t1", "c1")
	if err != nil || count != 2 {
		t.Fatalf("CountCustomers=%d err=%v", count, err)
	}

	rows, err := port.ListCustomers(ctx, 0)
	if err != nil || len(rows) != 2 {
		t.Fatalf("ListCustomers=%d err=%v", len(rows), err)
	}
	if rows[0]["full_name"] != "Acme Retail" {
		t.Fatalf("row=%+v", rows[0])
	}

	ok, err := port.ValidateCustomerCredit(ctx, "cust-1", 50)
	if err != nil || !ok {
		t.Fatalf("ValidateCustomerCredit ok=%v err=%v", ok, err)
	}

	svc.customer.CreditLimit = 0
	ok, err = port.ValidateCustomerCredit(ctx, "cust-1", 999)
	if err != nil || ok {
		t.Fatalf("zero credit limit ok=%v err=%v, want refused", ok, err)
	}

	svc.customer.CreditLimit = 100
	svc.customer.AccountBalance = 90
	ok, err = port.ValidateCustomerCredit(ctx, "cust-1", 20)
	if err != nil || ok {
		t.Fatalf("over limit ok=%v err=%v", ok, err)
	}

	if info := toCustomerInfo(nil); info != nil {
		t.Fatal("expected nil customer info")
	}
	if info := toCustomerInfo(&customerstypes.Customer{BaseModel: store.BaseModel{Archived: true}, Status: "inactive"}); info == nil || info.IsActive {
		t.Fatalf("inactive info=%+v", info)
	}

	svc.getErr = errors.New("boom")
	if _, err := port.GetCustomer(ctx, "cust-1"); err == nil {
		t.Fatal("expected get error")
	}
	svc.getErr = nil
	svc.customer = nil
	if _, err := port.GetCustomer(ctx, "cust-1"); err == nil {
		t.Fatal("expected not found")
	}
}

var _ plugincaps.CustomerLookupPort = (*customerLookupPort)(nil)
