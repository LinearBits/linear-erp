package service

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/sales/service/sale"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/journalpost"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func dec(v float64) decimal.Decimal { return decimal.NewFromFloat(v) }

func journalTotals(lines []plugincaps.JournalLine) (debit, credit float64, byAccount map[string]float64) {
	byAccount = map[string]float64{}
	for _, l := range lines {
		debit += l.Debit
		credit += l.Credit
		byAccount[l.AccountID] += l.Debit - l.Credit
	}
	return math.Round(debit*100) / 100, math.Round(credit*100) / 100, byAccount
}

func TestSaleJournalLines(t *testing.T) {
	product := &types.Product{TrackInventory: true, CostPrice: 10}
	cases := []struct {
		name string
		p    saleParams
		cogs []saleCOGSLine
		want map[string]float64 // net debit (+) / credit (-) per account
	}{
		{
			name: "cash sale with tax rule",
			p: saleParams{Total: dec(115), Tax: dec(15), Tenders: []sale.Tender{{Method: "cash", Amount: dec(115)}},
				Items: []types.ProcessSaleItem{{TaxTotal: dec(15), Taxes: []types.SaleLineTax{{RuleID: "vat", Amount: 15}}}}},
			want: map[string]float64{saleAcctCash: 115, saleAcctTaxPayable: -15, saleAcctRevenue: -100},
		},
		{
			name: "split card and cash with tip",
			p: saleParams{Total: dec(115), Tax: dec(15), TipAmount: dec(5),
				Tenders: []sale.Tender{{Method: "credit_card", Amount: dec(60)}, {Method: "cash", Amount: dec(60)}}},
			want: map[string]float64{saleAcctCardClearing: 60, saleAcctCash: 60, saleAcctTipsPayable: -5, saleAcctTaxPayable: -15, saleAcctRevenue: -100},
		},
		{
			name: "gift card, loyalty, on account (credit) and mobile wallet",
			p: saleParams{Total: dec(120), Tenders: []sale.Tender{
				{Method: "gift_card", Amount: dec(20)}, {Method: "loyalty_points", Amount: dec(5)},
				{Method: "credit", Amount: dec(90)}, {Method: "mobile_payment", Amount: dec(5)},
			}},
			want: map[string]float64{saleAcctGiftCard: 20, saleAcctLoyalty: 5, saleAcctReceivable: 90, saleAcctCardClearing: 5, saleAcctRevenue: -120},
		},
		{
			name: "tax split per rule with an unattributed remainder",
			p: saleParams{Total: dec(130), Tax: dec(30), Tenders: []sale.Tender{{Method: "cash", Amount: dec(130)}},
				Items: []types.ProcessSaleItem{{TaxTotal: dec(10), Taxes: []types.SaleLineTax{{RuleID: "b", Amount: 10}}}, {TaxTotal: dec(15), Taxes: []types.SaleLineTax{{RuleID: "a", Amount: 15}}}, {TaxTotal: dec(5)}}},
			want: map[string]float64{saleAcctCash: 130, saleAcctTaxPayable: -30, saleAcctRevenue: -100},
		},
		{
			name: "cost of goods sold",
			p:    saleParams{Total: dec(50), Tenders: []sale.Tender{{Method: "cash", Amount: dec(50)}}, ProductByID: map[string]*types.Product{"p": product}},
			cogs: []saleCOGSLine{{ProductID: "p", Quantity: 2, UnitCost: 10}, {ProductID: "q", Quantity: 1, UnitCost: 0}},
			want: map[string]float64{saleAcctCash: 50, saleAcctRevenue: -50, saleAcctCOGS: 20, saleAcctInventory: -20},
		},
		{
			name: "unknown tender goes to undeposited funds",
			p:    saleParams{Total: dec(10), Tenders: []sale.Tender{{Method: "barter", Amount: dec(10)}}},
			want: map[string]float64{saleAcctUndeposited: 10, saleAcctRevenue: -10},
		},
		{
			name: "zero sale posts nothing",
			p:    saleParams{},
			want: map[string]float64{},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.p.InvoiceNumber = "INV-1"
			lines := saleJournalLines(c.p, c.cogs)
			debit, credit, got := journalTotals(lines)
			if debit != credit {
				t.Fatalf("unbalanced: debit %v credit %v (%+v)", debit, credit, lines)
			}
			for acct, want := range c.want {
				if math.Abs(got[acct]-want) > 0.001 {
					t.Errorf("%s = %v, want %v (%+v)", acct, got[acct], want, lines)
				}
			}
			if len(c.want) == 0 && len(lines) != 0 {
				t.Fatalf("expected no lines, got %+v", lines)
			}
		})
	}
}

