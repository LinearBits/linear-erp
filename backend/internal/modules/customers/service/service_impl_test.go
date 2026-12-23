package service

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestDefaultService_ListCustomersTyped(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	repo := newStubCustomerRepo()
	svc := newService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		return r
	}(), EventBus: events.NewBus(), TxMgr: testutil.NoOpTxManager{}}), repo.custRepo)

	t.Run("empty list", func(t *testing.T) {
		resp, err := svc.ListCustomersTyped(ctx, types.ListCustomersRequest{})
		if err != nil {
			t.Fatalf("ListCustomersTyped: %v", err)
		}
		if len(resp.Customers) != 0 {
			t.Errorf("expected empty list; got %d", len(resp.Customers))
		}
	})

	t.Run("with search", func(t *testing.T) {
		resp, err := svc.ListCustomersTyped(ctx, types.ListCustomersRequest{Search: "test"})
		if err != nil {
			t.Fatalf("ListCustomersTyped search: %v", err)
		}
		if !resp.Success {
			t.Error("expected success")
		}
	})

	t.Run("repository error", func(t *testing.T) {
		repo.custRepo.stubError = errors.New("db error")
		_, err := svc.ListCustomersTyped(ctx, types.ListCustomersRequest{})
		if err == nil {
			t.Fatal("expected error; got nil")
		}
		repo.custRepo.stubError = nil // reset
	})
}

func TestDefaultService_GetCustomerTyped(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	repo := newStubCustomerRepo()
	svc := newService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		return r
	}(), EventBus: events.NewBus(), TxMgr: testutil.NoOpTxManager{}}), repo.custRepo)

	t.Run("not found", func(t *testing.T) {
		_, err := svc.GetCustomerTyped(ctx, types.GetCustomerRequest{ID: "non-existent"})
		if err == nil {
			t.Fatalf("expected error for not found, got nil")
		}
	})

	t.Run("found", func(t *testing.T) {
		repo.custRepo.stubCustomer = &types.Customer{BaseModel: store.BaseModel{ID: "c123"}, FullName: "John Doe"}
		resp, err := svc.GetCustomerTyped(ctx, types.GetCustomerRequest{ID: "c123"})
		if err != nil {
			t.Fatalf("GetCustomerTyped: %v", err)
		}
		if resp.Customer == nil || resp.Customer.ID != "c123" {
			t.Errorf("expected customer c123; got %+v", resp.Customer)
		}
	})

	t.Run("repository error", func(t *testing.T) {
		repo.custRepo.stubError = errors.New("db error")
		_, err := svc.GetCustomerTyped(ctx, types.GetCustomerRequest{ID: "c123"})
		if err == nil {
			t.Fatal("expected error; got nil")
		}
	})
}

type stubCustomerEntityRepo struct {
	testutil.StubEntityRepository
	custRepo *stubCustRepo
}

func newStubCustomerRepo() *stubCustomerEntityRepo {
	return &stubCustomerEntityRepo{
		custRepo: &stubCustRepo{
			balances:     make(map[string]float64),
			storeCredit:  make(map[string]float64),
			returns:      make(map[string]map[string]any),
			transactions: make([]*types.CustomerTransaction, 0),
		},
	}
}

func (s *stubCustomerEntityRepo) Get(_ context.Context, entity, id string) (map[string]any, error) {
	if s.custRepo.stubError != nil {
		return nil, s.custRepo.stubError
	}
	if entity == "Company" || entity == "companies" {
		return map[string]any{"id": id, "currency": "USD"}, nil
	}
	if s.custRepo.stubCustomer != nil && s.custRepo.stubCustomer.ID == id {
		return map[string]any{"id": id, "full_name": s.custRepo.stubCustomer.FullName}, nil
	}
	return nil, errors.New("not found")
}

func (s *stubCustomerEntityRepo) Create(_ context.Context, _ string, payload map[string]any) (map[string]any, error) {
	out := make(map[string]any)
	for k, v := range payload {
		out[k] = v
	}
	if out["id"] == nil || out["id"] == "" {
		out["id"] = "gen-id"
	}
	return out, nil
}

func (s *stubCustomerEntityRepo) Update(
	_ context.Context,
	_, _ string,
	payload map[string]any,
) (map[string]any, error) {
	return payload, nil
}

func (s *stubCustomerEntityRepo) List(
	_ context.Context,
	entity string,
	filters map[string]any,
	_, _ int32,
) ([]map[string]any, int64, error) {
	if s.custRepo.stubError != nil {
		return nil, 0, s.custRepo.stubError
	}
	if entity == "Return" {
		if ret, ok := s.custRepo.returns[crud.Stringify(filters["id"])]; ok {
			return []map[string]any{ret}, 1, nil
		}
	}
	return []map[string]any{}, 0, nil
}

func (s *stubCustomerEntityRepo) Delete(_ context.Context, _, _ string) (bool, error) {
	return true, nil
}

func (s *stubCustomerEntityRepo) HardDelete(_ context.Context, _, _ string) (bool, error) {
	return true, nil
}

