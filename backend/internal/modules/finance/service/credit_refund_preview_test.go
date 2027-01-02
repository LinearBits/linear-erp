package service

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type previewAllocations struct {
	*refundStubRepo
	batches int
	err     error
}

type lockedCreditReads struct {
	*refundStubRepo
	batches [][]string
	reads   int
	lockErr error
}

func (r *lockedCreditReads) LockRefundPayments(_ context.Context, tenant, company string, ids []string) error {
	if tenant != "t1" || company != "c1" || r.reads != 0 {
		return errors.New("payments must be locked in scope before reading allocations")
	}
	r.batches = append(r.batches, slices.Clone(ids))
	return r.lockErr
}

func (r *lockedCreditReads) PaymentCreditAllocations(
	_ context.Context, _, _ string, ids []string,
) ([]types.InvoiceAllocation, []types.CreditRefundAllocation, error) {
	if r.reads >= len(r.batches) || !slices.Equal(ids, r.batches[r.reads]) {
		return nil, nil, errors.New("read outside locked payment batch")
	}
	r.reads++
	return nil, nil, nil
}

func TestRefundPaymentsLockEveryBatchBeforeReadingAllocations(t *testing.T) {
	t.Parallel()
	svc, ctx, stub := newRefundTestService(t, testutil.NewMockEntityRepository())
	reader := &lockedCreditReads{refundStubRepo: stub}
	svc.financeRepo = reader
	ids := make([]string, pagination.InternalScanBatch+1)
	for i := range ids {
		ids[i] = fmt.Sprintf("pay-%04d", len(ids)-i)
	}
	load := func() error {
		_, err := svc.loadPaymentCredits(ctx, "t1", "c1", ids, "USD", true)
		return err
	}
	if err := load(); err != nil {
		t.Fatal(err)
	}
	if reader.reads != 2 || len(reader.batches) != 2 || len(reader.batches[1]) != 1 ||
		!slices.Equal(ids, slices.Concat(reader.batches...)) {
		t.Fatalf("expected two batches in payment order, got %d locks and %d reads", len(reader.batches), reader.reads)
	}
	reader.reads = 0
	reader.batches = nil
	reader.lockErr = errors.New("lock failed")
	if err := load(); !errors.Is(err, reader.lockErr) || reader.reads != 0 {
		t.Fatalf("failed lock: error %v, reads %d", err, reader.reads)
	}
}

func (r *previewAllocations) PaymentCreditAllocations(_ context.Context, tenant, company string, ids []string) ([]types.InvoiceAllocation, []types.CreditRefundAllocation, error) {
	r.batches++
	if tenant != "t1" || company != "c1" || !slices.Equal(ids, []string{"pay-1", "pay-2", "pay-3"}) {
		return nil, nil, errors.New("wrong payment scope")
	}
	return r.allocations, r.refunds, r.err
}

type previewReads struct {
	plugincaps.CRUDPort
	gets    map[string]int
	queries map[string]int
	locks   []string
}

func (r *previewReads) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	r.gets[entity]++
	return r.CRUDPort.Get(ctx, entity, id)
}

func (r *previewReads) ListData(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, error) {
	r.queries[entity]++
	return r.CRUDPort.ListData(ctx, entity, filters, limit, offset)
}

func (r *previewReads) ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == "Payment" {
		r.locks = append(r.locks, crud.Stringify(filters["id"]))
	}
	return r.CRUDPort.ListForUpdate(ctx, entity, filters, limit, offset)
}

func TestRefundSourcesBatchesPreviewAndKeepsLockedAmounts(t *testing.T) {
	t.Parallel()
	mock := testutil.NewMockEntityRepository()
	seedCustomerCredit(mock)
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD", "timezone": "America/New_York"})
	mock.Seed("Invoice", map[string]any{
		"id": "eur", "tenant_id": "t1", "company_id": "c1", "invoice_type": "sales", "status": "paid",
		"currency": "EUR", "exchange_rate": 1.25, "invoice_number": "EUR1",
	})
	mock.Seed("Payment",
		map[string]any{"id": "pay-2", "tenant_id": "t1", "company_id": "c1", "payment_type": "receipt", "status": "completed",
			"customer_id": "cust-1", "amount": 35.0, "currency": "USD", "paid_at": "2026-02-02T03:00:00Z"},
		map[string]any{"id": "pay-3", "tenant_id": "t1", "company_id": "c1", "payment_type": "receipt", "status": "completed",
			"customer_id": "cust-1", "amount": 20.0, "currency": "EUR", "exchange_rate": 1.25, "created_at": "2026-02-03T02:00:00Z"},
	)
	_, ctx, stub := newRefundTestService(t, mock)
	stub.allocations = []types.InvoiceAllocation{
		{SourceType: types.AllocationPayment, SourceID: "pay-1", InvoiceID: "eur", Amount: 10},
		{SourceType: types.AllocationPayment, SourceID: "pay-2", InvoiceID: "eur", Amount: 5},
		{SourceType: types.AllocationPayment, SourceID: "pay-3", InvoiceID: "eur", Amount: 1.5},
	}
	stub.refunds = []types.CreditRefundAllocation{{SourceType: types.AllocationPayment, SourceID: "pay-1", Amount: 3.5}}
	reader := &previewAllocations{refundStubRepo: stub}
	reads := &previewReads{CRUDPort: crud.NewCRUDPort(mock), gets: map[string]int{}, queries: map[string]int{}}
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: reads, Registry: pluginkit.NewServiceRegistry(), EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{},
	}), reader).(*DefaultService)
	load := func(lock bool) ([]refundSource, error) {
		return svc.refundSources(ctx, "t1", "c1", customerRefundSide, "cust-1", "USD", lock)
	}
	preview, err := load(false)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview) != 4 || preview[1].open != 64 || preview[2].open != 28.75 || preview[3].open != 18.5 ||
		!preview[1].date.Equal(day("2026-02-01")) || !preview[2].date.Equal(day("2026-02-01")) || !preview[3].date.Equal(day("2026-02-02")) {
		t.Fatalf("wrong preview: %+v", preview)
	}
	if reader.batches != 1 || reads.gets["Company"] != 1 || reads.gets["Payment"] != 0 || reads.gets["Invoice"] != 0 ||
		reads.queries["Payment"] != 1 || reads.queries["Invoice"] != 1 || len(reads.locks) != 0 {
		t.Fatalf("preview reads: batches=%d, gets=%v, lists=%v, locks=%v", reader.batches, reads.gets, reads.queries, reads.locks)
	}
	locked, err := load(true)
	if err != nil || !reflect.DeepEqual(preview, locked) {
		t.Fatalf("locked result = %+v, error=%v, preview=%+v", locked, err, preview)
	}
	if reader.batches != 1 || !slices.Equal(reads.locks, []string{"pay-1", "pay-2", "pay-3"}) {
		t.Fatalf("posting: preview reads=%d, payment locks=%v", reader.batches, reads.locks)
	}
	stub.allocations[0].InvoiceID = "missing"
	if _, err := load(false); !apperr.IsNotFound(err) {
		t.Fatalf("missing invoice: %v", err)
	}
	reader.err = errors.New("allocation lookup failed")
	if _, err := load(false); !errors.Is(err, reader.err) {
		t.Fatalf("allocation error: %v", err)
	}
}
