//go:build integration

package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestBankReviewAcrossPages(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tx.Rollback(context.Background()); err != nil {
			t.Errorf("rollback: %v", err)
		}
	}()
	tn, co := uuid.NewString(), uuid.NewString()
	ctx = tenant.WithScope(db.ContextWithTx(ctx, tx), tenant.Scope{TenantID: tn, CompanyID: co, Role: "tenant_admin"})
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO erp.tenants (id, name) VALUES ($1::uuid, 'Statement pages')`, tn)
	exec(`INSERT INTO erp.companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Pages', 'USD')`, co, tn)
	exec(`INSERT INTO erp.chart_of_accounts (id, tenant_id, company_id, account_type, account_subtype)
		VALUES ($1, $2::uuid, $1, 'asset', 'bank')`, co, tn)
	exec(`INSERT INTO erp.journals (id, tenant_id, company_id, journal_number, journal_date, status, reference_number)
		SELECT $1 || '-j' || n, $2::uuid, $1, 'JR-' || lpad(n::text, 3, '0'),
			'2026-09-30'::date + (n > 205)::int, 'posted', 'REF-' || (206-n)
		FROM generate_series(1,206) n`, co, tn)
	exec(`INSERT INTO erp.transaction_ledgers (id, tenant_id, company_id, journal_id, account_id, debit)
		SELECT $1 || '-l' || n, $2::uuid, $1, $1 || '-j' || n, $1, 10 FROM generate_series(1,206) n`, co, tn)
	exec(`INSERT INTO erp.bank_statement_lines (id, tenant_id, company_id, account_id, statement_date, amount, reference, line_hash)
		SELECT $1 || '-s' || lpad(n::text, 3, '0'), $2::uuid, $1, $1,
			'2026-09-30'::date + (n > 205)::int, 10, 'REF-' || n, n::text FROM generate_series(1,206) n`, co, tn)
	mock := newCompanyMock()
	mock.Seed("Account", map[string]any{"id": co, "tenant_id": tn, "company_id": co, "account_type": "asset",
		"account_subtype": "bank", "is_active": true})
	svc, _ := newHookTestService(t, mock, &stubFinanceRepo{})
	svc.financeRepo = repository.NewRepository(pool)
	q := types.BankReconciliationRequest{AccountID: co, From: "2026-09-01", To: "2026-09-30"}
	read := func(q types.BankReconciliationRequest) *types.BankReconciliation {
		t.Helper()
		out, err := svc.GetBankReconciliation(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	first := read(q)
	if first.Page.Statements != 205 || first.Page.Ledger != 205 || first.Page.Suggestions != 205 ||
		first.StatementTotal != 2050 || first.UnmatchedLedger != 2050 || first.UnmatchedStatement != 2050 ||
		len(first.StatementLines) != 100 || len(first.LedgerLines) != 100 || len(first.Suggestions) != 100 ||
		len(first.CandidateLines) != 100 || first.CandidateLines[99].LedgerID != co+"-l205" {
		t.Fatalf("first page: %+v, totals %v, %v, %v, rows %d, %d, %d, %d", first.Page,
			first.StatementTotal, first.UnmatchedLedger, first.UnmatchedStatement, len(first.StatementLines),
			len(first.LedgerLines), len(first.Suggestions), len(first.CandidateLines))
	}
	seen := map[string]bool{}
	for i := 0; i < 3; i++ {
		q.StatementOffset = 100 * i
		review := read(q)
		if review.Page.FilteredStatements != 205 || review.Page.FilteredLedger != 205 || len(review.LedgerLines) != 100 {
			t.Fatalf("page %d changed counts or ledger: %+v", i, review.Page)
		}
		for _, pair := range review.Suggestions {
			if seen[pair.LedgerID] {
				t.Fatalf("ledger suggested twice: %+v", pair)
			}
			seen[pair.LedgerID] = true
		}
	}
	if len(seen) != 205 {
		t.Fatalf("across pages got %d pairs", len(seen))
	}
	q.StatementOffset = 0
	q.StatementSearch = "ref-205"
	q.StatementFilter = "suggested"
	q.LedgerOffset = 200
	found := read(q)
	if len(found.Suggestions) != 1 || found.Suggestions[0].LedgerID != co+"-l1" || len(found.LedgerLines) != 5 ||
		found.Page.FilteredStatements != 1 || found.Page.Suggestions != 205 {
		t.Fatalf("search lost cross-page pair: %+v, %+v", found.Page, found.Suggestions)
	}
	q.OpenOnly = true
	q.LedgerOffset = 0
	q.LedgerSearch = "jr-205"
	manual := read(q)
	if len(manual.LedgerLines) != 1 || manual.LedgerLines[0].LedgerID != co+"-l205" || manual.Page.FilteredLedger != 1 {
		t.Fatalf("manual search: %+v", manual.Page)
	}
}
