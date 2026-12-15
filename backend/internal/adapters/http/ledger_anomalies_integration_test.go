//go:build integration

package http_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	reportsservice "github.com/LinearBits/linear-erp/internal/modules/reports/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestLedgerAnomalies reviews journals stored the way finance stores them: a
// header in journals and one ledger line per side in transaction_ledgers.
func TestLedgerAnomalies(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID, companyID := uuid.NewString(), uuid.NewString()
	otherTenant, otherCompany := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Review Tenant", "Review Co")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, otherTenant, otherCompany, "Other Tenant", "Other Co")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"transaction_ledgers", "journals", "chart_of_accounts"} {
			_, _ = db.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = ANY($1)`, []string{tenantID, otherTenant})
		}
		for _, company := range []string{companyID, otherCompany} {
			_, _ = db.Exec(bg, `DELETE FROM companies WHERE id = $1`, company)
		}
		_, _ = db.Exec(bg, `DELETE FROM tenants WHERE id = ANY($1)`, []string{tenantID, otherTenant})
	})
	noon := time.Now().UTC().Truncate(24 * time.Hour).Add(12 * time.Hour)
	ago := func(days int) time.Time { return noon.AddDate(0, 0, -days) }

	account := func(tenantOf, company, code, name, kind string) string {
		t.Helper()
		id := uuid.NewString()
		if _, err := db.Exec(ctx, `INSERT INTO chart_of_accounts (id, tenant_id, company_id, account_code, account_name, account_type, is_active)
			VALUES ($1, $2, $3, $4, $5, $6, true)`, id, tenantOf, company, code, name, kind); err != nil {
			t.Fatalf("account %s: %v", code, err)
		}
		return id
	}
	// A posted journal and its two ledger lines, written together: the
	// database checks a posted journal balances when the transaction commits.
	post := func(tenantOf, company, status, kind string, manual bool, dated, entered time.Time, debit, credit string, amount float64) string {
		t.Helper()
		id := uuid.NewString()
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, `INSERT INTO journals (id, tenant_id, company_id, journal_number, status, journal_type, description,
				journal_date, posted_at, created_at, is_auto_generated, total_debit, total_credit)
			VALUES ($1, $2, $3, 'JV-' || left($1, 8), $4, $5, 'Review test', $6::date, $7, $7, $8, $9::numeric, $9::numeric)`,
			id, tenantOf, company, status, kind, dated, entered, !manual, amount); err != nil {
			t.Fatalf("journal: %v", err)
		}
		for side, acct := range []string{debit, credit} {
			var dr, cr float64
			if side == 0 {
				dr = amount
			} else {
				cr = amount
			}
			if _, err := tx.Exec(ctx, `INSERT INTO transaction_ledgers (id, tenant_id, company_id, journal_id, account_id, debit, credit, raw_payload, transaction_date)
				VALUES ($1, $2, $3, $4, $5, $6::numeric, $7::numeric, '{}', $8::date)`,
				uuid.NewString(), tenantOf, company, id, acct, dr, cr, dated); err != nil {
				t.Fatalf("ledger line: %v", err)
			}
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("commit journal: %v", err)
		}
		return id
	}

	office := account(tenantID, companyID, "6100", "Office costs", "expense")
	bank := account(tenantID, companyID, "1010", "Bank", "asset")
	revenue := account(tenantID, companyID, "4000", "Sales", "revenue")
	// A year of history before the window: office costs around 300, paid from
	// a bank account that also takes in sales of thousands.
	for month := range 12 {
		day := ago(100 + 30*month)
		post(tenantID, companyID, "posted", "general", false, day, day, office, bank, 280+5*float64(month))
		post(tenantID, companyID, "posted", "general", false, day, day, bank, revenue, 6000+700*float64(month))
	}
	// In the window: an ordinary month, then an office cost forty times the usual.
	post(tenantID, companyID, "posted", "general", false, ago(40), ago(40), office, bank, 310)
	huge := post(tenantID, companyID, "posted", "general", true, ago(20), ago(20), office, bank, 12400)
	// The same hand-entered journal twice in a day.
	first := post(tenantID, companyID, "posted", "general", true, ago(10), ago(10), office, bank, 295)
	second := post(tenantID, companyID, "posted", "general", true, ago(10), ago(10), office, bank, 295)
	// A third copy was noticed and reversed: it and its reversal net to nothing.
	post(tenantID, companyID, "reversed", "general", true, ago(10), ago(10), office, bank, 295)
	post(tenantID, companyID, "posted", "reversal", true, ago(10), ago(9), bank, office, 295)
	// Dated two months before it was entered.
	back := post(tenantID, companyID, "posted", "general", true, ago(70), ago(5), office, bank, 305)
	// A draft is not in the ledger.
	if _, err := db.Exec(ctx, `INSERT INTO journals (id, tenant_id, company_id, status, journal_date) VALUES ($1, $2, $3, 'draft', $4::date)`,
		uuid.NewString(), tenantID, companyID, ago(3)); err != nil {
		t.Fatalf("draft: %v", err)
	}
	// A payment keyed twice, one of them voided: voiding posts a reversal and
	// leaves the first journal as posted. Neither is put forward.
	receivable := account(tenantID, companyID, "1200", "Receivables", "asset")
	paid := post(tenantID, companyID, "posted", "general", true, ago(12), ago(12), bank, receivable, 640)
	kept := post(tenantID, companyID, "posted", "general", true, ago(12), ago(12), bank, receivable, 640)
	undo := post(tenantID, companyID, "posted", "reversal", false, ago(11), ago(11), receivable, bank, 640)
	if _, err := db.Exec(ctx, `UPDATE journals SET reference_type = 'payment', reference_id = CASE id WHEN $1 THEN 'pay-1' WHEN $2 THEN 'pay-2' ELSE 'pay-1' END
		WHERE id = ANY($3)`, paid, kept, []string{paid, kept, undo}); err != nil {
		t.Fatalf("payment references: %v", err)
	}
	// Another workspace's ledger.
	theirOffice := account(otherTenant, otherCompany, "6100", "Office costs", "expense")
	theirBank := account(otherTenant, otherCompany, "1010", "Bank", "asset")
	for range 2 {
		post(otherTenant, otherCompany, "posted", "general", true, ago(8), ago(8), theirOffice, theirBank, 777)
	}

	crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, permissiveIntegrationAuthPort{})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Config: testutil.Config(), Registry: reg, DB: db, EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db)})
	registerIntegrationCorePorts(deps)
	reports := reportsservice.NewService(deps)
	actx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-controller", Role: "tenant_admin"})

	got, err := reports.GetLedgerAnomalies(actx, reportsservice.LedgerReviewRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Days != 90 || got.Incomplete || got.Truncated || got.Benford != nil {
		t.Fatalf("review = %+v", got)
	}
	// Ten posted journals dated in the window, eight entered by hand. The
	// voided payment and its twin are not among the four put forward.
	if got.Summary.Journals != 10 || got.Summary.Manual != 8 || got.Summary.Flagged != 4 {
		t.Fatalf("summary = %+v, want 10 journals, 8 by hand, 4 flagged", got.Summary)
	}
	for _, id := range []string{paid, kept, undo} {
		for _, flag := range got.Flags {
			if flag.JournalID == id {
				t.Errorf("a payment that was voided, or its twin, is put forward: %+v", flag)
			}
		}
	}
	byID := map[string]reportsservice.LedgerFlag{}
	for _, flag := range got.Flags {
		byID[flag.JournalID] = flag
	}
	describe := func(flag reportsservice.LedgerFlag) string {
		out := ""
		for _, reason := range flag.Reasons {
			out += fmt.Sprintf("%s/%s ", reason.Kind, reason.Severity)
		}
		return out
	}
	if flag, ok := byID[huge]; !ok || len(flag.Reasons) != 1 || flag.Reasons[0].Kind != reportsservice.AnomalyAmount ||
		flag.Reasons[0].Severity != reportsservice.SeverityHigh || flag.Reasons[0].AccountName != "6100 Office costs" ||
		flag.Reasons[0].Amount != 12400 || flag.Amount != 12400 || !flag.Manual {
		t.Errorf("the 12,400 office cost = %+v (%s)", flag, describe(flag))
	}
	for id, twin := range map[string]string{first: second, second: first} {
		flag, ok := byID[id]
		if !ok || len(flag.Reasons) != 1 || flag.Reasons[0].Kind != reportsservice.AnomalyDuplicate ||
			flag.Reasons[0].Severity != reportsservice.SeverityHigh || flag.Reasons[0].TwinID != twin {
			t.Errorf("duplicate %s = %+v (%s), want it paired with %s", id, flag, describe(flag), twin)
		}
	}
	if flag, ok := byID[back]; !ok || len(flag.Reasons) != 1 || flag.Reasons[0].Kind != reportsservice.AnomalyBackdated ||
		flag.Reasons[0].Detail != "Entered 65 days after the day it is dated." {
		t.Errorf("the backdated journal = %+v (%s)", flag, describe(flag))
	}
	// The gravest first.
	if len(got.Flags) != 4 || got.Flags[0].JournalID != huge || got.Flags[3].JournalID != back {
		t.Errorf("order = %v", describeAll(got.Flags))
	}

	one, err := reports.GetLedgerAnomalies(actx, reportsservice.LedgerReviewRequest{Days: 30, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	// The journal dated seventy days back was entered five days ago: thirty
	// days still find it, by the day it was entered.
	if !one.Truncated || len(one.Flags) != 1 || one.Summary.Flagged != 4 {
		t.Fatalf("30 days, one flag = %+v", one)
	}
	for _, days := range []int{29, 366} {
		if _, err := reports.GetLedgerAnomalies(actx, reportsservice.LedgerReviewRequest{Days: days}); err == nil {
			t.Errorf("days %d was accepted", days)
		}
	}
	other := tenant.WithScope(ctx, tenant.Scope{TenantID: otherTenant, CompanyID: otherCompany, UserID: "it-other", Role: "tenant_admin"})
	theirs, err := reports.GetLedgerAnomalies(other, reportsservice.LedgerReviewRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if theirs.Summary.Journals != 2 || len(theirs.Flags) != 2 {
		t.Fatalf("the other workspace sees %+v", theirs.Summary)
	}
}

func describeAll(flags []reportsservice.LedgerFlag) []string {
	out := make([]string, len(flags))
	for i, flag := range flags {
		out[i] = fmt.Sprintf("%s score %d amount %v", flag.Severity, flag.Score, flag.Amount)
	}
	return out
}