var _ plugincaps.CRUDPort = crud.NewCRUDPort((*stubCustomerEntityRepo)(nil))

type stubCustRepo struct {
	stubCustomer      *types.Customer
	stubError         error
	balances          map[string]float64
	transactions      []*types.CustomerTransaction
	stubTxByRef       *types.CustomerTransaction
	transactionsByRef map[string]*types.CustomerTransaction
	storeCredit       map[string]float64
	returns           map[string]map[string]any
}

func (r *stubCustRepo) CollectionContacts(context.Context, string, string, []string, int) ([]types.CustomerInteraction, error) {
	return nil, nil
}

func (s *stubCustRepo) AcquireCreditIdempotencyLock(context.Context, string, string, string, string) error {
	return nil
}

func (s *stubCustRepo) AdjustStoreCredit(_ context.Context, _, _, customerID string, delta float64) (float64, float64, error) {
	if s.stubError != nil {
		return 0, 0, s.stubError
	}
	before := s.storeCredit[customerID]
	if before+delta < 0 {
		return before, before, apperr.InsufficientBalance("insufficient store credit")
	}
	s.storeCredit[customerID] = before + delta
	return before, before + delta, nil
}

func (s *stubCustRepo) Create(_ context.Context, _ *types.Customer) error {
	return nil
}

func (s *stubCustRepo) GetByID(_ context.Context, _, _, _ string) (*types.Customer, error) {
	if s.stubError != nil {
		return nil, s.stubError
	}
	return s.stubCustomer, nil
}

func (s *stubCustRepo) Update(_ context.Context, _ *types.Customer) error {
	return nil
}

func (s *stubCustRepo) Delete(_ context.Context, _, _, _ string) error {
	return nil
}

func (s *stubCustRepo) List(
	_ context.Context,
	_, _ string,
	_ store.QueryOptions,
) (store.ListResult[types.Customer], error) {
	if s.stubError != nil {
		return store.ListResult[types.Customer]{}, s.stubError
	}
	return store.ListResult[types.Customer]{Items: nil, Total: 0}, nil
}

func (s *stubCustRepo) Count(_ context.Context, _, _ string, _ []store.FilterOption) (int64, error) {
	return 0, nil
}

func (s *stubCustRepo) Exists(_ context.Context, _, _, _ string) (bool, error) {
	return false, nil
}

func (s *stubCustRepo) BulkCreate(_ context.Context, _ []types.Customer) error {
	return nil
}

func (s *stubCustRepo) BulkUpdate(_ context.Context, _ []types.Customer) error {
	return nil
}

func (s *stubCustRepo) Sum(_ context.Context, _, _, _ string, _ []store.FilterOption) (float64, error) {
	return 0, nil
}

func (s *stubCustRepo) GetByPhone(_ context.Context, _, _, _ string) (*types.Customer, error) {
	return nil, nil
}

func (s *stubCustRepo) GetByEmail(_ context.Context, _, _, _ string) (*types.Customer, error) {
	return nil, nil
}

func (s *stubCustRepo) SearchCustomers(
	_ context.Context,
	_, _, _ string,
	_ store.QueryOptions,
) (store.ListResult[types.Customer], error) {
	return store.ListResult[types.Customer]{}, nil
}

func (s *stubCustRepo) GetCustomerBalance(_ context.Context, _, _, customerID string) (float64, error) {
	if s.stubError != nil {
		return 0, s.stubError
	}
	return s.balances[customerID], nil
}

func (s *stubCustRepo) DecrementBalance(_ context.Context, _, _, customerID string, amount float64) (float64, error) {
	if s.stubError != nil {
		return 0, s.stubError
	}
	s.balances[customerID] -= amount
	return s.balances[customerID], nil
}

func (s *stubCustRepo) IncrementBalance(_ context.Context, _, _, customerID string, amount float64) (float64, error) {
	if s.stubError != nil {
		return 0, s.stubError
	}
	s.balances[customerID] += amount
	return s.balances[customerID], nil
}

func (s *stubCustRepo) CreateTransaction(_ context.Context, tx *types.CustomerTransaction) error {
	if s.stubError != nil {
		return s.stubError
	}
	s.transactions = append(s.transactions, tx)
	return nil
}

func (s *stubCustRepo) FindTransactionByReference(
	_ context.Context,
	_, _, refType, refID string,
) (*types.CustomerTransaction, error) {
	if s.stubError != nil {
		return nil, s.stubError
	}
	if s.transactionsByRef != nil {
		return s.transactionsByRef[refType+":"+refID], nil
	}
	return s.stubTxByRef, nil
}

func (s *stubCustRepo) CreateInteraction(_ context.Context, _ *types.CustomerInteraction) error {
	return nil
}

func (s *stubCustRepo) ListInteractions(
	_ context.Context,
	_, _, _, _ string,
	_ store.QueryOptions,
) (store.ListResult[types.CustomerInteraction], error) {
	return store.ListResult[types.CustomerInteraction]{}, nil
}
