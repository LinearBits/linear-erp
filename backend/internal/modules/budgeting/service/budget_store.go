package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// ledgerPostingDateSQL is the accounting date of ledger line tl of journal j
// (as finance's statements read it).
const ledgerPostingDateSQL = `j.journal_date`

// creditNormalTypesSQL are the account types measured credit minus debit
// (earned or owed); assets and expenses are measured debit minus credit.
//
//nolint:gosec // G101: SQL account type list, not credentials.
const creditNormalTypesSQL = `('revenue', 'liability', 'equity')`

const ledgerNaturalAmountSQL = `CASE
	WHEN lower(COALESCE(a.account_type, '')) IN ` + creditNormalTypesSQL + ` THEN COALESCE(tl.credit, 0) - COALESCE(tl.debit, 0)
	ELSE COALESCE(tl.debit, 0) - COALESCE(tl.credit, 0) END`

type postgresBudgetStore struct {
	db db.DBTX
	// commitments reads open purchase orders (purchasing) and products the
	// inventory account of their products (catalog); each is resolved per
	// call and runs on the transaction carried by ctx.
	commitments func(context.Context) (plugincaps.PurchasingCommitmentsPort, error)
	products    func(context.Context) (plugincaps.CatalogProductReadsPort, error)
}

var _ budgetStore = (*postgresBudgetStore)(nil)

func dateParam(t *time.Time) *string {
	if t == nil || t.IsZero() {
		return nil
	}
	s := t.Format("2006-01-02")
	return &s
}

func finiteBudgetValue(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func (p *postgresBudgetStore) EnforcementSettings(ctx context.Context, tenantID, companyID string) (string, string, error) {
	var mode, currency string
	err := p.db.QueryRow(ctx, `SELECT COALESCE(settings ->> 'budget_enforcement', ''), COALESCE(currency, '')
		FROM companies WHERE id = $1 AND tenant_id = $2::uuid`, companyID, tenantID).Scan(&mode, &currency)
	if err != nil {
		return "", "", fmt.Errorf("read budget enforcement setting: %w", err)
	}
	return mode, currency, nil
}

// postingAccount is the account the company's posting profile maps symbol to
// ("" when unset or inactive), as finance posts it.
func (p *postgresBudgetStore) postingAccount(ctx context.Context, tenantID, companyID, symbol string) (string, error) {
	var id string
	err := p.db.QueryRow(ctx, `SELECT pa.account_id FROM posting_accounts pa
		JOIN chart_of_accounts a ON a.id = pa.account_id AND a.tenant_id = pa.tenant_id
		WHERE pa.tenant_id = $1::uuid AND pa.company_id = $2 AND pa.symbol = $3
		  AND a.deleted_at IS NULL AND COALESCE(a.is_active, true)`, tenantID, companyID, symbol).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("resolve %s posting account: %w", symbol, err)
	}
	return id, nil
}

func (p *postgresBudgetStore) DefaultAccounts(ctx context.Context, tenantID, companyID string) (defaultBudgetAccounts, error) {
	var out defaultBudgetAccounts
	for _, a := range []struct {
		symbol string
		dst    *string
	}{
		{plugincaps.InventoryAccount, &out.Inventory},
		{plugincaps.RawMaterialsInventoryAccount, &out.RawMaterials},
		{plugincaps.FinishedGoodsInventoryAccount, &out.FinishedGoods},
		{"general_expense", &out.Expense},
	} {
		id, err := p.postingAccount(ctx, tenantID, companyID, a.symbol)
		if err != nil {
			return out, err
		}
		*a.dst = id
	}
	return out, nil
}

// linesInForceSQL selects, as bl (budget b, account a), the approved or
// locked lines of the live budgets of the company ($1/$2). CheckBudget
// enforces those of approved budgets.
const linesInForceSQL = `FROM budget_lines bl
		JOIN budgets b ON b.id = bl.budget_id AND b.tenant_id = bl.tenant_id AND b.company_id = bl.company_id
		LEFT JOIN chart_of_accounts a ON a.id = bl.account_id AND a.tenant_id = bl.tenant_id
		WHERE bl.tenant_id = $1::uuid AND bl.company_id = $2
		  AND NOT COALESCE(bl.archived, false) AND NOT COALESCE(bl.voided, false)
		  AND bl.status IN ('approved', 'locked')
		  AND b.deleted_at IS NULL AND NOT COALESCE(b.archived, false)`

