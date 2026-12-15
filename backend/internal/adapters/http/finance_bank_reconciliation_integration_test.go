//go:build integration

package http_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A statement imported into a bank account is matched to the posted ledger
// lines on it: the same statement imported again adds nothing, suggestions
// pair equal amounts, and a match must be the same account and amount, once.
func TestBankReconciliationFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)

	// A fresh bank account per run: posted ledger lines are final.
	run := uuid.NewString()[:8]
	accounts := testutil.SeedAccounts(ctx, t, db, tenantID, companyID, []testutil.Account{
		{Code: "1019-" + run, Name: "Reconciled bank " + run, Type: "asset"},
		{Code: "1018-" + run, Name: "Other bank " + run, Type: "asset"},
		{Code: "4099-" + run, Name: "Sales " + run, Type: "revenue"},
	})
	bank, other, sales := accounts["1019-"+run], accounts["1018-"+run], accounts["4099-"+run]
	// A statement goes to a bank or cash account, which the chart says by the
	// subtype. Set here, not as SeedAccounts' Subtype: that would also make
	// these the shared fixture company's "bank" posting account.
	if _, err := db.Exec(ctx, `UPDATE chart_of_accounts SET account_subtype = 'bank' WHERE id IN ($1, $2)`, bank, other); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM bank_statement_lines WHERE account_id IN ($1, $2)`, bank, other)
	})
	journal := func(n int, date string, account string, amount float64) string {
		t.Helper()
		id := uuid.NewString()
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, `INSERT INTO journals (id, tenant_id, company_id, status, journal_date, journal_number, description, dedupe_key)
			VALUES ($1, $2::uuid, $3, 'posted', $4::date, $5, 'Bank rec test', $1)`, id, tenantID, companyID, date,
			fmt.Sprintf("JE-%s-%d", run, n)); err != nil {
			t.Fatal(err)
		}
		debit, credit := amount, 0.0
		if amount < 0 {
			debit, credit = 0, -amount
		}
		line := id + "-bank"
		if _, err := tx.Exec(ctx, `INSERT INTO transaction_ledgers (id, tenant_id, company_id, journal_id, account_id, debit, credit) VALUES
			($1, $2::uuid, $3, $4, $5, $6, $7), ($4 || '-rev', $2::uuid, $3, $4, $8, $7, $6)`,
			line, tenantID, companyID, id, account, debit, credit, sales); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		return line
	}
	receipt := journal(1, "2026-09-10", bank, 250)
	payout := journal(2, "2026-09-14", bank, -80)
	elsewhere := journal(3, "2026-09-10", other, 250)

	svc := financeservice.NewService(
		httpTestDepsWith(crud.NewCRUDPort(repository.NewPostgresEntityRepository(db)),
			pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db)}),
		finrepo.NewRepository(db),
	)
	sctx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-bank-user", Role: "tenant_admin"})

	statement := []financetypes.BankStatementLineInput{
		{Date: "2026-09-11", Description: "Customer transfer", Reference: "INV-9", Amount: 250},
		{Date: "2026-09-13", Description: "Supplier", Amount: -80},
		{Date: "2026-09-30", Description: "Bank fee", Amount: -2.5},
	}
	for i, want := range []financetypes.ImportBankStatementResult{{Imported: 3}, {Imported: 0, Skipped: 3}} {
		got, err := svc.ImportBankStatement(sctx, financetypes.ImportBankStatementRequest{AccountID: bank, Lines: statement})
		if err != nil || *got != want {
			t.Fatalf("import %d = %+v, %v; want %+v", i, got, err, want)
		}
	}
	if _, err := svc.ImportBankStatement(sctx, financetypes.ImportBankStatementRequest{AccountID: sales, Lines: statement}); err == nil {
		t.Fatal("a revenue account took a bank statement")
	}

	period := financetypes.BankReconciliationRequest{AccountID: bank, From: "2026-09-01", To: "2026-09-30"}
	rec, err := svc.GetBankReconciliation(sctx, period)
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.StatementLines) != 3 || len(rec.LedgerLines) != 2 || len(rec.Suggestions) != 2 ||
		rec.BookBalance != 170 || rec.StatementTotal != 167.5 || rec.UnmatchedLedger != 170 {
		t.Fatalf("reconciliation = %+v", rec)
	}
	byAmount := map[float64]string{}
	for _, l := range rec.StatementLines {
		byAmount[l.Amount] = l.ID
	}

	refusals := map[string]financetypes.MatchBankStatementLineRequest{
		"a different amount":            {StatementLineID: byAmount[250], LedgerID: payout},
		"another account's line":        {StatementLineID: byAmount[250], LedgerID: elsewhere},
		"a ledger line that is not one": {StatementLineID: byAmount[250], LedgerID: "nope"},
	}
	for name, req := range refusals {
		if _, err := svc.MatchBankStatementLine(sctx, req); err == nil {
			t.Errorf("%s: matched", name)
		}
	}
	for _, s := range rec.Suggestions {
		if _, err := svc.MatchBankStatementLine(sctx, financetypes.MatchBankStatementLineRequest(s)); err != nil {
			t.Fatalf("match suggestion %+v: %v", s, err)
		}
	}
	if _, err := svc.MatchBankStatementLine(sctx, financetypes.MatchBankStatementLineRequest{StatementLineID: byAmount[-2.5], LedgerID: receipt}); err == nil {
		t.Fatal("a ledger line was matched twice")
	}
	rec, err = svc.GetBankReconciliation(sctx, period)
	if err != nil {
		t.Fatal(err)
	}
	if rec.UnmatchedStatement != -2.5 || rec.UnmatchedLedger != 0 || len(rec.Suggestions) != 0 {
		t.Fatalf("after matching: %+v", rec)
	}

	// Unmatching frees both sides again.
	if _, err := svc.UnmatchBankStatementLine(sctx, financetypes.UnmatchBankStatementLineRequest{StatementLineID: byAmount[250]}); err != nil {
		t.Fatal(err)
	}
	rec, err = svc.GetBankReconciliation(sctx, period)
	if err != nil || rec.UnmatchedLedger != 250 || len(rec.Suggestions) != 1 {
		t.Fatalf("after unmatching: %+v, %v", rec, err)
	}
}
