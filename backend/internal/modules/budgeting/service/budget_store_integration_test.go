//go:build integration

package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type budgetQueryCounter struct {
	db.DBTX
	reads int
}

func (c *budgetQueryCounter) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	c.reads++
	return c.DBTX.Query(ctx, sql, args...)
}

func (c *budgetQueryCounter) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	c.reads++
	return c.DBTX.QueryRow(ctx, sql, args...)
}

func TestPostgresBudgetStoreSpend(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	tn, co := uuid.NewString(), "co-"+uuid.NewString()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Budget Tenant')`, tn)
	exec(`INSERT INTO companies (id, tenant_id, name, currency, settings) VALUES ($1, $2::uuid, 'Budget Co', 'USD', '{"budget_enforcement":"block"}')`, co, tn)
	for _, a := range [][3]string{{"acc-inv", "1200", "asset"}, {"acc-exp", "6800", "expense"}, {"acc-bank", "1010", "asset"}} {
		exec(`INSERT INTO chart_of_accounts (id, tenant_id, company_id, account_code, account_name, account_type)
			VALUES ($1, $2::uuid, $3, $4, $1, $5)`, a[0], tn, co, a[1], a[2])
	}
	exec(`INSERT INTO posting_accounts (tenant_id, company_id, symbol, account_id) VALUES
		($1::uuid, $2, 'inventory', 'acc-inv'), ($1::uuid, $2, 'general_expense', 'acc-exp')`, tn, co)
	// Budgets and lines start as drafts; approval is a status move.
	exec(`INSERT INTO budgets (id, tenant_id, company_id, name, fiscal_year) VALUES
		('b-ok', $1::uuid, $2, 'FY', '2026'), ('b-draft', $1::uuid, $2, 'Draft', '2026'),
		('b-closed', $1::uuid, $2, 'Closed', '2026'), ('b-2025', $1::uuid, $2, 'Old', '2025')`, tn, co)
	exec(`INSERT INTO budget_lines (id, tenant_id, company_id, name, budget_id, account_id, amount, period_start, period_end) VALUES
		('bl-inv', $1::uuid, $2, 'Stock', 'b-ok', 'acc-inv', 1000, '2026-01-01', '2026-12-31'),
		('bl-draft-budget', $1::uuid, $2, 'Ignored', 'b-draft', 'acc-inv', 5, '2026-01-01', '2026-12-31'),
		('bl-draft-line', $1::uuid, $2, 'Ignored', 'b-ok', 'acc-inv', 5, '2026-01-01', '2026-12-31'),
		('bl-closed', $1::uuid, $2, 'Closed stock', 'b-closed', 'acc-inv', 7, '2026-01-01', '2026-12-31'),
		('bl-2025', $1::uuid, $2, 'Old stock', 'b-2025', 'acc-inv', 9, '2025-01-01', '2025-12-31'),
		('bl-exp', $1::uuid, $2, 'Travel', 'b-ok', 'acc-exp', 500, '2026-04-01', '2026-06-30')`, tn, co)
	exec(`UPDATE budget_lines SET status = 'approved' WHERE id IN ('bl-inv', 'bl-draft-budget', 'bl-closed', 'bl-2025', 'bl-exp')`)
	exec(`UPDATE budget_lines SET status = 'locked' WHERE id = 'bl-exp'`)
	exec(`UPDATE budgets SET status = 'approved' WHERE id IN ('b-ok', 'b-closed', 'b-2025')`)
	exec(`UPDATE budgets SET status = 'closed' WHERE id = 'b-closed'`)

	// The ledger: posted journals (each balanced against the bank) on the
	// budgeted accounts, a draft that has not reached the ledger, one outside
	// the period and a credit that reduces the spend.
	journal := func(id, status, date, refType, refID, account string, debit, credit float64) {
		t.Helper()
		exec(`INSERT INTO journals (id, tenant_id, company_id, status, journal_date, reference_type, reference_id, dedupe_key)
			VALUES ($1, $2::uuid, $3, $4, $5::date, $6, $7, $1)`, id, tn, co, status, date, refType, refID)
		exec(`INSERT INTO transaction_ledgers (id, tenant_id, company_id, journal_id, account_id, debit, credit) VALUES
			($1 || '-a', $2::uuid, $3, $1, $4, $5, $6), ($1 || '-b', $2::uuid, $3, $1, 'acc-bank', $6, $5)`,
			id, tn, co, account, debit, credit)
	}
	journal("j-receipt", "posted", "2026-03-05", "goods_receipt", "gr-1", "acc-inv", 250, 0)
	journal("j-sold", "posted", "2026-03-20", "sale", "s-1", "acc-inv", 0, 40)
	journal("j-bill", "posted", "2026-04-01", "invoice", "bill-other", "acc-exp", 170, 0)
	journal("j-expense", "posted", "2026-05-01", "expense", "e1", "acc-exp", 120, 0)
	journal("j-draft", "draft", "2026-05-02", "", "", "acc-exp", 999, 0)
	// A manual journal has no source reference; it is spend like any other.
	journal("j-manual", "posted", "2026-05-03", "", "", "acc-exp", 30, 0)
	journal("j-2025", "posted", "2025-05-02", "", "", "acc-exp", 555, 0)

	// Purchasing owns the orders and the catalog their products' inventory
	// accounts (their SQL is tested there): po-1 has wood (a raw material)
	// with 150 still to receive and a mug with 100.
	wood, mug := "wood-"+co, "mug-"+co
	orders := &openOrdersFake{products: []string{wood, mug}, open: map[string]float64{wood: 150, mug: 100}, order: "po-1"}
	classes := productClassesFake{wood: plugincaps.RawMaterialsInventoryAccount, mug: plugincaps.InventoryAccount}
	store := &postgresBudgetStore{db: tx, commitments: orders.resolve, products: classes.resolve}
	if mode, currency, err := store.EnforcementSettings(ctx, tn, co); err != nil || mode != "block" || currency != "USD" {
		t.Fatalf("mode = %q, currency = %q, %v", mode, currency, err)
	}
	defaults, err := store.DefaultAccounts(ctx, tn, co)
	if err != nil || defaults != (defaultBudgetAccounts{Inventory: "acc-inv", Expense: "acc-exp"}) {
		t.Fatalf("defaults = %+v, %v", defaults, err)
	}
	lines, err := store.LinesInForce(ctx, tn, co, "acc-inv", time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), true)
	if err != nil || len(lines) != 1 || lines[0].ID != "bl-inv" {
		t.Fatalf("lines = %+v, %v", lines, err)
	}
	exec(`UPDATE budget_lines SET amount = 'NaN'::numeric WHERE id = 'bl-inv'`)
	if _, err := store.LinesInForce(ctx, tn, co, "acc-inv", time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), true); err == nil || !strings.Contains(err.Error(), "budget line amount is invalid") {
		t.Fatalf("non-finite budget line was accepted: %v", err)
	}
	exec(`UPDATE budget_lines SET amount = 1000 WHERE id = 'bl-inv'`)
	// Budget vs actual reports the enforced lines of the year's approved
	// budgets and those of its closed ones.
	report, err := store.LinesForYear(ctx, tn, co, 2026)
	if err != nil {
		t.Fatal(err)
	}
	reported := map[string]plugincaps.BudgetLineReport{}
	for _, l := range report {
		reported[l.ID] = l
	}
	if len(reported) != 3 || reported["bl-inv"].BudgetStatus != "approved" || reported["bl-closed"].BudgetStatus != "closed" ||
		reported["bl-exp"].Status != "locked" || reported["bl-exp"].AccountCode != "6800" || reported["bl-exp"].AccountType != "expense" ||
		reported["bl-exp"].PeriodEnd.Format(time.DateOnly) != "2026-06-30" || reported["bl-inv"].Amount != 1000 {
		t.Fatalf("lines for 2026 = %+v", report)
	}
	if lines, err := store.LinesInForce(ctx, tn, co, "acc-exp", time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC), false); err != nil || len(lines) != 0 {
		t.Fatalf("a line is not in force after its period: %+v, %v", lines, err)
	}
	var total float64
	if err := tx.QueryRow(ctx, `SELECT total_amount::float8 FROM budgets WHERE id = 'b-ok'`).Scan(&total); err != nil || total != 1505 {
		t.Fatalf("budget total = %v, %v; want the sum of its lines 1505", total, err)
	}

	start, end := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	year := spendScope{TenantID: tn, CompanyID: co, Start: &start, End: &end}
	class := func(s spendScope, c string) spendScope { s.InventoryClass = c; return s }
	exclude := func(s spendScope, docType, id string) spendScope { s.ExcludeType, s.ExcludeID = docType, id; return s }
	orders.missingRates = 1
	if _, err := store.OpenPurchaseOrders(ctx, class(year, plugincaps.RawMaterialsInventoryAccount)); err == nil || !strings.Contains(err.Error(), "approval exchange rate") {
		t.Fatalf("foreign-currency order without approval exchange rate: %v", err)
	}
	if _, err := checkBudget(ctx, store, plugincaps.BudgetCheckRequest{
		TenantID: tn, CompanyID: co, AccountSymbol: plugincaps.InventoryAccount,
		Date: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), Amount: 1,
	}, noAlerts); err == nil || !strings.Contains(err.Error(), "approval exchange rate") {
		t.Fatalf("block-mode budget check accepted an unpriced foreign order: %v", err)
	}
	orders.missingRates = 0
	if got, err := store.OpenPurchaseOrders(ctx, class(year, plugincaps.FinishedGoodsInventoryAccount)); err != nil || got != 0 {
		t.Fatalf("unaffected inventory class = %v, %v; want zero", got, err)
	}
	checks := []struct {
		name string
		got  func() (float64, error)
		want float64
	}{
		{"inventory ledger: receipts less goods sold", func() (float64, error) { return store.LedgerSpend(ctx, year, "acc-inv") }, 210},
		{"expense ledger: posted journals in the period", func() (float64, error) { return store.LedgerSpend(ctx, year, "acc-exp") }, 320},
		{"the checked bill's own journal is left out", func() (float64, error) {
			return store.LedgerSpend(ctx, exclude(year, plugincaps.BudgetDocPurchaseInvoice, "bill-other"), "acc-exp")
		}, 150},
		{"the checked expense's accrual is left out", func() (float64, error) {
			return store.LedgerSpend(ctx, exclude(year, plugincaps.BudgetDocExpense, "e1"), "acc-exp")
		}, 200},
		{"open raw materials on POs", func() (float64, error) {
			return store.OpenPurchaseOrders(ctx, class(year, plugincaps.RawMaterialsInventoryAccount))
		}, 150},
		{"open stock on POs", func() (float64, error) {
			return store.OpenPurchaseOrders(ctx, class(year, plugincaps.InventoryAccount))
		}, 100},
		{"the checked PO is left out", func() (float64, error) {
			return store.OpenPurchaseOrders(ctx, exclude(class(year, plugincaps.InventoryAccount), plugincaps.BudgetDocPurchaseOrder, "po-1"))
		}, 0},
	}
	for _, c := range checks {
		got, err := c.got()
		if err != nil || got != c.want {
			t.Fatalf("%s = %v, %v; want %v", c.name, got, err, c.want)
		}
	}
	if _, err := store.sum(ctx, "ledger spend", `SELECT 'NaN'::numeric::float8`); err == nil || !strings.Contains(err.Error(), "ledger spend is invalid") {
		t.Fatalf("non-finite ledger spend was accepted: %v", err)
	}
	orders.nan = true
	if _, err := store.OpenPurchaseOrders(ctx, class(year, plugincaps.InventoryAccount)); err == nil || !strings.Contains(err.Error(), "commitment is invalid") {
		t.Fatalf("non-finite order pricing was accepted: %v", err)
	}
	orders.nan = false

	// Stock: 210 posted + 100 open + a new 700 PO over the 1000 line, in
	// block mode, is refused.
	res, err := checkBudget(ctx, store, plugincaps.BudgetCheckRequest{
		TenantID: tn, CompanyID: co, DocumentType: plugincaps.BudgetDocPurchaseOrder, DocumentID: "po-new",
		AccountSymbol: plugincaps.InventoryAccount, Date: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), Amount: 700,
	}, noAlerts)
	if err == nil || !res.OverBudget {
		t.Fatalf("310 used + 700 over a 1000 budget in block mode must be refused: %+v %v", res, err)
	}

	// Budget vs actual reports each line with the same measure.
	reads := &budgetQueryCounter{DBTX: tx}
	store.db = reads
	beforeCommitments := orders.commitmentCalls
	svc := &Service{store: store}
	rows, err := svc.BudgetLinesForYear(ctx, tn, co, 2026)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][2]float64{"bl-inv": {210, 100}, "bl-exp": {320, 0}, "bl-closed": {210, 100}}
	for _, r := range rows {
		if expected, ok := want[r.ID]; !ok || r.Actual != expected[0] || r.Encumbered != expected[1] {
			t.Fatalf("budget vs actual %s = actual %v encumbered %v", r.ID, r.Actual, r.Encumbered)
		}
		delete(want, r.ID)
	}
	if len(want) != 0 || reads.reads > 5 || orders.commitmentCalls-beforeCommitments != 1 {
		t.Fatalf("missing report rows=%v, SQL reads=%d, commitment reads=%d", want, reads.reads, orders.commitmentCalls-beforeCommitments)
	}
}

