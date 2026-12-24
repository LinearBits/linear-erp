package receiving

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type billLookup struct {
	plugincaps.FinanceDocumentsPort
	args []string
}

func (b *billLookup) ReceiptBillID(_ context.Context, tenantID, companyID, billID, receiptID string) (string, error) {
	b.args = []string{tenantID, companyID, billID, receiptID}
	return billID, nil
}

type registerLookup struct {
	warehouse string
	found     bool
}

func (registerLookup) RegistersIn(context.Context, string, string, []string) ([]string, error) {
	return nil, nil
}

func (r registerLookup) RegisterWarehouse(context.Context, string, string, string) (string, bool, error) {
	return r.warehouse, r.found, nil
}

func unavailableFinance(context.Context) (plugincaps.FinanceDocumentsPort, error) {
	return nil, plugincaps.ErrCapabilityUnavailable
}

// The posted receipt's bill is finance's; without finance it has none.
func TestPostedReceiptBillIDAsksFinance(t *testing.T) {
	ctx := context.Background()
	scope := receiptScope{TenantID: "t1", CompanyID: "c1"}
	finance := &billLookup{}
	store := &postgresGoodsReceiptStore{financeDocs: func(context.Context) (plugincaps.FinanceDocumentsPort, error) { return finance, nil }}
	if got, err := store.PostedReceiptBillID(ctx, scope, "gr-1"); err != nil || got != receiptBillID("gr-1") {
		t.Fatalf("bill = %q, %v", got, err)
	}
	if want := []string{"t1", "c1", "bill-gr-1", "gr-1"}; len(finance.args) != 4 || finance.args[2] != want[2] || finance.args[3] != want[3] {
		t.Fatalf("finance asked %v, want %v", finance.args, want)
	}
	for name, s := range map[string]*postgresGoodsReceiptStore{
		"unwired":     {},
		"unavailable": {financeDocs: unavailableFinance},
	} {
		if got, err := s.PostedReceiptBillID(ctx, scope, "gr-1"); err != nil || got != "" {
			t.Fatalf("%s: bill = %q, %v; want none", name, got, err)
		}
	}
	failing := &postgresGoodsReceiptStore{financeDocs: func(context.Context) (plugincaps.FinanceDocumentsPort, error) {
		return nil, errors.New("boom")
	}}
	if _, err := failing.PostedReceiptBillID(ctx, scope, "gr-1"); err == nil {
		t.Fatal("a resolve failure must surface")
	}
}

// A quick receipt's register is POS's: a register POS does not know, or POS
// being unavailable, reads as not found (PrepareQuickReceipt then refuses
// it as a validation error).
func TestQuickReceiptRegisterWarehouseFromPOS(t *testing.T) {
	ctx := context.Background()
	scope := receiptScope{TenantID: "t1", CompanyID: "c1"}
	store := func(r plugincaps.POSRegistersPort, err error) *postgresGoodsReceiptStore {
		return &postgresGoodsReceiptStore{registers: func(context.Context) (plugincaps.POSRegistersPort, error) { return r, err }}
	}
	if wh, found, err := store(registerLookup{warehouse: "wh-1", found: true}, nil).registerWarehouse(ctx, scope, "reg-1"); err != nil || !found || wh != "wh-1" {
		t.Fatalf("register warehouse = %q %v %v", wh, found, err)
	}
	if _, found, err := store(nil, plugincaps.ErrCapabilityUnavailable).registerWarehouse(ctx, scope, "reg-1"); err != nil || found {
		t.Fatalf("POS unavailable: found=%v err=%v; want not found", found, err)
	}
	if _, found, err := (&postgresGoodsReceiptStore{}).registerWarehouse(ctx, scope, "reg-1"); err != nil || found {
		t.Fatalf("unwired: found=%v err=%v; want not found", found, err)
	}
}

func TestDefaultReceivingWarehouseSkipsUnavailableWarehouses(t *testing.T) {
	url := os.Getenv("PURCHASING_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("PURCHASING_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, query := range []string{
		`CREATE TEMP TABLE warehouses (id text, tenant_id text, company_id text, is_active bool, archived bool, deleted_at timestamptz, created_at timestamptz) ON COMMIT DROP`,
		`INSERT INTO warehouses VALUES ('inactive', 'tenant', 'company', false, false, NULL, NOW()), ('archived', 'tenant', 'company', true, true, NULL, NOW()), ('other-company', 'tenant', 'other', true, false, NULL, NOW())`,
	} {
		if _, err := tx.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	store := &postgresGoodsReceiptStore{}
	scope := receiptScope{TenantID: "tenant", CompanyID: "company"}
	txCtx := db.ContextWithTx(ctx, tx)
	if got, err := store.DefaultWarehouseID(txCtx, scope); err != nil || got != "" {
		t.Fatalf("default among unavailable warehouses = %q, %v", got, err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO warehouses VALUES ('active', 'tenant', 'company', true, false, NULL, NOW())`); err != nil {
		t.Fatal(err)
	}
	if got, err := store.DefaultWarehouseID(txCtx, scope); err != nil || got != "active" {
		t.Fatalf("default among available warehouses = %q, %v", got, err)
	}
}