func TestSaleTaxByRuleLines(t *testing.T) {
	lines := saleTaxByRule(saleParams{Tax: dec(30), Items: []types.ProcessSaleItem{
		{TaxTotal: dec(10), Taxes: []types.SaleLineTax{{RuleID: "b", Amount: 10}}}, {TaxTotal: dec(15), Taxes: []types.SaleLineTax{{RuleID: "a", Amount: 15}}}, {TaxTotal: dec(0), Taxes: []types.SaleLineTax{{RuleID: "a", Amount: 0}}}, {TaxTotal: dec(5)},
	}})
	if len(lines) != 3 || !strings.Contains(lines[0].label, "rule a") || lines[0].amount != 15 ||
		!strings.Contains(lines[1].label, "rule b") || lines[1].amount != 10 || lines[2].amount != 5 {
		t.Fatalf("tax lines = %+v", lines)
	}
}

// fakeJournalPort records postings and can refuse them.
type fakeJournalPort struct {
	plugincaps.FinancePostPort
	refuse  []string
	err     error
	posted  []plugincaps.JournalEntryRequest
	entryID string
}

func (f *fakeJournalPort) PostJournalEntry(_ context.Context, req plugincaps.JournalEntryRequest) (plugincaps.JournalPostResult, error) {
	if f.err != nil {
		return plugincaps.JournalPostResult{}, f.err
	}
	if len(f.refuse) > 0 {
		return plugincaps.JournalPostResult{ValidationErrors: f.refuse}, nil
	}
	f.posted = append(f.posted, req)
	id := f.entryID
	if id == "" {
		id = "jrn-1"
	}
	return plugincaps.JournalPostResult{Posted: true, EntryID: id}, nil
}

func (f *fakeJournalPort) GetAccount(context.Context, string, string) (map[string]any, error) {
	return nil, nil
}

// nopSaleStore is a sale store that keeps nothing.
type nopSaleStore struct{}

func (nopSaleStore) CreateSaleWithItems(context.Context, *types.Sale, []types.SaleItem) error {
	return nil
}

// mockSaleStore is the sale store of tests that run on the mock entity
// repository: sales go to its "Sale" rows.
type mockSaleStore struct {
	repo *testutil.MockEntityRepository
}

func newMockSaleStore(repo *testutil.MockEntityRepository) *mockSaleStore {
	return &mockSaleStore{repo: repo}
}

func (m *mockSaleStore) CreateSaleWithItems(ctx context.Context, sale *types.Sale, items []types.SaleItem) error {
	if err := testutil.NewMockGenericRepository[types.Sale](m.repo, "Sale").Create(ctx, sale); err != nil {
		return err
	}
	return testutil.NewMockGenericRepository[types.SaleItem](m.repo, "SaleItem").BulkCreate(ctx, items)
}

// fakeJournalRequests is finance's journal request ledger as sales sees it.
type fakeJournalRequests struct {
	requests  []plugincaps.JournalRequest
	reversals []plugincaps.JournalReversal
	outcome   plugincaps.JournalRequestOutcome
	err       error
	listed    []string
	retried   []string
}

func (f *fakeJournalRequests) PostOrQueue(_ context.Context, req plugincaps.JournalRequest) (plugincaps.JournalRequestOutcome, error) {
	f.requests = append(f.requests, req)
	return f.outcome, f.err
}

func (f *fakeJournalRequests) ReverseOrCancel(_ context.Context, rev plugincaps.JournalReversal) (plugincaps.JournalRequestOutcome, error) {
	f.reversals = append(f.reversals, rev)
	return f.outcome, f.err
}

func (f *fakeJournalRequests) ListRequests(_ context.Context, sources []string, status string, _, _ int) ([]plugincaps.JournalRequestRecord, int64, error) {
	f.listed = append(f.listed, strings.Join(sources, ",")+"|"+status)
	return []plugincaps.JournalRequestRecord{{SourceType: "sale", SourceID: "s1", Status: "pending", LastError: "period closed"}}, 3, f.err
}

