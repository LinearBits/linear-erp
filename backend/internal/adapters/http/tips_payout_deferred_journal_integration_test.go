//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	tipsmodule "github.com/LinearBits/linear-erp/internal/modules/tips"
	tipsservice "github.com/LinearBits/linear-erp/internal/modules/tips/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/extensions"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestTipPayoutDefersItsJournalWhileFinanceIsOff: with finance unreachable a
// payout still pays the tips, without a payout journal, and commits one
// deferred journal request on the outbox. Finance's ledger posts it on
// delivery and reports it (finance.journal_request_posted) in the same
// transaction; tips links the journal to the paid entries on that report.
// Redelivering either event changes nothing.
func TestTipPayoutDefersItsJournalWhileFinanceIsOff(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	seedSaleJournalChart(ctx, t, db, tenantID, companyID, []saleJournalAccount{
		{"1000", "Cash on Hand", "asset", "cash"},
		{"2151", "Tips Payable", "liability", "tips_payable"},
	})
	testutil.SeedMinimalSaleFixtures(ctx, t, db, tenantID, companyID)
	employeeID := uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, first_name, last_name) VALUES ($1, $2, $3, 'Deferred', 'Cashier')`,
		employeeID, tenantID, companyID); err != nil {
		t.Fatalf("seed cashier: %v", err)
	}
	registerID, sessionID := seedCashierRegisterSession(ctx, t, db, tenantID, companyID, employeeID)
	for _, tip := range []struct {
		amount float64
		date   string
	}{{2.50, "2026-09-01"}, {1.25, "2026-09-10"}} {
		saleID := uuid.NewString()
		if _, err := db.Exec(ctx, `INSERT INTO sales (id, tenant_id, company_id, register_id, session_id, cashier_id, subtotal, total, status)
			VALUES ($1, $2, $3, $4, $5, $6, 20, 20, 'completed')`,
			saleID, tenantID, companyID, registerID, sessionID, employeeID); err != nil {
			t.Fatalf("seed tipped sale: %v", err)
		}
		if _, err := db.Exec(ctx, `INSERT INTO tip_entries (id, tenant_id, company_id, sale_id, cashier_session_id, employee_id, amount, currency, payment_method, tip_date, status)
			VALUES ($1, $2, $3, $4, $5, $6, $7, 'USD', 'cash', $8, 'unpaid')`,
			uuid.NewString(), tenantID, companyID, saleID, sessionID, employeeID, tip.amount, tip.date); err != nil {
			t.Fatalf("seed tip entry: %v", err)
		}
	}

	entityRepo := repository.NewPostgresEntityRepository(db)
	crudPort := crud.NewCRUDPort(entityRepo)
	txMgr := typedrepo.NewTxManager(db)
	pending := outbox.NewPostgresOutbox(db)
	// The registry has no finance.post: finance is not built or is off.
	tipsDeps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), TxMgr: txMgr, DB: db, Outbox: pending})
	drawer := &returnCashOps{}
	tipsDeps.Registry.Register(plugincaps.CapPOSSessionOps, drawer)
	handler := residualFunctionHandler(t, tenantID, companyID, "tips", entityRepo, func(reg *functions.Registry) {
		tipsservice.RegisterFunctions(reg, tipsservice.New(tipsDeps))
	})

	req := map[string]any{"employee_id": employeeID, "up_to": "2026-09-15", "method": "cash", "register_id": "reg-tips", "session_id": "sess-tips", "idempotency_key": uuid.NewString()}
	paid := decodeFunctionData(t, doFunctionPostIT(t, handler, "/payoutTips", req), "payoutTips")
	payoutID, _ := paid["payout_id"].(string)
	if paid["count"] != float64(2) || paid["total"] != 3.75 || payoutID == "" || paid["journal_pending"] != true || paid["journal_id"] != nil {
		t.Fatalf("payout = %v, want two tips paid with the journal pending", paid)
	}
	journalKey := "tip_payout:" + payoutID
	requestKey := "finance.journal_post_requested:" + companyID + ":" + journalKey
	reportKey := "finance.journal_request_posted:" + companyID + ":" + journalKey
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM event_outbox WHERE tenant_id = $1 AND dedup_key = ANY($2)`,
			tenantID, []string{requestKey, reportKey})
	})
	if got := tipJournalIDs(ctx, t, db, tenantID, companyID, payoutID); len(got) != 2 || got[0] != "" || got[1] != "" {
		t.Fatalf("paid entries' journals = %v, want two paid without one", got)
	}
	if got := saleJournalNet(ctx, t, db, tenantID, companyID, journalKey); len(got) != 0 {
		t.Fatalf("a journal posted without finance: %v", got)
	}
	// The cash still left the paying session's drawer.
	if len(drawer.calls) != 1 || drawer.calls[0].Type != "tip_payout" || drawer.calls[0].Amount != 3.75 {
		t.Fatalf("drawer movements = %+v, want one 3.75 tip_payout", drawer.calls)
	}
	request := outboxRowEvent(ctx, t, db, tenantID, requestKey)
	if request.Type != "finance.journal_post_requested" || request.CompanyID != companyID || request.EntityID != payoutID {
		t.Fatalf("deferred request = %+v", request)
	}

	// Finance's ledger as the finance module wires it, and tips' subscriber.
	finDeps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), TxMgr: txMgr, DB: db, Outbox: pending, EventBus: events.NewBus()})
	bus := events.NewBus()
	financeModuleFromProvider(t, finDeps).RegisterSubscribers(bus)
	tipsmodule.NewModule(tipsDeps).RegisterSubscribers(bus)

	deliverOutboxEvent(ctx, t, bus, request)
	if got := saleJournalNet(ctx, t, db, tenantID, companyID, journalKey); got["2151"] != 3.75 || got["1000"] != -3.75 {
		t.Fatalf("payout journal = %v, want Dr 2151 3.75 / Cr 1000 3.75", got)
	}
	journalID := postedJournalID(ctx, t, db, tenantID, companyID, journalKey)
	report := outboxRowEvent(ctx, t, db, tenantID, reportKey)
	if report.Type != financemodule.EventJournalRequestPosted || report.CompanyID != companyID ||
		report.Payload["dedupe_key"] != journalKey || report.Payload["source_type"] != "tip_payout" ||
		report.Payload["source_id"] != payoutID || report.Payload["journal_id"] != journalID {
		t.Fatalf("posted report = %+v, want %s → %s", report, journalKey, journalID)
	}
	if got := tipJournalIDs(ctx, t, db, tenantID, companyID, payoutID); got[0] != "" || got[1] != "" {
		t.Fatalf("entries linked before the report was delivered: %v", got)
	}

	deliverOutboxEvent(ctx, t, bus, report)
	if got := tipJournalIDs(ctx, t, db, tenantID, companyID, payoutID); len(got) != 2 || got[0] != journalID || got[1] != journalID {
		t.Fatalf("paid entries' journals = %v, want both %s", got, journalID)
	}
	linkedAt := tipUpdatedAt(ctx, t, db, tenantID, companyID, payoutID)

	// Redelivery: no second journal, no second report, no entry rewritten.
	deliverOutboxEvent(ctx, t, bus, request)
	deliverOutboxEvent(ctx, t, bus, report)
	if n := countRows(ctx, t, db, `SELECT count(*) FROM journals WHERE tenant_id = $1 AND company_id = $2 AND dedupe_key = $3`, tenantID, companyID, journalKey); n != 1 {
		t.Fatalf("journals under %s = %d, want 1", journalKey, n)
	}
	if n := countRows(ctx, t, db, `SELECT count(*) FROM event_outbox WHERE tenant_id = $1 AND dedup_key = $2`, tenantID, reportKey); n != 1 {
		t.Fatalf("posted reports = %d, want 1", n)
	}
	if got := tipUpdatedAt(ctx, t, db, tenantID, companyID, payoutID); !got.Equal(linkedAt) {
		t.Fatalf("a redelivery rewrote the entries (updated_at %s, was %s)", got, linkedAt)
	}

	// A retry of the payout now answers with the linked journal.
	replay := decodeFunctionData(t, doFunctionPostIT(t, handler, "/payoutTips", req), "payoutTips replay")
	if replay["idempotent"] != true || replay["journal_id"] != journalID || replay["journal_pending"] != nil {
		t.Fatalf("replay = %v, want the payout with journal %s", replay, journalID)
	}
}

