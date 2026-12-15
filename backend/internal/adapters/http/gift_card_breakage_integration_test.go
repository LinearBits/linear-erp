//go:build integration

package http_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	giftcardsrepo "github.com/LinearBits/linear-erp/internal/modules/giftcards/repository"
	giftcardsservice "github.com/LinearBits/linear-erp/internal/modules/giftcards/service"
	giftcardstypes "github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type breakageCard struct {
	id, number string
	balance    float64
	status     string
	expiry     *time.Time
}

func seedBreakageCard(ctx context.Context, t *testing.T, db *pgxpool.Pool, tenantID, companyID string, c *breakageCard) {
	t.Helper()
	c.id = uuid.NewString()
	c.number = "IT-BRK-" + strings.ToUpper(c.id[:8])
	if _, err := db.Exec(ctx, `
		INSERT INTO gift_cards (id, tenant_id, company_id, card_number, balance, initial_balance, currency, status, issued_date, expiry_date)
		VALUES ($1, $2, $3, $4, $5, $5, 'USD', $6, '2020-01-01T00:00:00Z', $7)`,
		c.id, tenantID, companyID, c.number, c.balance, c.status, c.expiry); err != nil {
		t.Fatalf("seed card %s: %v", c.number, err)
	}
}

func cardState(ctx context.Context, t *testing.T, db *pgxpool.Pool, id string) (float64, string) {
	t.Helper()
	var balance float64
	var status string
	if err := db.QueryRow(ctx, `SELECT balance::float8, status FROM gift_cards WHERE id = $1`, id).Scan(&balance, &status); err != nil {
		t.Fatalf("read card %s: %v", id, err)
	}
	return balance, status
}