func (p *postgresBudgetStore) LinesInForce(ctx context.Context, tenantID, companyID, accountID string, date time.Time, lock bool) ([]budgetLine, error) {
	const inForce = linesInForceSQL + `
		  AND b.status = 'approved'
		  AND bl.account_id = $3 AND bl.period_start <= $4::date AND bl.period_end >= $4::date`
	args := []any{tenantID, companyID, accountID, date.Format("2006-01-02")}
	if lock {
		// Documents checked at the same moment take turns. At repeatable read a
		// lock alone does not show what the one before spent: with the budget
		// written, the later of two fails to serialize, and its retry counts the
		// first.
		if _, err := p.db.Exec(ctx, `UPDATE budgets SET updated_at = updated_at WHERE id IN (SELECT bl.budget_id `+inForce+`)`, args...); err != nil {
			return nil, fmt.Errorf("lock budget: %w", err)
		}
	}
	rows, err := p.db.Query(ctx, `SELECT bl.id, bl.budget_id, COALESCE(bl.name, ''), bl.amount::float8, bl.period_start, bl.period_end
		`+inForce+`
		ORDER BY bl.period_start, bl.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list budget lines: %w", err)
	}
	defer rows.Close()
	var out []budgetLine
	for rows.Next() {
		var l budgetLine
		if err := rows.Scan(&l.ID, &l.BudgetID, &l.Name, &l.Amount, &l.PeriodStart, &l.PeriodEnd); err != nil {
			return nil, fmt.Errorf("scan budget line: %w", err)
		}
		if !finiteBudgetValue(l.Amount) {
			return nil, apperr.Conflict("budget line amount is invalid")
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (p *postgresBudgetStore) LinesForYear(ctx context.Context, tenantID, companyID string, fiscalYear int) ([]plugincaps.BudgetLineReport, error) {
	rows, err := p.db.Query(ctx, `WITH report_lines AS (
			SELECT bl.id, COALESCE(bl.name, '') AS name, bl.status, b.id AS budget_id, b.name AS budget_name, b.status AS budget_status,
				bl.account_id, a.account_code, COALESCE(a.account_name, '') AS account_name,
				COALESCE(a.account_type, '') AS account_type, bl.amount::float8, bl.period_start, bl.period_end
			`+linesInForceSQL+`
			  AND b.status IN ('approved', 'closed') AND b.fiscal_year = $3
		), daily_spend AS (
			SELECT tl.account_id, `+ledgerPostingDateSQL+` AS posting_date, SUM(`+ledgerNaturalAmountSQL+`) AS amount
			FROM transaction_ledgers tl
			JOIN journals j ON j.id = tl.journal_id AND j.tenant_id = tl.tenant_id AND j.deleted_at IS NULL
				AND lower(j.status) IN ('posted', 'reversed')
			LEFT JOIN chart_of_accounts a ON a.id = tl.account_id AND a.tenant_id = tl.tenant_id
			WHERE tl.tenant_id = $1::uuid AND tl.company_id = $2 AND tl.deleted_at IS NULL
			  AND tl.account_id IN (SELECT account_id FROM report_lines)
			  AND `+ledgerPostingDateSQL+` >= (SELECT min(period_start) FROM report_lines)
			  AND `+ledgerPostingDateSQL+` < (SELECT max(period_end) + 1 FROM report_lines)
			GROUP BY tl.account_id, posting_date
		), line_actuals AS (
			SELECT l.id, SUM(d.amount) AS actual
			FROM report_lines l
			JOIN daily_spend d ON d.account_id = l.account_id AND d.posting_date >= l.period_start AND d.posting_date < l.period_end + 1
			GROUP BY l.id
		)
		SELECT l.id, l.name, l.status, l.budget_id, l.budget_name, l.budget_status,
			l.account_id, COALESCE(l.account_code, ''), l.account_name, l.account_type,
			l.amount, l.period_start, l.period_end, COALESCE(a.actual, 0)::float8
		FROM report_lines l LEFT JOIN line_actuals a ON a.id = l.id
		ORDER BY l.budget_name, l.account_code, l.period_start, l.id`,
		tenantID, companyID, fmt.Sprintf("%04d", fiscalYear))
	if err != nil {
		return nil, fmt.Errorf("list budget lines for %d: %w", fiscalYear, err)
	}
	defer rows.Close()
	var out []plugincaps.BudgetLineReport
	for rows.Next() {
		var l plugincaps.BudgetLineReport
		if err := rows.Scan(&l.ID, &l.Name, &l.Status, &l.BudgetID, &l.BudgetName, &l.BudgetStatus,
			&l.AccountID, &l.AccountCode, &l.AccountName, &l.AccountType,
			&l.Amount, &l.PeriodStart, &l.PeriodEnd, &l.Actual); err != nil {
			return nil, fmt.Errorf("scan budget line: %w", err)
		}
		if !finiteBudgetValue(l.Actual) {
			return nil, apperr.Conflict("ledger spend is invalid")
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (p *postgresBudgetStore) sum(ctx context.Context, what, q string, args ...any) (float64, error) {
	var v float64
	if err := p.db.QueryRow(ctx, q, args...).Scan(&v); err != nil {
		return 0, fmt.Errorf("sum %s: %w", what, err)
	}
	if !finiteBudgetValue(v) {
		return 0, apperr.Conflict(what + " is invalid")
	}
	return v, nil
}

// LedgerSpend is the posted ledger on accountID dated in the period, in the
// account's natural direction, leaving out the journal of the document being
// checked (its amount is the spend being checked).
func (p *postgresBudgetStore) LedgerSpend(ctx context.Context, s spendScope, accountID string) (float64, error) {
	refType, refID := s.excludedJournalRef()
	return p.sum(ctx, "ledger spend", `SELECT COALESCE(SUM(`+ledgerNaturalAmountSQL+`), 0)::float8
		FROM transaction_ledgers tl
		JOIN journals j ON j.id = tl.journal_id AND j.tenant_id = tl.tenant_id AND j.deleted_at IS NULL
			AND lower(j.status) IN ('posted', 'reversed')
		LEFT JOIN chart_of_accounts a ON a.id = tl.account_id AND a.tenant_id = tl.tenant_id
		WHERE tl.tenant_id = $1::uuid AND tl.company_id = $2 AND tl.account_id = $3 AND tl.deleted_at IS NULL
		  AND ($4::date IS NULL OR `+ledgerPostingDateSQL+` >= $4::date)
		  AND ($5::date IS NULL OR `+ledgerPostingDateSQL+` < $5::date + 1)
		  AND ($6 = '' OR NOT (COALESCE(j.reference_type, '') = $6 AND COALESCE(j.reference_id, '') = $7))`,
		s.TenantID, s.CompanyID, accountID, dateParam(s.Start), dateParam(s.End), refType, refID)
}

// OpenPurchaseOrders is the value not yet received of approved purchase
// orders dated in the period whose products are carried in the inventory
// class, in base currency: foreign orders use their approval rate and base
// currency orders use one. This is committed value not yet in the ledger.
// Purchasing owns the orders and the catalog the products' inventory
// accounts; without purchasing nothing is committed, and without the catalog
// every product is carried in inventory.
func (p *postgresBudgetStore) OpenPurchaseOrders(ctx context.Context, s spendScope) (float64, error) {
	purchasing, err := resolveOptional(ctx, p.commitments)
	if err != nil || purchasing == nil {
		return 0, err
	}
	excluded := ""
	if s.ExcludeType == plugincaps.BudgetDocPurchaseOrder {
		excluded = s.ExcludeID
	}
	orders := plugincaps.OpenOrderScope{
		TenantID: s.TenantID, CompanyID: s.CompanyID, From: s.Start, To: s.End, ExcludeOrderID: excluded,
	}
	productIDs, err := purchasing.OpenOrderProductIDs(ctx, orders)
	if err != nil {
		return 0, err
	}
	classes, err := p.inventoryClasses(ctx, s.TenantID, s.CompanyID, productIDs)
	if err != nil {
		return 0, err
	}
	inClass := make([]string, 0, len(productIDs))
	for _, id := range productIDs {
		if classes[id] == s.InventoryClass {
			inClass = append(inClass, id)
		}
	}
	// A line without a product is carried in inventory.
	open, err := purchasing.OpenOrderCommitment(ctx, orders, inClass, s.InventoryClass == plugincaps.InventoryAccount)
	if err != nil {
		return 0, err
	}
	if open.MissingRates > 0 {
		return 0, apperr.Conflict(fmt.Sprintf("open foreign-currency purchase orders need a valid approval exchange rate: %d", open.MissingRates))
	}
	if !finiteBudgetValue(open.Value) {
		return 0, apperr.Conflict("open purchase order commitment is invalid")
	}
	return open.Value, nil
}

// inventoryClasses is the inventory account each product is carried in
// (products.inventory_account, inventory when unset or not found).
func (p *postgresBudgetStore) inventoryClasses(ctx context.Context, tenantID, companyID string, productIDs []string) (map[string]string, error) {
	catalog, err := resolveOptional(ctx, p.products)
	if err != nil {
		return nil, err
	}
	if catalog == nil {
		out := make(map[string]string, len(productIDs))
		for _, id := range productIDs {
			out[id] = plugincaps.InventoryAccount
		}
		return out, nil
	}
	return catalog.ProductInventoryClasses(ctx, tenantID, companyID, productIDs)
}

// resolveOptional resolves an optional capability: nil (no error) when it is
// not wired or its provider is unavailable to the tenant.
func resolveOptional[T any](ctx context.Context, resolve func(context.Context) (T, error)) (T, error) {
	var zero T
	if resolve == nil {
		return zero, nil
	}
	port, err := resolve(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return zero, nil
	}
	return port, err
}