// financeModuleFromProvider builds the finance module through its registered
// provider, so the ledger gets the pool, transactions and outbox the module
// gives it in production.
func financeModuleFromProvider(t *testing.T, deps pluginkit.ServiceDeps) *financemodule.FinanceModule {
	t.Helper()
	for _, np := range pluginkit.GetNamedRegisteredProviders() {
		if np.ID != "finance" {
			continue
		}
		mod, ok := np.Provider(deps, noModuleServices{}).(*financemodule.FinanceModule)
		if !ok {
			t.Fatalf("finance provider built %T", mod)
		}
		return mod
	}
	t.Fatal("finance module provider not registered")
	return nil
}

type noModuleServices struct{}

func (noModuleServices) RegisterExtension(string, any)             {}
func (noModuleServices) GetExtension(string) (any, bool)           { return nil, false }
func (noModuleServices) GetServiceRegistry() any                   { return nil }
func (noModuleServices) GetExtensionRegistry() extensions.Registry { return extensions.NewRegistry() }

// outboxRowEvent reads the one outbox row under dedupKey as the dispatcher
// hands it to subscribers.
func outboxRowEvent(ctx context.Context, t *testing.T, db *pgxpool.Pool, tenantID, dedupKey string) events.Event {
	t.Helper()
	var ev events.Event
	var typ string
	var raw []byte
	err := db.QueryRow(ctx, `SELECT event_type, tenant_id::text, COALESCE(company_id, ''), COALESCE(entity_id, ''), payload_json, schema_version, created_at
		FROM event_outbox WHERE tenant_id = $1 AND dedup_key = $2`, tenantID, dedupKey).
		Scan(&typ, &ev.TenantID, &ev.CompanyID, &ev.EntityID, &raw, &ev.Version, &ev.Timestamp)
	if err != nil {
		t.Fatalf("outbox row %s: %v", dedupKey, err)
	}
	ev.Type, ev.DedupKey = events.Type(typ), dedupKey
	if err := json.Unmarshal(raw, &ev.Payload); err != nil {
		t.Fatalf("outbox row %s payload: %v", dedupKey, err)
	}
	return ev
}

