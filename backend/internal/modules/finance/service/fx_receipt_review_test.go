package service

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestProcessPaymentAccounting_PartialForeignPaymentsRelieveTheBookedAmountExactly(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedFXCompany(mock)
	// Booked at 1.006: AR = round(3 x 1.006) = 3.02, but each 1-unit payment
	// rounds to 1.01; relieving per payment would leave -0.01 on AR.
	mock.Seed("Invoice", map[string]any{"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-1",
		"invoice_type": "sales", "status": "sent", "currency": "USD", "exchange_rate": 1.006, "total": 3.0, "balance_due": 3.0})
	for _, id := range []string{"pay-1", "pay-2", "pay-3"} {
		mock.Seed("Payment", map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "payment_number": strings.ToUpper(id),
			"status": "completed", "amount": 1.0, "currency": "USD", "payment_method": "bank_transfer", "direction": "inbound",
			"reference_type": "invoice", "reference_id": "inv-1", "paid_at": "2026-09-20T10:00:00Z"})
	}
	finance := &stubFinanceRepo{accountsByType: map[string]string{"bank": "bank", "accounts_receivable": "ar", "exchange_gain_loss": "fx"},
		journalsByKey: journaledInvoices("inv-1")}
	svc, ctx := newHookTestService(t, mock, finance)

	var ar []float64
	for _, id := range []string{"pay-1", "pay-2", "pay-3"} {
		if _, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: id}); err != nil {
			t.Fatal(err)
		}
		assertBalanced(t, finance.createdEntries)
		ar = append(ar, entriesByAccount(finance.createdEntries)["ar"])
	}
	var total float64
	for _, v := range ar {
		total += v
	}
	if math.Abs(total+3.02) > 1e-9 {
		t.Fatalf("AR relieved %v (%v); want exactly the booked 3.02", total, ar)
	}
}

func seedForeignPO(mock *testutil.MockEntityRepository, rate any) {
	mock.Seed("PurchaseOrder", map[string]any{"id": "po-usd", "tenant_id": "t1", "company_id": "c1", "currency": "USD",
		"status": "received", "exchange_rate": rate})
	mock.Seed("PurchaseOrderItem", map[string]any{"id": "poi-1", "tenant_id": "t1", "company_id": "c1", "purchase_order_id": "po-usd",
		"product_id": "p1", "quantity": 10.0, "received_quantity": 10.0, "unit_price": 2.0})
}

func TestProcessInvoiceAccounting_ForeignBillMatchesReceiptAtThePORate(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedFXCompany(mock)
	seedForeignPO(mock, 50.0)
	mock.Seed("GoodsReceipt", map[string]any{"id": "gr-usd", "tenant_id": "t1", "company_id": "c1", "purchase_order_id": "po-usd",
		"status": "received", "items": []any{map[string]any{"product_id": "p1", "quantity": 10.0}}})
	mock.Seed("Invoice", map[string]any{"id": "bill-usd", "tenant_id": "t1", "company_id": "c1", "invoice_number": "BILL-USD",
		"invoice_type": "purchase", "status": "sent", "supplier_id": "s1", "purchase_order_id": "po-usd", "currency": "USD",
		"total": 20.0, "tax": 0.0, "invoice_date": "2026-09-20",
		"items": []any{map[string]any{"product_id": "p1", "quantity": 10.0, "unit_price": 2.0}}})
	// Received at 50: 10 x 2 x 50 accrued.
	finance := &stubFinanceRepo{
		accountsByType: map[string]string{"accounts_payable": "ap", "purchase_price_variance": "ppv", plugincaps.GoodsReceivedNotInvoicedAccount: "grni"},
		journalsByKey: map[string]*types.Journal{
			plugincaps.GoodsReceiptJournalKey("gr-usd"): {BaseModel: store.BaseModel{ID: "j-rcv"}, TotalDebit: 1000},
		},
	}
	svc, ctx := newHookTestService(t, mock, finance)
	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "bill-usd"}); err != nil {
		t.Fatal(err)
	}
	// The bill (20 USD at 55) clears the 1000 accrued: 10 x 2 x (55 - 50) PPV.
	got := entriesByAccount(finance.createdEntries)
	if math.Abs(got["ppv"]-100) > 1e-9 || math.Abs(got["grni"]-1000) > 1e-9 || math.Abs(got["ap"]+1100) > 1e-9 {
		t.Fatalf("ledger = %+v; want PPV 100", got)
	}
	assertBalanced(t, finance.createdEntries)
}

