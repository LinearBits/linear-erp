//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	posrepo "github.com/LinearBits/linear-erp/internal/modules/pos/repository"
	posservice "github.com/LinearBits/linear-erp/internal/modules/pos/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	txdb "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

const (
	posIntTenantID   = testutil.FlowTestTenantUUID2
	posIntCompanyID  = testutil.FlowTestCompanyID2
	posIntRegisterID = "e1000002-0002-4002-8002-000000000001"
	posIntCashierID  = "e1000002-0002-4002-8002-000000000002"
)

func openPOSIntegrationDB(t *testing.T) (*pgxpool.Pool, context.Context, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	return testutil.OpenIntegrationPool(t, ctx), ctx, cancel
}

func withPOSIntegrationScope(next http.Handler) http.Handler {
	return testutil.NewIntegrationScopeMiddleware(posIntTenantID, posIntCompanyID, posIntCashierID, "tenant_admin")(next)
}

func ensurePOSIntegrationFixtures(ctx context.Context, t *testing.T, db *pgxpool.Pool, registerID, cashierID string) {
	t.Helper()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, posIntTenantID, posIntCompanyID, "POS Integration Tenant", "POS Integration Company")
	if _, err := db.Exec(ctx, `
		INSERT INTO registers (id, tenant_id, company_id, name)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (id) DO UPDATE SET
			tenant_id = EXCLUDED.tenant_id,
			company_id = EXCLUDED.company_id,
			name = EXCLUDED.name`,
		registerID, posIntTenantID, posIntCompanyID, "POS Integration Register"); err != nil {
		t.Fatalf("insert register: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, first_name, last_name, full_name, email, employment_status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'active')
		ON CONFLICT (id) DO UPDATE SET tenant_id = EXCLUDED.tenant_id, company_id = EXCLUDED.company_id, full_name = EXCLUDED.full_name, email = EXCLUDED.email, employment_status = 'active'`,
		cashierID, posIntTenantID, posIntCompanyID, "POS", "Cashier", "POS Cashier", "pos.cashier."+cashierID+"@example.test"); err != nil {
		t.Fatalf("insert cashier employee: %v", err)
	}
}

func TestPOSSessionHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Run("session open close with DB", func(t *testing.T) {
		db, ctx, cancel := openPOSIntegrationDB(t)
		defer cancel()
		regID := "e1000002-0002-4002-8002-" + time.Now().Format("150405000000")
		cashID := "e1000002-0002-4002-8002-" + time.Now().Format("150405000001")
		ensurePOSIntegrationFixtures(ctx, t, db, regID, cashID)

		entityRepo := repository.NewPostgresEntityRepository(db)
		reg := functions.NewRegistry()
		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: reg,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		txMgr := typedrepo.NewTxManager(db)
		posDeps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{
			Config: testutil.Config(),
			DB:     db,
			TxMgr:  txMgr,
		})
		// The close journals its counted variance.
		financeSvc := financeservice.NewService(
			httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: events.NewBus(), TxMgr: txMgr}),
			finrepo.NewRepository(db),
		)
		// A provisioned company has the standard chart (company.provisioned).
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: posIntTenantID, CompanyID: posIntCompanyID})
		if _, err := financeSvc.LoadStandardChart(scoped, posIntTenantID, posIntCompanyID); err != nil {
			t.Fatalf("load standard chart: %v", err)
		}
		posDeps.Registry.Register(plugincaps.CapFinancePost, financemodule.NewFinancePostPort(financeSvc, crud.NewCRUDPort(entityRepo)))
		// The company loads the standard chart, which maps the posting profile
		// (drawer cash, cash in safe, cash over/short) the close journals to.
		adminCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: posIntTenantID, CompanyID: posIntCompanyID, UserID: cashID, Role: "tenant_admin"})
		if _, err := financeSvc.SeedChartOfAccounts(adminCtx, financetypes.SeedChartOfAccountsRequest{}); err != nil {
			t.Fatalf("load the standard chart: %v", err)
		}
		posSvc := posservice.NewService(posDeps, posrepo.NewRepository(db))
		posservice.RegisterFunctions(reg, posSvc, posDeps)
		handler := testutil.NewIntegrationScopeMiddleware(posIntTenantID, posIntCompanyID, cashID, "tenant_admin")(fh.Routes())

		openPayload := map[string]any{
			"register_id":     regID,
			"cashier_id":      cashID,
			"opening_balance": 100,
		}
		body, _ := json.Marshal(openPayload)
		req := httptest.NewRequest(http.MethodPost, "/openPosSession", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for session open, got %d body=%s", rec.Code, rec.Body.String())
		}

		var openData map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &openData); err != nil {
			t.Fatalf("decode open response: %v", err)
		}
		data, ok := openData["data"].(map[string]any)
		if !ok || data == nil {
			t.Fatalf("expected data object in open response, got %v", openData)
		}
		session, ok := data["session"].(map[string]any)
		if !ok || session == nil {
			t.Fatalf("expected session in open response data, got %v", data)
		}
		if session["status"] != "open" {
			t.Fatalf("expected status open, got %v", session["status"])
		}
		sessionID, _ := session["id"].(string)

		// Blind close: the 100 float must be counted before the drawer closes.
		uncounted, _ := json.Marshal(map[string]any{"action": "close_session", "session_id": sessionID})
		req = httptest.NewRequest(http.MethodPost, "/sessionOperations", bytes.NewReader(uncounted))
		req.Header.Set("Content-Type", "application/json")
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assertFlowHTTPFailure(t, rec, "sessionOperations close without a counted closing_balance")

		closePayload := map[string]any{
			"action":         "close_session",
			"session_id":     sessionID,
			"session_update": map[string]any{"closing_balance": 95, "notes": "Gave too much change", "total_cash": 1000, "closed_by": "spoofed"},
		}
		body, _ = json.Marshal(closePayload)
		req = httptest.NewRequest(http.MethodPost, "/sessionOperations", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec = httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for session close, got %d body=%s", rec.Code, rec.Body.String())
		}

		var closeData map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &closeData); err != nil {
			t.Fatalf("decode close response: %v", err)
		}
		closeOuter, ok := closeData["data"].(map[string]any)
		if !ok || closeOuter == nil {
			t.Fatalf("expected data object in close response, got %v", closeData)
		}
		closedSession, ok := closeOuter["session"].(map[string]any)
		if !ok || closedSession == nil {
			t.Fatalf("expected session in close response data, got %v", closeOuter)
		}
		if closedSession["status"] != "closed" {
			t.Fatalf("expected status closed, got %v", closedSession["status"])
		}
		assertPOSSessionClosedInDB(ctx, t, db, sessionID, regID, cashID)
	})

	t.Run("close rejects session that was never opened", func(t *testing.T) {
		db, ctx, cancel := openPOSIntegrationDB(t)
		defer cancel()
		ensurePOSIntegrationFixtures(ctx, t, db, posIntRegisterID, posIntCashierID)

		entityRepo := repository.NewPostgresEntityRepository(db)
		reg := functions.NewRegistry()
		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: reg,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		txMgr := typedrepo.NewTxManager(db)
		posDeps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{
			Config: testutil.Config(),
			DB:     db,
			TxMgr:  txMgr,
		})
		posSvc := posservice.NewService(posDeps, posrepo.NewRepository(db))
		posservice.RegisterFunctions(reg, posSvc, posDeps)
		handler := withPOSIntegrationScope(fh.Routes())

		closePayload := map[string]any{
			"action":     "close_session",
			"session_id": "e1000002-0002-4002-8002-000000009999",
		}
		body, _ := json.Marshal(closePayload)
		req := httptest.NewRequest(http.MethodPost, "/sessionOperations", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)
		assertFlowHTTPFailure(t, rec, "sessionOperations close never-opened session")
	})

	t.Run("open rejects unknown register", func(t *testing.T) {
		db, ctx, cancel := openPOSIntegrationDB(t)
		defer cancel()
		ensurePOSIntegrationFixtures(ctx, t, db, posIntRegisterID, posIntCashierID)

		entityRepo := repository.NewPostgresEntityRepository(db)
		reg := functions.NewRegistry()
		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: reg,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		txMgr := typedrepo.NewTxManager(db)
		posDeps := httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{
			Config: testutil.Config(),
			DB:     db,
			TxMgr:  txMgr,
		})
		posSvc := posservice.NewService(posDeps, posrepo.NewRepository(db))
		posservice.RegisterFunctions(reg, posSvc, posDeps)
		handler := withPOSIntegrationScope(fh.Routes())

		openPayload := map[string]any{
			"register_id":     "e1000002-0002-4002-8002-000000009999",
			"cashier_id":      posIntCashierID,
			"opening_balance": 100,
		}
		body, _ := json.Marshal(openPayload)
		req := httptest.NewRequest(http.MethodPost, "/openPosSession", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)
		assertFlowHTTPFailure(t, rec, "openPosSession unknown register")
	})

	t.Run("getPosInitData returns products and registers", func(t *testing.T) {
		db, ctx, cancel := openPOSIntegrationDB(t)
		defer cancel()
		ensurePOSIntegrationFixtures(ctx, t, db, posIntRegisterID, posIntCashierID)

		entityRepo := repository.NewPostgresEntityRepository(db)
		txMgr := typedrepo.NewTxManager(db)
		crudPort := crud.NewCRUDPort(entityRepo)
		posDeps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{
			Config: testutil.Config(),
			TxMgr:  txMgr,
		})
		posSvc := posservice.NewService(posDeps, posrepo.NewRepository(db))
		reg := functions.NewRegistry()
		posservice.RegisterFunctions(reg, posSvc, posDeps)
		fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo:     entityRepo,
			Registry: reg,
			Authz:    permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatalf("new function handler: %v", err)
		}
		handler := withPOSIntegrationScope(fh.Routes())

		payload := map[string]any{
			"tenant_id":  posIntTenantID,
			"company_id": posIntCompanyID,
		}
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/getPosInitData", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for getPosInitData, got %d body=%s", rec.Code, rec.Body.String())
		}

		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if resp["data"] == nil {
			t.Fatalf("expected data in response, got keys %v", keysOf(resp))
		}
	})
}

// assertPOSSessionClosedInDB checks the persisted effects of one close: server
// figures on the session, the register closed at the counted balance, the
// variance movement, exactly one EOD snapshot, and that the closed session's
// totals can no longer be moved by a sale or a void.
func assertPOSSessionClosedInDB(ctx context.Context, t *testing.T, db *pgxpool.Pool, sessionID, registerID, cashierID string) {
	t.Helper()
	var expected, variance, closing, totalCash float64
	var closedBy string
	if err := db.QueryRow(ctx, `SELECT COALESCE(expected_balance,0), COALESCE(variance,0), COALESCE(closing_balance,0),
			COALESCE(total_cash,0), COALESCE(closed_by,'')
		FROM cashier_sessions WHERE id = $1`, sessionID).Scan(&expected, &variance, &closing, &totalCash, &closedBy); err != nil {
		t.Fatalf("read session: %v", err)
	}
	if expected != 100 || closing != 95 || variance != -5 || totalCash != 0 || closedBy != cashierID {
		t.Fatalf("session expected=%v closing=%v variance=%v total_cash=%v closed_by=%q", expected, closing, variance, totalCash, closedBy)
	}
	var regStatus string
	var regBalance float64
	if err := db.QueryRow(ctx, `SELECT COALESCE(status,''), COALESCE(current_balance,0) FROM registers WHERE id = $1`, registerID).
		Scan(&regStatus, &regBalance); err != nil {
		t.Fatalf("read register: %v", err)
	}
	if regStatus != "closed" || regBalance != 95 {
		t.Fatalf("register status=%q balance=%v", regStatus, regBalance)
	}
	var movements, snapshots int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM cash_movements WHERE session_id = $1 AND reference_type = 'session_variance'
		AND movement_type = 'shortage' AND amount = 5`, sessionID).Scan(&movements); err != nil {
		t.Fatalf("count movements: %v", err)
	}
	if err := db.QueryRow(ctx, `SELECT count(*) FROM end_of_day_snapshots WHERE session_id = $1 AND deleted_at IS NULL`, sessionID).Scan(&snapshots); err != nil {
		t.Fatalf("count snapshots: %v", err)
	}
	if movements != 1 || snapshots != 1 {
		t.Fatalf("variance movements=%d snapshots=%d, want 1/1", movements, snapshots)
	}
	// The 5.00 shortage is journaled: Dr cash over/short, Cr drawer cash.
	varianceJournal := saleJournalNet(ctx, t, db, posIntTenantID, posIntCompanyID, "session_variance:"+sessionID)
	if len(varianceJournal) != 2 || varianceJournal["6710"] != 5 {
		t.Fatalf("variance journal = %v, want Dr 6710 (cash over/short) 5 / Cr drawer cash 5", varianceJournal)
	}

	repo := posrepo.NewRepository(db)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: posIntTenantID, CompanyID: posIntCompanyID})
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatalf("begin closed-session check: %v", err)
	}
	defer tx.Rollback(ctx)
	txCtx := txdb.ContextWithTx(scoped, tx)
	if err := repo.IncrementSessionTotals(txCtx, posIntTenantID, posIntCompanyID, sessionID, 10, 1, 10, 0, 0); !apperr.IsConflict(err) {
		t.Fatalf("sale on closed session: err=%v, want conflict", err)
	}
	if err := repo.AdjustSessionTotalsForVoid(txCtx, posIntTenantID, posIntCompanyID, sessionID, 10, -10, 0, 0); !apperr.IsConflict(err) {
		t.Fatalf("void on closed session: err=%v, want conflict", err)
	}
	if err := db.QueryRow(ctx, `SELECT COALESCE(total_cash,0) FROM cashier_sessions WHERE id = $1`, sessionID).Scan(&totalCash); err != nil || totalCash != 0 {
		t.Fatalf("closed session totals moved: total_cash=%v err=%v", totalCash, err)
	}
}