// Documents checked at the same moment take turns: the later one fails to
// serialize, is run again, and counts what the first spent.
func TestCheckBudget_DocumentsTakeTurns(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tn, co := uuid.NewString(), "co-"+uuid.NewString()
	expense, bank := "acc-exp-"+co, "acc-bank-"+co
	exec := func(q db.DBTX, sql string, args ...any) {
		t.Helper()
		if _, err := q.Exec(ctx, sql, args...); err != nil {
			t.Errorf("%s: %v", sql, err)
		}
	}
	exec(pool, `INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Two at once')`, tn)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.WithoutCancel(ctx), `DELETE FROM tenants WHERE id = $1::uuid`, tn)
	})
	exec(pool, `INSERT INTO companies (id, tenant_id, name, currency, settings) VALUES ($1, $2::uuid, 'Two at once', 'USD', '{"budget_enforcement":"block"}')`, co, tn)
	exec(pool, `INSERT INTO chart_of_accounts (id, tenant_id, company_id, account_code, account_name, account_type)
		VALUES ($3, $1::uuid, $2, '6800', 'Travel', 'expense'), ($4, $1::uuid, $2, '1010', 'Bank', 'asset')`, tn, co, expense, bank)
	exec(pool, `INSERT INTO budgets (id, tenant_id, company_id, name, fiscal_year) VALUES ('b-' || $2, $1::uuid, $2, 'FY', '2026')`, tn, co)
	exec(pool, `INSERT INTO budget_lines (id, tenant_id, company_id, name, budget_id, account_id, amount, period_start, period_end)
		VALUES ('bl-' || $2, $1::uuid, $2, 'Travel', 'b-' || $2, $3, 1000, '2026-01-01', '2026-12-31')`, tn, co, expense)
	exec(pool, `UPDATE budget_lines SET status = 'approved' WHERE company_id = $1`, co)
	exec(pool, `UPDATE budgets SET status = 'approved' WHERE company_id = $1`, co)

	var began, done sync.WaitGroup
	began.Add(2)
	answers := make([]error, 2)
	for i := range answers {
		journal, first := fmt.Sprintf("j%d-%s", i, co), true
		done.Go(func() {
			answers[i] = postgres.NewTxManager(pool).WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
				if first {
					first = false
					began.Done()
					began.Wait()
				}
				tx := db.TxFromContext(ctx)
				if _, err := checkBudget(ctx, &postgresBudgetStore{db: tx}, plugincaps.BudgetCheckRequest{
					TenantID: tn, CompanyID: co, AccountID: expense, DocumentType: plugincaps.BudgetDocExpense, DocumentID: journal,
					Date: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), Amount: 600,
				}, noAlerts); err != nil {
					return err
				}
				exec(tx, `INSERT INTO journals (id, tenant_id, company_id, status, journal_date, dedupe_key, total_debit, total_credit)
					VALUES ($1, $2::uuid, $3, 'posted', '2026-06-01', $1, 600, 600)`, journal, tn, co)
				exec(tx, `INSERT INTO transaction_ledgers (id, tenant_id, company_id, journal_id, account_id, debit, credit) VALUES
					($1 || '-a', $2::uuid, $3, $1, $4, 600, 0), ($1 || '-b', $2::uuid, $3, $1, $5, 0, 600)`, journal, tn, co, expense, bank)
				return nil
			})
		})
	}
	done.Wait()
	if answers[0] != nil {
		answers[0], answers[1] = answers[1], answers[0]
	}
	if answers[0] != nil || answers[1] == nil || !strings.Contains(answers[1].Error(), "committed 600.00 + this document 600.00 = 1200.00 exceeds the budget of 1000.00") {
		t.Fatalf("two documents of 600 on a budget of 1,000: %v and %v, want one to pass and one to be refused", answers[0], answers[1])
	}
}