func TestLoadReceiptAccrualUsesGRNIRatherThanJournalDebit(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedFXCompany(mock)
	mock.Seed("PurchaseOrder", map[string]any{"id": "po-variance", "tenant_id": "t1", "company_id": "c1", "status": "received"})
	mock.Seed("PurchaseOrderItem", map[string]any{"id": "poi-variance", "tenant_id": "t1", "company_id": "c1", "purchase_order_id": "po-variance", "product_id": "p1", "quantity": 1.0, "unit_price": 10.01})
	mock.Seed("GoodsReceipt", map[string]any{"id": "gr-variance", "tenant_id": "t1", "company_id": "c1", "purchase_order_id": "po-variance", "status": "received",
		"items": []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_cost": 10.01}}})
	finance := &stubFinanceRepo{journalsByKey: map[string]*types.Journal{
		plugincaps.GoodsReceiptJournalKey("gr-variance"): {
			BaseModel: store.BaseModel{ID: "j-variance"}, TotalDebit: 10.02,
			Entries: json.RawMessage(`[{"account_ref":"inventory","debit":10.02},{"account_ref":"purchase_price_variance","credit":0.01},{"account_ref":"goods_received_not_invoiced","credit":10.01}]`),
		},
	}}
	svc, ctx := newHookTestService(t, mock, finance)
	for _, source := range []map[string]any{{"goods_receipt_id": "gr-variance"}, {"purchase_order_id": "po-variance"}} {
		acc, found, err := svc.loadReceiptAccrual(ctx, "t1", "c1", source)
		if err != nil || !found || acc.Total != 10.01 || len(acc.Lines) != 1 || acc.Lines[0].Value != 10.01 {
			t.Fatalf("source %+v: accrual %+v, found %v, err %v", source, acc, found, err)
		}
	}
	free := &types.Journal{TotalDebit: 0.01, Entries: json.RawMessage(`[{"account_ref":"inventory","credit":0.01},{"account_ref":"purchase_price_variance","debit":0.01}]`)}
	total, err := svc.receiptJournalAccrualTotal(ctx, "t1", "c1", free, 2)
	if err != nil || total != 0 {
		t.Fatalf("free receipt accrual = %v, err %v", total, err)
	}
}

type lockOrderTrackingCRUD struct {
	plugincaps.CRUDPort
	locks []string
}

func (r *lockOrderTrackingCRUD) ListForUpdate(ctx context.Context, entity string, filter map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	r.locks = append(r.locks, entity+":"+crud.Stringify(filter["id"]))
	return r.CRUDPort.ListForUpdate(ctx, entity, filter, limit, offset)
}

func TestLoadReceiptAccrualLocksPOAndGRInDeterministicOrder(t *testing.T) {
	baseMock := testutil.NewMockEntityRepository()
	seedFXCompany(baseMock)
	baseMock.Seed("PurchaseOrder", map[string]any{"id": "po-1", "tenant_id": "t1", "company_id": "c1", "status": "received"})
	baseMock.Seed("PurchaseOrderItem", map[string]any{"id": "poi-1", "tenant_id": "t1", "company_id": "c1", "purchase_order_id": "po-1", "product_id": "p1", "quantity": 2.0, "unit_price": 10.0, "received_quantity": 2.0})
	baseMock.Seed("GoodsReceipt", map[string]any{"id": "gr-b", "tenant_id": "t1", "company_id": "c1", "purchase_order_id": "po-1", "status": "received",
		"items": []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_cost": 10.0}}})
	baseMock.Seed("GoodsReceipt", map[string]any{"id": "gr-a", "tenant_id": "t1", "company_id": "c1", "purchase_order_id": "po-1", "status": "received",
		"items": []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_cost": 10.0}}})
	finance := &stubFinanceRepo{journalsByKey: map[string]*types.Journal{
		plugincaps.GoodsReceiptJournalKey("gr-a"): {BaseModel: store.BaseModel{ID: "j-a"}, TotalDebit: 10},
		plugincaps.GoodsReceiptJournalKey("gr-b"): {BaseModel: store.BaseModel{ID: "j-b"}, TotalDebit: 10},
	}}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	tracked := &lockOrderTrackingCRUD{CRUDPort: &stubEntityRepo{CRUDPort: crud.NewCRUDPort(baseMock), finance: finance}}
	finance.entityRepo = tracked
	svc := newTestService(depstest.Complete(pluginkit.ServiceDeps{CRUD: tracked, Registry: pluginkit.NewServiceRegistry(), EventBus: events.NewBus(), TxMgr: &stubFinanceTxManager{}}), finance).(*DefaultService)
	txCtx := db.ContextWithTx(ctx, journalTxContextStub{})
	if _, _, err := svc.loadReceiptAccrual(txCtx, "t1", "c1", map[string]any{"purchase_order_id": "po-1"}); err != nil {
		t.Fatal(err)
	}
	want := "PurchaseOrder:po-1,GoodsReceipt:gr-a,GoodsReceipt:gr-b"
	if got := strings.Join(tracked.locks, ","); got != want {
		t.Fatalf("locks = %s, want %s", got, want)
	}
}

func TestBaseCurrencyRate_ForOtherModules(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedFXCompany(mock)
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	var rater plugincaps.BaseCurrencyRater = svc
	fx, err := rater.BaseCurrencyRate(ctx, plugincaps.BaseCurrencyRateRequest{Currency: "usd", Date: parseJournalDate("2026-09-20")})
	if err != nil || !fx.Foreign || fx.Rate != 55 || fx.Base != "EGP" {
		t.Fatalf("fx = %+v, %v", fx, err)
	}
	if fx, err := rater.BaseCurrencyRate(ctx, plugincaps.BaseCurrencyRateRequest{Currency: "EGP"}); err != nil || fx.Foreign || fx.Rate != 1 {
		t.Fatalf("base currency: %+v, %v", fx, err)
	}
	if _, err := rater.BaseCurrencyRate(ctx, plugincaps.BaseCurrencyRateRequest{Currency: "EUR", Label: "Purchase order PO-9"}); err == nil ||
		!strings.Contains(err.Error(), "Purchase order PO-9") {
		t.Fatalf("missing rate must be a labelled validation error, got %v", err)
	}
}

func TestPostingIntoClosedPeriod_AdminOverrideIsWrittenToTheAuditLog(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("FiscalPeriod", map[string]any{"id": "sep", "tenant_id": "t1", "company_id": "c1", "name": "Sep",
		"start_date": "2026-09-01", "end_date": "2026-09-30", "status": "closed"})
	mock.Seed("Invoice", map[string]any{"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-1",
		"invoice_type": "sales", "status": "sent", "total": 100.0, "invoice_date": "2026-09-15"})
	finance := &stubFinanceRepo{accountsByType: map[string]string{"accounts_receivable": "ar", "sales_revenue": "rev"}}
	svc, ctx := newHookTestService(t, mock, finance)
	svc.authz = allowAllAuthz{}
	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "inv-1"}); err != nil {
		t.Fatal(err)
	}
	rows, _, err := svc.Repo().List(ctx, "AuditLog", map[string]any{"entity_type": "FiscalPeriod"}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 || rows[0]["entity_id"] != "sep" || rows[0]["action"] != "post_into_closed_period" || rows[0]["actor_id"] != "u1" {
		t.Fatalf("override audit rows = %+v", rows)
	}
}

func TestProcessInvoiceAccounting_PurchaseOrderBillMatchesItsGoodsReceipts(t *testing.T) {
	cases := []struct {
		name     string
		receipts []map[string]any
		journals map[string]float64
	}{
		{
			// Received in two partial goods receipts; the bill names only the
			// order and clears both receipts' accruals.
			name: "partial goods receipts only",
			receipts: []map[string]any{
				{"id": "gr-a", "status": "completed", "items": []any{map[string]any{"product_id": "p1", "quantity": 3.0, "unit_cost": 100.0}}},
				{"id": "gr-b", "status": "received", "items": []any{map[string]any{"product_id": "p1", "quantity": 7.0, "unit_cost": 100.0}}},
			},
			journals: map[string]float64{"gr-a": 300, "gr-b": 700},
		},
		{
			// A draft receipt posted nothing and accrued nothing.
			name: "draft receipt ignored",
			receipts: []map[string]any{
				{"id": "gr-a", "status": "completed", "items": []any{map[string]any{"product_id": "p1", "quantity": 3.0, "unit_cost": 100.0}}},
				{"id": "gr-b", "status": "received", "items": []any{map[string]any{"product_id": "p1", "quantity": 7.0, "unit_cost": 100.0}}},
				{"id": "gr-draft", "status": "draft", "items": []any{map[string]any{"product_id": "p1", "quantity": 9.0, "unit_cost": 100.0}}},
			},
			journals: map[string]float64{"gr-a": 300, "gr-b": 700},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := testutil.NewMockEntityRepository()
			mock.Seed("PurchaseOrder", map[string]any{"id": "po-2", "tenant_id": "t1", "company_id": "c1", "status": "received"})
			mock.Seed("PurchaseOrderItem", map[string]any{"id": "poi-2", "tenant_id": "t1", "company_id": "c1", "purchase_order_id": "po-2",
				"product_id": "p1", "quantity": 10.0, "received_quantity": 10.0, "unit_price": 100.0})
			for _, gr := range tc.receipts {
				gr["tenant_id"], gr["company_id"], gr["purchase_order_id"] = "t1", "c1", "po-2"
				mock.Seed("GoodsReceipt", gr)
			}
			mock.Seed("Invoice", map[string]any{"id": "bill-po", "tenant_id": "t1", "company_id": "c1", "invoice_number": "BILL-PO",
				"invoice_type": "purchase", "status": "sent", "supplier_id": "s1", "purchase_order_id": "po-2",
				"total": 1100.0, "tax": 0.0, "invoice_date": "2026-09-20",
				"items": []any{map[string]any{"product_id": "p1", "quantity": 10.0, "unit_price": 110.0}}})
			journals := map[string]*types.Journal{}
			for id, total := range tc.journals {
				journals[plugincaps.GoodsReceiptJournalKey(id)] = &types.Journal{BaseModel: store.BaseModel{ID: "j-" + id}, TotalDebit: total}
			}
			finance := &stubFinanceRepo{
				accountsByType: map[string]string{"accounts_payable": "ap", "purchase_price_variance": "ppv", plugincaps.GoodsReceivedNotInvoicedAccount: "grni"},
				journalsByKey:  journals,
			}
			svc, ctx := newHookTestService(t, mock, finance)
			if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "bill-po"}); err != nil {
				t.Fatal(err)
			}
			got := entriesByAccount(finance.createdEntries)
			if len(got) != 3 || math.Abs(got["grni"]-1000) > 1e-9 || math.Abs(got["ppv"]-100) > 1e-9 || math.Abs(got["ap"]+1100) > 1e-9 {
				t.Fatalf("ledger = %+v; want GRNI 1000 + PPV 100 / AP 1100", got)
			}
			assertBalanced(t, finance.createdEntries)
		})
	}
}

func TestStoredBillFX_ConvertsAtTheStoredRate(t *testing.T) {
	fx, err := storedBillFX(map[string]any{"currency": "USD", "exchange_rate": 40.0, "invoice_number": "BILL"}, "EGP")
	if err != nil {
		t.Fatal(err)
	}
	if got := fx.toBase(20); got != 800 {
		t.Fatalf("toBase(20) = %v, want 800", got)
	}
}

func TestPriorBilledLines_SkipsVoidedBillsAndConvertsAtTheStoredRate(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedFXCompany(mock)
	// As the entity repository: an Invoice list carries its lean columns, or
	// the ones the caller names in __fields.
	mock.ListFilterFunc = func(entity string, f map[string]any, rows []map[string]any) []map[string]any {
		if entity != "invoice" {
			return rows
		}
		fields, named := f["__fields"].([]string)
		if !named {
			fields = []string{"invoice_number", "status", "total", "amount_paid", "balance_due"}
		}
		var out []map[string]any
		for _, row := range rows {
			if row["goods_receipt_id"] != f["goods_receipt_id"] {
				continue
			}
			lean := map[string]any{"id": row["id"], "tenant_id": row["tenant_id"], "company_id": row["company_id"]}
			for _, k := range fields {
				lean[k] = row[k]
			}
			out = append(out, lean)
		}
		return out
	}
	items := []any{map[string]any{"product_id": "p1", "quantity": 2.0, "unit_price": 10.0, "subtotal": 20.0}}
	seed := func(id, status string, rate float64) {
		mock.Seed("Invoice", map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "invoice_type": "purchase",
			"status": status, "currency": "USD", "exchange_rate": rate, "goods_receipt_id": "gr-1",
			"items": items, "invoice_number": id,
		})
	}
	seed("bill-void", "voided", 50)
	seed("bill-reversed", "sent", 50)
	seed("bill-prior", "sent", 40)
	seed("bill-now", "sent", 55)
	finance := &stubFinanceRepo{journalsByKey: map[string]*types.Journal{
		"invoice:bill-void":          {BaseModel: store.BaseModel{ID: "j-void"}},
		"invoice:bill-reversed":      {BaseModel: store.BaseModel{ID: "j-rev"}},
		"invoice_void:bill-reversed": {BaseModel: store.BaseModel{ID: "j-rev-void"}},
		"invoice:bill-prior":         {BaseModel: store.BaseModel{ID: "j-prior"}},
		"invoice:bill-now":           {BaseModel: store.BaseModel{ID: "j-now"}},
	}}
	svc, ctx := newHookTestService(t, mock, finance)
	lines, err := svc.priorBilledLines(ctx, "t1", "c1", map[string]any{
		"id": "bill-now", "goods_receipt_id": "gr-1", "invoice_type": "purchase",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lines[0].Qty != 2 || lines[0].Value != 800 {
		t.Fatalf("prior lines = %+v, want one line qty 2 value 800", lines)
	}
}

func TestProcessPaymentAccounting_JournalCarriesItsLines(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedFXCompany(mock)
	mock.Seed("Account", map[string]any{"id": "bank", "tenant_id": "t1", "company_id": "c1", "account_code": "1010", "account_name": "Bank", "account_type": "asset"})
	mock.Seed("Account", map[string]any{"id": "ar", "tenant_id": "t1", "company_id": "c1", "account_code": "1100", "account_name": "Receivables", "account_type": "asset"})
	mock.Seed("Payment", map[string]any{"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "payment_number": "PAY-1", "payment_type": "receipt",
		"status": "completed", "amount": 10.0, "currency": "EGP", "payment_method": "bank_transfer", "direction": "in",
		"customer_id": "cust-1", "paid_at": "2026-09-20T10:00:00Z"})
	mock.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1"})
	finance := &stubFinanceRepo{accountsByType: map[string]string{"bank": "bank", "accounts_receivable": "ar"}}
	svc, ctx := newHookTestService(t, mock, finance)
	if _, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: "pay-1"}); err != nil {
		t.Fatal(err)
	}
	var lines []map[string]any
	if finance.createdJournal == nil || json.Unmarshal(finance.createdJournal.Entries, &lines) != nil || len(lines) != len(finance.createdEntries) {
		t.Fatalf("journal entries = %s, want one line per ledger line (%d)", finance.createdJournal.Entries, len(finance.createdEntries))
	}
	codes := map[string]bool{}
	for _, l := range lines {
		codes[l["account_code"].(string)] = true
	}
	if !codes["1010"] || !codes["1100"] {
		t.Fatalf("journal lines %v, want the bank and receivables accounts by code", lines)
	}
}