// Voiding a cash sale after a large drop must leave the register book
// balance negative. GREATEST(..., 0) used to clamp it and invent a close overage.
func TestPOSVoidAfterDropLeavesNegativeRegisterBalance(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openPOSIntegrationDB(t)
	defer cancel()
	regID := "e1000002-0002-4002-8002-" + time.Now().Format("150405000010")
	cashID := "e1000002-0002-4002-8002-" + time.Now().Format("150405000011")
	sessID := "e1000002-0002-4002-8002-" + time.Now().Format("150405000012")
	ensurePOSIntegrationFixtures(ctx, t, db, regID, cashID)
	if _, err := db.Exec(ctx, `UPDATE registers SET current_balance = 100, status = 'open' WHERE id = $1`, regID); err != nil {
		t.Fatalf("set register balance: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO cashier_sessions (id, tenant_id, company_id, register_id, cashier_id, status, opening_balance)
		VALUES ($1, $2, $3, $4, $5, 'open', 100)`,
		sessID, posIntTenantID, posIntCompanyID, regID, cashID); err != nil {
		t.Fatalf("insert session: %v", err)
	}
	repo := posrepo.NewRepository(db)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: posIntTenantID, CompanyID: posIntCompanyID})
	if err := typedrepo.NewTxManager(db).WithTx(scoped, func(txCtx context.Context, _ txdb.Tx) error {
		if err := repo.IncrementSessionTotals(txCtx, posIntTenantID, posIntCompanyID, sessID, 50, 1, 50, 0, 0); err != nil {
			return err
		}
		if err := repo.IncrementRegisterBalance(txCtx, posIntTenantID, posIntCompanyID, regID, -140); err != nil {
			return err
		}
		return repo.AdjustSessionTotalsForVoid(txCtx, posIntTenantID, posIntCompanyID, sessID, 50, -50, 0, 0)
	}); err != nil {
		t.Fatalf("cash sale, drop, and void: %v", err)
	}
	var balance, sessionCash float64
	if err := db.QueryRow(ctx, `SELECT COALESCE(current_balance,0) FROM registers WHERE id = $1`, regID).Scan(&balance); err != nil {
		t.Fatalf("read register: %v", err)
	}
	if err := db.QueryRow(ctx, `SELECT COALESCE(total_cash,0) FROM cashier_sessions WHERE id = $1`, sessID).Scan(&sessionCash); err != nil {
		t.Fatalf("read session: %v", err)
	}
	if balance != -40 || sessionCash != 0 {
		t.Fatalf("register=%v session_cash=%v, want -40 / 0", balance, sessionCash)
	}
}
