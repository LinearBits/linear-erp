//go:build integration

package http_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	tipsservice "github.com/LinearBits/linear-erp/internal/modules/tips/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestTipPayoutIntegration: payoutTips pays an employee's unpaid, unvoided
// tips up to a date in one transaction — Dr tips payable / Cr cash, entries
// marked paid under one payout id — replays on the same idempotency key and
// finds nothing left to pay on a new one.
func TestTipPayoutIntegration(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	seedSaleJournalChart(ctx, t, db, tenantID, companyID, []saleJournalAccount{
		{"1000", "Cash on Hand", "asset", "cash"},
		{"2151", "Tips Payable", "liability", "tips_payable"},
	})

	// Tips as checkout books them (sales/service/service_sale_tip.go): one per
	// sale, owed to the cashier of the sale's session, and voided with a
	// voided sale. The cashier is new each run, so the payout sees only these.
	testutil.SeedMinimalSaleFixtures(ctx, t, db, tenantID, companyID)
	employeeID := uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, first_name, last_name) VALUES ($1, $2, $3, 'Tipped', 'Cashier')`,
		employeeID, tenantID, companyID); err != nil {
		t.Fatalf("seed cashier: %v", err)
	}
	registerID, sessionID := seedCashierRegisterSession(ctx, t, db, tenantID, companyID, employeeID)
	type entry struct {
		amount float64
		date   string
		status string
	}
	ids := map[string]entry{
		uuid.NewString(): {2.50, "2026-09-01", "unpaid"},
		uuid.NewString(): {1.25, "2026-09-10", "unpaid"},
		uuid.NewString(): {9.00, "2026-09-05", "voided"},
		uuid.NewString(): {4.00, "2026-09-30", "unpaid"},
	}
	for id, e := range ids {
		saleID, saleStatus := uuid.NewString(), "completed"
		if e.status == "voided" {
			saleStatus = "voided"
		}
		// sales_void_state_chk: a voided sale carries the flag and the time too.
		if _, err := db.Exec(ctx, `INSERT INTO sales (id, tenant_id, company_id, register_id, session_id, cashier_id, subtotal, total, status, voided, voided_at)
			VALUES ($1, $2, $3, $4, $5, $6, 20, 20, $7, $7 = 'voided', CASE WHEN $7 = 'voided' THEN now() END)`,
			saleID, tenantID, companyID, registerID, sessionID, employeeID, saleStatus); err != nil {
			t.Fatalf("seed tipped sale: %v", err)
		}
		if _, err := db.Exec(ctx, `INSERT INTO tip_entries (id, tenant_id, company_id, sale_id, cashier_session_id, employee_id, amount, currency, payment_method, tip_date, status, voided)
			VALUES ($1, $2, $3, $4, $5, $6, $7, 'USD', 'cash', $8, $9, $9 = 'voided')`,
			id, tenantID, companyID, saleID, sessionID, employeeID, e.amount, e.date, e.status); err != nil {
			t.Fatalf("seed tip entry: %v", err)
		}
	}

	entityRepo := repository.NewPostgresEntityRepository(db)
	crudPort := crud.NewCRUDPort(entityRepo)
	txMgr := typedrepo.NewTxManager(db)
	deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), TxMgr: txMgr, DB: db})
	financeSvc := financeservice.NewService(
		httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: events.NewBus(), TxMgr: txMgr}),
		finrepo.NewRepository(db),
	)
	deps.Registry.Register(plugincaps.CapFinancePost, financemodule.NewFinancePostPort(financeSvc, crudPort))
	drawer := &returnCashOps{}
	deps.Registry.Register(plugincaps.CapPOSSessionOps, drawer)
	handler := residualFunctionHandler(t, tenantID, companyID, "tips", entityRepo, func(reg *functions.Registry) {
		tipsservice.RegisterFunctions(reg, tipsservice.New(deps))
	})

	key := uuid.NewString()
	req := map[string]any{"employee_id": employeeID, "up_to": "2026-09-15", "method": "cash", "register_id": "reg-tips", "session_id": "sess-tips", "notes": "weekly", "idempotency_key": key}
	paid := decodeFunctionData(t, doFunctionPostIT(t, handler, "/payoutTips", req), "payoutTips")
	payoutID, _ := paid["payout_id"].(string)
	if paid["count"] != float64(2) || paid["total"] != 3.75 || payoutID == "" || paid["journal_id"] == "" {
		t.Fatalf("payout = %v", paid)
	}
	if got := saleJournalNet(ctx, t, db, tenantID, companyID, "tip_payout:"+payoutID); got["2151"] != 3.75 || got["1000"] != -3.75 {
		t.Fatalf("payout journal = %v, want Dr 2151 3.75 / Cr 1000 3.75", got)
	}
	if len(drawer.calls) != 1 || drawer.calls[0].Type != "tip_payout" || drawer.calls[0].Amount != 3.75 || drawer.calls[0].SessionID != "sess-tips" {
		t.Fatalf("drawer movements = %+v, want one 3.75 tip_payout from sess-tips", drawer.calls)
	}
	rows, err := db.Query(ctx, `SELECT status, COALESCE(payout_id, '') FROM tip_entries WHERE employee_id = $1 ORDER BY tip_date`, employeeID)
	if err != nil {
		t.Fatal(err)
	}
	var got [][2]string
	for rows.Next() {
		var st, pid string
		if err := rows.Scan(&st, &pid); err != nil {
			t.Fatal(err)
		}
		got = append(got, [2]string{st, pid})
	}
	rows.Close()
	want := [][2]string{{"paid", payoutID}, {"voided", ""}, {"paid", payoutID}, {"unpaid", ""}}
	if len(got) != len(want) {
		t.Fatalf("entries = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("entries = %v, want %v", got, want)
		}
	}

	replay := decodeFunctionData(t, doFunctionPostIT(t, handler, "/payoutTips", req), "payoutTips replay")
	if replay["payout_id"] != payoutID || replay["idempotent"] != true || replay["count"] != float64(2) || replay["total"] != 3.75 {
		t.Fatalf("replay = %v", replay)
	}

	req["idempotency_key"] = uuid.NewString()
	if rec := doFunctionPostIT(t, handler, "/payoutTips", req); rec.Code == http.StatusOK {
		t.Fatalf("a second payout with nothing left to pay succeeded: %s", rec.Body.String())
	}

	// The generic API cannot void, restore or rewrite an entry behind its journal.
	entities := flowEntityHandler(tenantID, companyID, entityRepo)
	for id := range ids {
		for _, path := range []string{"/TipEntry/" + id + "/void", "/TipEntry/" + id + "/restore"} {
			if rec := doEntityPostIT(t, entities, path, map[string]any{"reason": "x"}); rec.Code < 400 {
				t.Fatalf("POST %s = %d, want refused", path, rec.Code)
			}
		}
	}
}