// The database keeps one budget model: lifecycle moves, company scoping,
// closed budgets and a header total derived from its lines.
func TestBudgetModelDatabaseGuards(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	tn, co, other := uuid.NewString(), "co-"+uuid.NewString(), "co-"+uuid.NewString()
	exec := func(q string, args ...any) error {
		if _, err := tx.Exec(ctx, "SAVEPOINT g"); err != nil {
			t.Fatal(err)
		}
		_, err := tx.Exec(ctx, q, args...)
		if err != nil {
			_, _ = tx.Exec(ctx, "ROLLBACK TO SAVEPOINT g")
			return err
		}
		_, _ = tx.Exec(ctx, "RELEASE SAVEPOINT g")
		return nil
	}
	must := func(q string, args ...any) {
		t.Helper()
		if err := exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	must(`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Guard Tenant')`, tn)
	must(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $3::uuid, 'Guard Co', 'USD'), ($2, $3::uuid, 'Other Co', 'USD')`, co, other, tn)
	must(`INSERT INTO chart_of_accounts (id, tenant_id, company_id, account_code, account_name, account_type)
		VALUES ('g-exp', $1::uuid, $2, '6000', 'Expense', 'expense'), ('g-other', $1::uuid, $3, '6000', 'Other', 'expense')`, tn, co, other)
	must(`INSERT INTO budgets (id, tenant_id, company_id, name, fiscal_year) VALUES ('g-b', $1::uuid, $2, 'FY', '2026')`, tn, co)
	line := func(id, account string) error {
		return exec(`INSERT INTO budget_lines (id, tenant_id, company_id, name, budget_id, account_id, amount, period_start, period_end)
			VALUES ($1, $2::uuid, $3, $1, 'g-b', $4, 100, '2026-01-01', '2026-12-31')`, id, tn, co, account)
	}
	if err := line("g-l1", "g-exp"); err != nil {
		t.Fatal(err)
	}
	must(`UPDATE budgets SET total_amount = 99999 WHERE id = 'g-b'`)

	refused := []struct {
		name string
		run  func() error
	}{
		{"budget with a malformed fiscal year", func() error {
			return exec(`INSERT INTO budgets (id, tenant_id, company_id, name, fiscal_year) VALUES ('g-y', $1::uuid, $2, 'Y', 'FY26')`, tn, co)
		}},
		{"budget draft to closed", func() error { return exec(`UPDATE budgets SET status = 'closed' WHERE id = 'g-b'`) }},
		{"budget with an unknown status", func() error { return exec(`UPDATE budgets SET status = 'active' WHERE id = 'g-b'`) }},
		{"line on another company's account", func() error { return line("g-l2", "g-other") }},
		{"line without an account", func() error { return line("g-l3", "") }},
		{"line draft to locked", func() error { return exec(`UPDATE budget_lines SET status = 'locked' WHERE id = 'g-l1'`) }},
	}
	for _, c := range refused {
		if err := c.run(); err == nil {
			t.Errorf("%s: accepted", c.name)
		}
	}

	var total float64
	if err := tx.QueryRow(ctx, `SELECT total_amount::float8 FROM budgets WHERE id = 'g-b'`).Scan(&total); err != nil || total != 100 {
		t.Fatalf("total = %v, %v; want the line sum 100, not a client value", total, err)
	}

	must(`UPDATE budget_lines SET status = 'approved' WHERE id = 'g-l1'`)
	must(`UPDATE budgets SET status = 'approved' WHERE id = 'g-b'`)
	for name, q := range map[string]string{
		"approved line deleted":               `DELETE FROM budget_lines WHERE id = 'g-l1'`,
		"approved budget soft-deleted":        `UPDATE budgets SET deleted_at = now() WHERE id = 'g-b'`,
		"approved budget archived":            `UPDATE budgets SET archived = true WHERE id = 'g-b'`,
		"approved budget fiscal year changed": `UPDATE budgets SET fiscal_year = '2027' WHERE id = 'g-b'`,
		"approved budget back to draft":       `UPDATE budgets SET status = 'draft' WHERE id = 'g-b'`,
	} {
		if err := exec(q); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// An approved line may go back to draft for rework.
	must(`UPDATE budget_lines SET status = 'draft' WHERE id = 'g-l1'`)
	must(`UPDATE budgets SET status = 'closed' WHERE id = 'g-b'`)
	if err := line("g-l4", "g-exp"); err == nil {
		t.Error("a line was added to a closed budget")
	}
}

// openOrdersFake is purchasing.commitments over fixed open values per
// product; order is the one open order.
type openOrdersFake struct {
	plugincaps.PurchasingCommitmentsPort
	products        []string
	open            map[string]float64
	unlinked        float64
	order           string
	missingRates    int64
	nan             bool
	commitmentCalls int
}

func (f *openOrdersFake) resolve(context.Context) (plugincaps.PurchasingCommitmentsPort, error) {
	return f, nil
}

func (f *openOrdersFake) OpenOrderProductIDs(_ context.Context, s plugincaps.OpenOrderScope) ([]string, error) {
	if s.ExcludeOrderID == f.order {
		return nil, nil
	}
	return f.products, nil
}

func (f *openOrdersFake) OpenOrderCommitment(_ context.Context, s plugincaps.OpenOrderScope, products []string, unlinked bool) (plugincaps.OpenOrderCommitment, error) {
	f.commitmentCalls++
	if s.ExcludeOrderID == f.order {
		return plugincaps.OpenOrderCommitment{}, nil
	}
	var v float64
	for _, id := range products {
		v += f.open[id]
	}
	if unlinked {
		v += f.unlinked
	}
	if f.nan {
		v = math.NaN()
	}
	return plugincaps.OpenOrderCommitment{Value: v, MissingRates: f.missingRates}, nil
}
