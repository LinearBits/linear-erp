package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type spyOpenItemsFinanceRepo struct {
	stubFinanceRepo
	openItemsCalls      int
	partyOpenItemsCalls int
	lastPartyID         string
	rows                []types.OpenItemRow
}

func (r *spyOpenItemsFinanceRepo) OpenItems(context.Context, string, string, string, time.Time) ([]types.OpenItemRow, error) {
	r.openItemsCalls++
	return r.rows, nil
}

func (r *spyOpenItemsFinanceRepo) PartyOpenItems(_ context.Context, _, _, _, partyID string, _ time.Time) ([]types.OpenItemRow, error) {
	r.partyOpenItemsCalls++
	r.lastPartyID = partyID
	out := make([]types.OpenItemRow, 0, len(r.rows))
	for _, row := range r.rows {
		if row.PartyID == partyID {
			out = append(out, row)
		}
	}
	return out, nil
}

type countingPartyCRUD struct {
	plugincaps.CRUDPort
	customerGets  int
	customerLists int
}

func (c *countingPartyCRUD) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	if entity == "Customer" {
		c.customerGets++
	}
	return c.CRUDPort.Get(ctx, entity, id)
}

func (c *countingPartyCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == "Customer" {
		c.customerLists++
	}
	return c.CRUDPort.List(ctx, entity, filters, limit, offset)
}

func TestGetOpenItems_UsesPartyOpenItemsAndBatchesPartyNames(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

	rows := make([]types.OpenItemRow, 0, 6)
	for i := 1; i <= 5; i++ {
		cid := fmt.Sprintf("cust-%d", i)
		mock.Seed("Customer", map[string]any{
			"id": cid, "tenant_id": "t1", "company_id": "c1", "full_name": fmt.Sprintf("Customer %d", i),
		})
		rows = append(rows, types.OpenItemRow{
			Kind: "invoice", ID: fmt.Sprintf("inv-%d", i), Type: "sales", Number: fmt.Sprintf("INV-%d", i),
			PartyID: cid, Date: day, DueDate: day, Amount: 10.0, Currency: "USD", ForeignAmount: 10.0,
		})
	}

	finRepo := &spyOpenItemsFinanceRepo{rows: rows}
	counting := &countingPartyCRUD{CRUDPort: crud.NewCRUDPort(mock)}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD:     counting,
		Registry: pluginkit.NewServiceRegistry(),
		EventBus: events.NewBus(),
		TxMgr:    &stubFinanceTxManager{},
	}), finRepo).(*DefaultService)

	// 1. Filtering by PartyID must call PartyOpenItems (not company-wide OpenItems).
	single, err := svc.GetOpenItems(ctx, types.GetOpenItemsRequest{Side: types.SideReceivable, PartyID: "cust-2"})
	if err != nil {
		t.Fatalf("GetOpenItems single party: %v", err)
	}
	if finRepo.partyOpenItemsCalls != 1 || finRepo.openItemsCalls != 0 || finRepo.lastPartyID != "cust-2" {
		t.Fatalf("expected 1 PartyOpenItems call for cust-2 and 0 OpenItems calls, got party=%d open=%d id=%q",
			finRepo.partyOpenItemsCalls, finRepo.openItemsCalls, finRepo.lastPartyID)
	}
	if len(single.Items) != 1 || single.Items[0].PartyName != "Customer 2" {
		t.Fatalf("unexpected single party result: %+v", single.Items)
	}

	// 2. Listing all parties resolves 5 unique customers in 1 batched List call and 0 Get calls.
	counting.customerGets = 0
	counting.customerLists = 0
	all, err := svc.GetOpenItems(ctx, types.GetOpenItemsRequest{Side: types.SideReceivable})
	if err != nil {
		t.Fatalf("GetOpenItems all parties: %v", err)
	}
	if len(all.Items) != 5 {
		t.Fatalf("expected 5 items, got %d", len(all.Items))
	}
	if counting.customerGets != 0 || counting.customerLists != 1 {
		t.Fatalf("expected 0 Customer Get calls and 1 batched List call, got gets=%d lists=%d",
			counting.customerGets, counting.customerLists)
	}
	for _, it := range all.Items {
		if it.PartyName == "" {
			t.Fatalf("missing resolved party name on item %+v", it)
		}
	}
}