// deliverOutboxEvent publishes ev as the outbox poller does: the poller's
// role, pinned to the event's tenant and company. Every subscriber must take it.
func deliverOutboxEvent(ctx context.Context, t *testing.T, bus *events.Bus, ev events.Event) {
	t.Helper()
	base := tenant.BypassContext(ctx)
	dispatchCtx := tenant.WithScope(base, tenant.Scope{TenantID: ev.TenantID, CompanyID: ev.CompanyID, Role: tenant.FromContext(base).Role})
	if ok, _ := bus.PublishSkipping(dispatchCtx, ev, nil); !ok {
		t.Fatalf("delivery of %s %s failed", ev.Type, ev.DedupKey)
	}
}

func tipJournalIDs(ctx context.Context, t *testing.T, db *pgxpool.Pool, tenantID, companyID, payoutID string) []string {
	t.Helper()
	rows, err := db.Query(ctx, `SELECT COALESCE(payout_journal_id, '') FROM tip_entries
		WHERE tenant_id = $1 AND company_id = $2 AND payout_id = $3 AND status = 'paid' ORDER BY tip_date`, tenantID, companyID, payoutID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func tipUpdatedAt(ctx context.Context, t *testing.T, db *pgxpool.Pool, tenantID, companyID, payoutID string) time.Time {
	t.Helper()
	var at time.Time
	if err := db.QueryRow(ctx, `SELECT max(updated_at) FROM tip_entries WHERE tenant_id = $1 AND company_id = $2 AND payout_id = $3`,
		tenantID, companyID, payoutID).Scan(&at); err != nil {
		t.Fatal(err)
	}
	return at
}

func postedJournalID(ctx context.Context, t *testing.T, db *pgxpool.Pool, tenantID, companyID, key string) string {
	t.Helper()
	var id string
	if err := db.QueryRow(ctx, `SELECT id::text FROM journals WHERE tenant_id = $1 AND company_id = $2 AND dedupe_key = $3 AND status = 'posted'`,
		tenantID, companyID, key).Scan(&id); err != nil {
		t.Fatalf("posted journal %s: %v", key, err)
	}
	return id
}

func countRows(ctx context.Context, t *testing.T, db *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(ctx, query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