func cardEntry(ctx context.Context, t *testing.T, db *pgxpool.Pool, cardID, kind string) (id, ref string, amount, after float64, n int) {
	t.Helper()
	rows, err := db.Query(ctx, `
		SELECT id, COALESCE(reference_id, ''), amount::float8, balance_after::float8 FROM gift_card_transactions
		WHERE gift_card_id = $1 AND transaction_type = $2 AND deleted_at IS NULL ORDER BY created_at`, cardID, kind)
	if err != nil {
		t.Fatalf("read %s entries: %v", kind, err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := rows.Scan(&id, &ref, &amount, &after); err != nil {
			t.Fatal(err)
		}
		n++
	}
	return id, ref, amount, after, n
}

// TestGiftCardBreakageIntegration: the value left on cards past their expiry
// is taken to gift card breakage income through finance's posting path (a
// balanced journal per card, dated the company's day), the cards are emptied
// with a BREAKAGE entry, a second run posts nothing, extending a card's
// expiry through the entity update reverses it in the same transaction, and
// a new card takes the company's validity.
func TestGiftCardBreakageIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	testutil.SeedAccounts(ctx, t, db, tenantID, companyID, []testutil.Account{
		{Code: "2350", Name: "Gift Card Liability", Type: "liability", Subtype: "gift_card_liability"},
		{Code: "4950", Name: "Gift Card Breakage", Type: "revenue", Subtype: "gift_card_breakage"},
		{Code: "6360", Name: "Customer Goodwill Expense", Type: "expense", Subtype: "customer_goodwill_expense"},
	})
	settingID := uuid.NewString()
	if _, err := db.Exec(ctx, `DELETE FROM system_settings WHERE tenant_id = $1 AND company_id = $2 AND category = 'sales' AND setting_key = 'gift_card_validity_months'`, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO system_settings (id, tenant_id, company_id, category, setting_key, setting_value)
		VALUES ($1, $2, $3, 'sales', 'gift_card_validity_months', '12'::jsonb)`, settingID, tenantID, companyID); err != nil {
		t.Fatalf("seed validity: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(context.Background(), `DELETE FROM system_settings WHERE id = $1`, settingID) })

	past := time.Date(2020, 6, 30, 0, 0, 0, 0, time.UTC)
	future := time.Now().UTC().AddDate(1, 0, 0)
	lapsed := &breakageCard{balance: 10, status: "ACTIVE", expiry: &past}
	marked := &breakageCard{balance: 25, status: "EXPIRED", expiry: &past}
	live := &breakageCard{balance: 40, status: "ACTIVE", expiry: &future}
	for _, c := range []*breakageCard{lapsed, marked, live} {
		seedBreakageCard(ctx, t, db, tenantID, companyID, c)
	}

	entityRepo := repository.NewPostgresEntityRepository(db)
	txMgr := typedrepo.NewTxManager(db)
	eventBus := events.NewBus()
	crudPort := crud.NewCRUDPort(entityRepo)
	financeSvc := financeservice.NewService(
		httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr}),
		finrepo.NewRepository(db),
	)
	deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{
		Config: testutil.Config(), EventBus: eventBus, TxMgr: txMgr, DB: db, Audit: crud.NewRepoAuditWriter(entityRepo),
	})
	registerIntegrationFinancePosting(deps.Registry, financeSvc, crudPort, db, txMgr)
	svc := giftcardsservice.NewService(deps, giftcardsrepo.NewRepository(db))
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-manager"})

	var timezone string
	if err := db.QueryRow(ctx, `SELECT COALESCE(timezone, '') FROM companies WHERE id = $1`, companyID).Scan(&timezone); err != nil {
		t.Fatal(err)
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil || timezone == "" {
		loc = time.UTC
	}
	today := time.Now().In(loc).Format(time.DateOnly)

	res, err := svc.RecognizeBreakage(scoped, tenantID)
	if err != nil {
		t.Fatalf("RecognizeBreakage: %v", err)
	}
	if res.Cards < 2 || res.Amount < 35 || len(res.Failed) != 0 {
		t.Fatalf("result = %+v", res)
	}
	breakageIDs := map[string]string{}
	for _, c := range []*breakageCard{lapsed, marked} {
		if balance, status := cardState(ctx, t, db, c.id); balance != 0 || status != "EXPIRED" {
			t.Fatalf("%s = %v %s, want 0 EXPIRED", c.number, balance, status)
		}
		id, ref, amount, after, n := cardEntry(ctx, t, db, c.id, giftcardstypes.LedgerBreakage)
		if n != 1 || amount != -c.balance || after != 0 || ref != id {
			t.Fatalf("%s breakage entry: n=%d amount=%v after=%v ref=%s id=%s", c.number, n, amount, after, ref, id)
		}
		breakageIDs[c.id] = id
		net := saleJournalNet(ctx, t, db, tenantID, companyID, "giftcard-breakage:"+id)
		if net["2350"] != c.balance || net["4950"] != -c.balance || len(net) != 2 {
			t.Fatalf("%s breakage journal = %v, want Dr 2350 / Cr 4950 %v", c.number, net, c.balance)
		}
		var day string
		if err := db.QueryRow(ctx, `SELECT journal_date::text FROM journals WHERE tenant_id = $1 AND company_id = $2 AND dedupe_key = $3`,
			tenantID, companyID, "giftcard-breakage:"+id).Scan(&day); err != nil || day != today {
			t.Fatalf("%s journal date = %s (%v), want %s", c.number, day, err, today)
		}
	}
	if balance, status := cardState(ctx, t, db, live.id); balance != 40 || status != "ACTIVE" {
		t.Fatalf("a card in date changed: %v %s", balance, status)
	}

	// A second run finds nothing left on these cards and posts nothing more.
	if _, err := svc.RecognizeBreakage(scoped, tenantID); err != nil {
		t.Fatalf("second run: %v", err)
	}
	for _, c := range []*breakageCard{lapsed, marked} {
		if _, _, _, _, n := cardEntry(ctx, t, db, c.id, giftcardstypes.LedgerBreakage); n != 1 {
			t.Fatalf("%s has %d breakage entries after a second run", c.number, n)
		}
		var journals int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM journals WHERE tenant_id = $1 AND reference_id = $2 AND journal_type = 'gift_card_breakage'`,
			tenantID, c.id).Scan(&journals); err != nil || journals != 1 {
			t.Fatalf("%s breakage journals = %d (%v)", c.number, journals, err)
		}
	}
	summary, err := svc.OutstandingSummary(scoped, tenantID)
	if err != nil || summary.RecognizedValue < 35 || summary.RecognizedCards < 2 {
		t.Fatalf("summary = %+v (%v)", summary, err)
	}

	// Extending the expiry through the cards page's save restores the value.
	updater, ok := svc.(interface {
		Update(ctx context.Context, id string, input map[string]any) (map[string]any, error)
	})
	if !ok {
		t.Fatal("the gift card service has no entity update")
	}
	if _, err := updater.Update(scoped, marked.id, map[string]any{"expiry_date": future.Format(time.DateOnly)}); err != nil {
		t.Fatalf("extend expiry: %v", err)
	}
	if balance, status := cardState(ctx, t, db, marked.id); balance != 25 || status != "ACTIVE" {
		t.Fatalf("extended card = %v %s, want 25 ACTIVE", balance, status)
	}
	_, ref, amount, after, n := cardEntry(ctx, t, db, marked.id, giftcardstypes.LedgerBreakageReversal)
	if n != 1 || amount != 25 || after != 25 || ref != breakageIDs[marked.id] {
		t.Fatalf("reversal entry: n=%d amount=%v after=%v ref=%s", n, amount, after, ref)
	}
	net := saleJournalNet(ctx, t, db, tenantID, companyID, "giftcard-breakage-reversal:"+breakageIDs[marked.id])
	if net["4950"] != 25 || net["2350"] != -25 || len(net) != 2 {
		t.Fatalf("reversal journal = %v, want Dr 4950 / Cr 2350 25", net)
	}
	after2, err := svc.OutstandingSummary(scoped, tenantID)
	if err != nil || after2.RecognizedValue != summary.RecognizedValue-25 || after2.RecognizedCards != summary.RecognizedCards-1 {
		t.Fatalf("summary after reversal = %+v (%v), before %+v", after2, err, summary)
	}

	// A new card takes the company's validity: twelve months from today.
	issued, err := svc.IssueCard(scoped, tenantID, giftcardstypes.ManualIssueRequest{
		Amount: 5, IdempotencyKey: "it-breakage-" + uuid.NewString(),
		Funding: giftcardstypes.Funding{Mode: "goodwill", Reason: "integration"},
	})
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	now := time.Now().In(loc)
	first := time.Date(now.Year(), now.Month()+12, 1, 0, 0, 0, 0, loc)
	day := now.Day()
	if last := first.AddDate(0, 1, -1).Day(); day > last {
		day = last
	}
	want := time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, loc).Format(time.DateOnly)
	if issued.Card.ExpiresAt == nil || issued.Card.ExpiresAt.In(loc).Format(time.DateOnly) != want {
		t.Fatalf("issued card expiry = %v, want the end of %s", issued.Card.ExpiresAt, want)
	}
	var stored time.Time
	if err := db.QueryRow(ctx, `SELECT expiry_date FROM gift_cards WHERE id = $1`, issued.Card.ID).Scan(&stored); err != nil ||
		stored.In(loc).Format(time.DateOnly) != want {
		t.Fatalf("stored expiry = %v (%v), want %s", stored, err, want)
	}
}
