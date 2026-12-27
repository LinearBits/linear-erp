package service

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	tipstypes "github.com/LinearBits/linear-erp/internal/modules/tips/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// tipRow is an unpaid tip entry locked for payout.
type tipRow struct {
	ID       string
	Amount   decimal.Decimal
	Currency string
	SaleID   string
}

// payoutSummary is a payout already recorded under a payout id.
type payoutSummary struct {
	EmployeeID string
	Method     string
	Count      int
	Total      decimal.Decimal
	Currency   string
	JournalID  string
}

// paidMark marks locked entries paid under one payout.
type paidMark struct {
	TenantID, CompanyID string
	IDs                 []string
	PayoutID            string
	Method              string
	JournalID           string
	PaidBy              string
}

// payoutStore is the payout's access to tip_entries inside the caller's
// transaction. The generic entity filters cannot express the payout's range
// and status conditions or lock the rows, so the store runs its own SQL.
type payoutStore interface {
	lockUnpaid(ctx context.Context, tenantID, companyID, employeeID string, upTo time.Time) ([]tipRow, error)
	lockPayout(ctx context.Context, tenantID, companyID, payoutID string) (payoutSummary, bool, error)
	// markPaid returns the entries as they are once paid.
	markPaid(ctx context.Context, m paidMark) ([]map[string]any, error)
	// setPayoutJournal links a deferred payout journal to the payout's paid
	// entries that have none yet and returns the ones it changed.
	setPayoutJournal(ctx context.Context, tenantID, companyID, payoutID, journalID string) ([]map[string]any, error)
}

type pgPayoutStore struct{}

func (pgPayoutStore) tx(ctx context.Context) (pgx.Tx, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil, errors.New("tip payout must run in a transaction")
	}
	return tx, nil
}

func (s pgPayoutStore) lockUnpaid(ctx context.Context, tenantID, companyID, employeeID string, upTo time.Time) ([]tipRow, error) {
	tx, err := s.tx(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT id, amount::text, COALESCE(currency, ''), COALESCE(sale_id, '')
		FROM tip_entries
		WHERE tenant_id = $1::uuid AND company_id = $2 AND employee_id = $3
		  AND tip_date <= $4::date AND status = $5 AND NOT COALESCE(voided, false)
		ORDER BY tip_date, id
		FOR UPDATE`,
		tenantID, companyID, employeeID, upTo.Format(time.DateOnly), tipstypes.StatusUnpaid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []tipRow
	for rows.Next() {
		var r tipRow
		var amount string
		if err := rows.Scan(&r.ID, &amount, &r.Currency, &r.SaleID); err != nil {
			return nil, err
		}
		if r.Amount, err = decimal.NewFromString(amount); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s pgPayoutStore) lockPayout(ctx context.Context, tenantID, companyID, payoutID string) (payoutSummary, bool, error) {
	tx, err := s.tx(ctx)
	if err != nil {
		return payoutSummary{}, false, err
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "erp-tip-payout:"+payoutID); err != nil {
		return payoutSummary{}, false, err
	}
	rows, err := tx.Query(ctx, `
		SELECT id, COALESCE(employee_id, ''), COALESCE(payout_method, ''), amount::text,
		       COALESCE(currency, ''), COALESCE(payout_journal_id, '')
		FROM tip_entries
		WHERE tenant_id = $1::uuid AND company_id = $2 AND payout_id = $3
		ORDER BY id`,
		tenantID, companyID, payoutID)
	if err != nil {
		return payoutSummary{}, false, err
	}
	defer rows.Close()
	var sum payoutSummary
	var paid []tipRow
	for rows.Next() {
		var r tipRow
		var employee, method, amount, journal string
		if err := rows.Scan(&r.ID, &employee, &method, &amount, &r.Currency, &journal); err != nil {
			return payoutSummary{}, false, err
		}
		if r.Amount, err = decimal.NewFromString(amount); err != nil {
			return payoutSummary{}, false, err
		}
		sum.EmployeeID, sum.Method = max(sum.EmployeeID, employee), max(sum.Method, method)
		sum.JournalID = max(sum.JournalID, journal)
		paid = append(paid, r)
	}
	if err := rows.Err(); err != nil {
		return payoutSummary{}, false, err
	}
	if len(paid) == 0 {
		return payoutSummary{}, false, nil
	}
	// The payout paid each entry at the currency's minor units (sumTips); a
	// plain SUM of the stored amounts can differ from what it paid.
	if sum.Total, sum.Currency, err = sumTips(paid); err != nil {
		return payoutSummary{}, false, err
	}
	sum.Count = len(paid)
	return sum, true, nil
}

// change runs an update of tip entries and returns the entries it changed.
func (s pgPayoutStore) change(ctx context.Context, update string, args ...any) ([]map[string]any, error) {
	tx, err := s.tx(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, update+` RETURNING row_to_json(tip_entries.*)`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[map[string]any])
}

func (s pgPayoutStore) markPaid(ctx context.Context, m paidMark) ([]map[string]any, error) {
	paid, err := s.change(ctx, `
		UPDATE tip_entries
		SET status = $4, paid_at = now(), paid_by_id = NULLIF($5, ''), payout_id = $6,
		    payout_method = $7, payout_journal_id = NULLIF($8, ''), updated_at = now(), updated_by_id = NULLIF($5, '')
		WHERE tenant_id = $1::uuid AND company_id = $2 AND id = ANY($3::text[])`,
		m.TenantID, m.CompanyID, m.IDs, tipstypes.StatusPaid, m.PaidBy, m.PayoutID, m.Method, m.JournalID)
	if err == nil && len(paid) != len(m.IDs) {
		err = errors.New("not every locked tip entry was marked paid")
	}
	return paid, err
}

func (s pgPayoutStore) setPayoutJournal(ctx context.Context, tenantID, companyID, payoutID, journalID string) ([]map[string]any, error) {
	return s.change(ctx, `
		UPDATE tip_entries
		SET payout_journal_id = $4, updated_at = now()
		WHERE tenant_id = $1::uuid AND company_id = $2 AND payout_id = $3
		  AND status = $5 AND payout_journal_id IS NULL`,
		tenantID, companyID, payoutID, journalID, tipstypes.StatusPaid)
}