func (f *fakeJournalRequests) RetryPending(_ context.Context, sources []string, _ int) (int, int, error) {
	f.retried = append(f.retried, strings.Join(sources, ","))
	return 3, 2, f.err
}

type recordingOutbox struct{ events []events.Event }

func (o *recordingOutbox) Enqueue(_ context.Context, ev events.Event) error {
	o.events = append(o.events, ev)
	return nil
}

// journalService is a sales service whose registry holds finance's journal
// request ledger (nil: finance not built) and whose outbox records events.
func journalService(requests *fakeJournalRequests) (*DefaultService, *recordingOutbox) {
	reg := pluginkit.NewServiceRegistry()
	if requests != nil {
		reg.Register(plugincaps.CapJournalRequests, requests)
	}
	outbox := &recordingOutbox{}
	return &DefaultService{deps: pluginkit.ServiceDeps{Registry: reg}, outbox: outbox}, outbox
}

func journalCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
}

func cashSaleParams() saleParams {
	return saleParams{
		SaleID: "s1", TenantID: "t1", CompanyID: "c1", InvoiceNumber: "INV-00000001", Now: time.Now(),
		Total: dec(115), Tax: dec(15), Tenders: []sale.Tender{{Method: "cash", Amount: dec(115)}},
	}
}

func TestPostSaleJournal_GoesToFinanceOrTheOutbox(t *testing.T) {
	t.Run("finance takes the request, keyed by the sale", func(t *testing.T) {
		requests := &fakeJournalRequests{outcome: plugincaps.JournalRequestOutcome{Posted: true, JournalID: "jrn-1"}}
		svc, outbox := journalService(requests)
		if err := svc.postSaleJournal(journalCtx(), nil, cashSaleParams()); err != nil {
			t.Fatal(err)
		}
		if len(requests.requests) != 1 || len(outbox.events) != 0 {
			t.Fatalf("requests=%d outbox=%d", len(requests.requests), len(outbox.events))
		}
		got := requests.requests[0]
		if got.SourceType != types.JournalSourceSale || got.SourceID != "s1" || got.SourceNumber != "INV-00000001" ||
			got.Entry.DedupeKey != "sale:s1" || got.Entry.CompanyID != "c1" || len(got.Entry.Lines) == 0 {
			t.Fatalf("request = %+v", got)
		}
	})
	t.Run("a refused journal stays with finance, the sale completes", func(t *testing.T) {
		requests := &fakeJournalRequests{outcome: plugincaps.JournalRequestOutcome{Pending: true, LastError: "period closed"}}
		svc, _ := journalService(requests)
		if err := svc.postSaleJournal(journalCtx(), nil, cashSaleParams()); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("finance not built: the request goes on the outbox", func(t *testing.T) {
		svc, outbox := journalService(nil)
		if err := svc.postSaleJournal(journalCtx(), nil, cashSaleParams()); err != nil {
			t.Fatal(err)
		}
		if len(outbox.events) != 1 || outbox.events[0].Type != journalpost.EventPostRequested || outbox.events[0].TenantID != "t1" {
			t.Fatalf("outbox = %+v", outbox.events)
		}
	})
}

// A posting may be deferred, never lost: when finance cannot take it and
// there is no outbox, the sale fails.
func TestPostSaleJournal_FailsWhenNothingCanTakeIt(t *testing.T) {
	svc := &DefaultService{deps: pluginkit.ServiceDeps{Registry: pluginkit.NewServiceRegistry()}}
	if err := svc.postSaleJournal(journalCtx(), nil, cashSaleParams()); err == nil {
		t.Fatal("a posting that can be neither posted nor deferred must fail the sale")
	}
	requests := &fakeJournalRequests{err: errors.New("connection reset")}
	svc, _ = journalService(requests)
	if err := svc.postSaleJournal(journalCtx(), nil, cashSaleParams()); err == nil {
		t.Fatal("an infrastructure error from finance must fail the sale")
	}
}

func TestReverseSaleJournal_AsksFinanceToUndoTheSaleJournal(t *testing.T) {
	requests := &fakeJournalRequests{outcome: plugincaps.JournalRequestOutcome{Cancelled: true}}
	svc, _ := journalService(requests)
	if err := svc.reverseSaleJournal(journalCtx(), crud.NewCRUDPort(testutil.NewMockEntityRepository()), "t1", "c1", "s1", "INV-1"); err != nil {
		t.Fatal(err)
	}
	if len(requests.reversals) != 1 {
		t.Fatalf("reversals = %+v", requests.reversals)
	}
	rev := requests.reversals[0]
	if rev.DedupeKey != "sale:s1" || rev.ReversalKey != "sale_void:s1" || rev.SourceType != types.JournalSourceSaleVoid ||
		rev.CompanyID != "c1" || rev.LinePrefix != "Void: " || rev.Description != "Void of POS sale INV-1" {
		t.Fatalf("reversal = %+v", rev)
	}

	svc, outbox := journalService(nil)
	if err := svc.reverseSaleJournal(journalCtx(), crud.NewCRUDPort(testutil.NewMockEntityRepository()), "t1", "c1", "s1", "INV-1"); err != nil {
		t.Fatal(err)
	}
	if len(outbox.events) != 1 || outbox.events[0].Type != journalpost.EventReverseRequested {
		t.Fatalf("without finance the reversal goes on the outbox: %+v", outbox.events)
	}
}

func TestPendingSaleJournals_ComeFromFinance(t *testing.T) {
	requests := &fakeJournalRequests{}
	svc, _ := journalService(requests)
	out, err := svc.ListPendingSaleJournals(journalCtx(), ListPendingSaleJournalsRequest{})
	if err != nil || out["total"] != int64(3) || requests.listed[0] != "sale,sale_void,return|pending" {
		t.Fatalf("list = %+v %v %v", out, err, requests.listed)
	}
	retried, err := svc.RetryPendingSaleJournals(journalCtx(), RetryPendingSaleJournalsRequest{})
	if err != nil || retried["posted"] != 2 || retried["still_pending"] != 1 {
		t.Fatalf("retry = %+v %v", retried, err)
	}
	if _, err := svc.ListPendingSaleJournals(journalCtx(), ListPendingSaleJournalsRequest{Status: "bogus"}); err == nil {
		t.Fatal("an unknown status must be refused")
	}

	svc, _ = journalService(nil)
	out, err = svc.ListPendingSaleJournals(journalCtx(), ListPendingSaleJournalsRequest{})
	if err != nil || out["total"] != int64(0) {
		t.Fatalf("without finance nothing is pending: %+v %v", out, err)
	}
	if _, err := svc.RetryPendingSaleJournals(journalCtx(), RetryPendingSaleJournalsRequest{}); err == nil {
		t.Fatal("retrying without finance must say accounting is unavailable")
	}
}

type listErrCRUD struct {
	plugincaps.CRUDPort
	err error
}

func (c listErrCRUD) List(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return nil, 0, c.err
}

type getErrCRUD struct {
	plugincaps.CRUDPort
	err error
}

func (c getErrCRUD) List(_ context.Context, entity string, _ map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	if entity == "ProductVariant" {
		return nil, 0, c.err
	}
	return nil, 0, nil
}

func (c getErrCRUD) Get(context.Context, string, string) (map[string]any, error) {
	return nil, c.err
}

type variantCountingCRUD struct {
	plugincaps.CRUDPort
	variantLists int
	variantGets  int
}

func (c *variantCountingCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == "ProductVariant" {
		c.variantLists++
	}
	return c.CRUDPort.List(ctx, entity, filters, limit, offset)
}

func (c *variantCountingCRUD) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	if entity == "ProductVariant" {
		c.variantGets++
	}
	return c.CRUDPort.Get(ctx, entity, id)
}

func TestSaleCOGS_BatchesVariantLookupsInSingleQuery(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("ProductVariant",
		map[string]any{"id": "v1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "cost_price": 4.5},
		map[string]any{"id": "v2", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "cost_price": 7.25, "archived": true},
		map[string]any{"id": "v3", "tenant_id": "t1", "company_id": "c1", "product_id": "p2", "cost_price": 0.0},
	)
	counting := &variantCountingCRUD{CRUDPort: crud.NewCRUDPort(repo)}
	svc := &DefaultService{}
	p := saleParams{
		SaleID: "s1", TenantID: "t1", CompanyID: "c1",
		Items: []types.ProcessSaleItem{
			{ProductID: "p1", VariantID: "v1", Quantity: 2},
			{ProductID: "p1", VariantID: "v1", Quantity: 1},
			{ProductID: "p1", VariantID: "v2", Quantity: 3},
			{ProductID: "p2", VariantID: "v3", Quantity: 1},
			{ProductID: "p2", VariantID: "v-missing", Quantity: 1},
		},
		ProductByID: map[string]*types.Product{
			"p1": {TrackInventory: true, CostPrice: 10},
			"p2": {TrackInventory: true, CostPrice: 12},
		},
	}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	lines, err := svc.saleCOGS(ctx, counting, p)
	if err != nil {
		t.Fatalf("saleCOGS: %v", err)
	}
	if counting.variantGets != 0 || counting.variantLists != 1 {
		t.Fatalf("expected 0 ProductVariant Get calls and 1 batched List call, got gets=%d lists=%d",
			counting.variantGets, counting.variantLists)
	}
	if len(lines) != 5 {
		t.Fatalf("expected 5 COGS lines, got %+v", lines)
	}
	wantCosts := []float64{4.5, 4.5, 7.25, 12, 12}
	for i, want := range wantCosts {
		if lines[i].UnitCost != want {
			t.Fatalf("line %d unit cost = %v, want %v", i, lines[i].UnitCost, want)
		}
	}
}

func TestSaleCOGS_FailsWhenLookupsFail(t *testing.T) {
	svc := &DefaultService{}
	p := saleParams{
		SaleID: "s1", TenantID: "t1", CompanyID: "c1",
		Items:       []types.ProcessSaleItem{{ProductID: "p1", VariantID: "v1", Quantity: 1}},
		ProductByID: map[string]*types.Product{"p1": {TrackInventory: true, CostPrice: 5}},
	}
	if _, err := svc.saleCOGS(context.Background(), listErrCRUD{err: errors.New("db down")}, p); err == nil {
		t.Fatal("a failed stock-movement lookup must fail the sale")
	}
	if _, err := svc.saleCOGS(context.Background(), getErrCRUD{err: errors.New("db down")}, p); err == nil {
		t.Fatal("a failed variant cost lookup must fail the sale")
	}
	lines, err := svc.saleCOGS(context.Background(), crud.NewCRUDPort(testutil.NewMockEntityRepository()), p)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lines[0].UnitCost != 5 {
		t.Fatalf("missing variant should fall back to product cost: %+v", lines)
	}
}

// A line costed by its stock movement uses that cost only: stock that came in
// without a cost left inventory at zero, so its sale books no cost of goods
// rather than the product's cost price.
func TestSaleCOGS_UsesTheMovementCostOnly(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("StockMovement",
		map[string]any{"id": "m1", "tenant_id": "t1", "company_id": "c1", "reference_type": "sale", "reference_id": "s1", "product_id": "p-free", "unit_cost": 0.0, "quantity": -1.0},
		map[string]any{"id": "m2", "tenant_id": "t1", "company_id": "c1", "reference_type": "sale", "reference_id": "s1", "product_id": "p-cost", "unit_cost": 3.0, "quantity": -2.0},
	)
	svc := &DefaultService{}
	p := saleParams{
		SaleID: "s1", TenantID: "t1", CompanyID: "c1",
		Items: []types.ProcessSaleItem{{ProductID: "p-free", Quantity: 1}, {ProductID: "p-cost", Quantity: 2}},
		ProductByID: map[string]*types.Product{
			"p-free": {TrackInventory: true, CostPrice: 9},
			"p-cost": {TrackInventory: true, CostPrice: 9},
		},
	}
	lines, err := svc.saleCOGS(context.Background(), crud.NewCRUDPort(repo), p)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lines[0].ProductID != "p-cost" || lines[0].UnitCost != 3 {
		t.Fatalf("lines = %+v, want only p-cost at its movement cost 3", lines)
	}
}

// A failed inventory account lookup fails the sale instead of booking the
// cost against plain Inventory.
func TestClassifyInventoryAccounts_FailsWhenTheLookupFails(t *testing.T) {
	err := classifyInventoryAccounts(context.Background(), listDataErrCRUD{err: errors.New("db down")}, "t1", "c1",
		[]saleCOGSLine{{ProductID: "p1", Quantity: 1, UnitCost: 2}})
	if err == nil {
		t.Fatal("a failed account lookup must fail the sale")
	}
}

type listDataErrCRUD struct {
	plugincaps.CRUDPort
	err error
}

func (c listDataErrCRUD) ListData(context.Context, string, map[string]any, int32, int32) ([]map[string]any, error) {
	return nil, c.err
}
