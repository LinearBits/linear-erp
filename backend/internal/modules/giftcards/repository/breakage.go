package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
)

// BreakageCandidates implements types.Repository.
func (r *postgresRepository) BreakageCandidates(ctx context.Context, tenantID, companyID string, cutoff time.Time, afterID string, limit int) ([]types.GiftCard, error) {
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT id, tenant_id, company_id, created_at, updated_at,
		       card_number, COALESCE(initial_balance, balance, 0), COALESCE(balance, 0),
		       currency, status, expiry_date, COALESCE(customer_id, '')
		FROM gift_cards
		WHERE tenant_id = $1 AND company_id = $2 AND `+giftCardActiveFilter+`
		  AND balance > 0
		  AND (upper(status) = 'EXPIRED'
		       OR (upper(status) = 'ACTIVE' AND expiry_date IS NOT NULL AND expiry_date <= $3))
		  AND id > $4
		ORDER BY id
		LIMIT $5`, tenantID, companyID, cutoff, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []types.GiftCard{}
	for rows.Next() {
		var c types.GiftCard
		if err := rows.Scan(
			&c.ID, &c.TenantID, &c.CompanyID, &c.CreatedAt, &c.UpdatedAt,
			&c.Code, &c.InitialBalance, &c.CurrentBalance, &c.Currency, &c.Status, &c.ExpiresAt, &c.CustomerID,
		); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ExpireForBreakage implements types.Repository.
func (r *postgresRepository) ExpireForBreakage(ctx context.Context, tenantID, cardID string) error {
	companyID := giftCardCompanyID(ctx)
	if companyID == "" {
		return types.ErrBreakageNotApplied
	}
	tag, err := r.Querier(ctx).Exec(ctx, `
		UPDATE gift_cards SET balance = 0, status = 'EXPIRED', updated_at = $1
		WHERE id = $2 AND tenant_id = $3 AND company_id = $4 AND `+giftCardActiveFilter+`
		  AND balance > 0 AND upper(status) IN ('ACTIVE', 'EXPIRED')`,
		time.Now().UTC(), cardID, tenantID, companyID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return types.ErrBreakageNotApplied
	}
	return nil
}

// OpenBreakage implements types.Repository.
func (r *postgresRepository) OpenBreakage(ctx context.Context, tenantID, cardID string) (*types.GiftCardLedger, error) {
	companyID := giftCardCompanyID(ctx)
	if companyID == "" {
		return nil, nil
	}
	var l types.GiftCardLedger
	err := r.Querier(ctx).QueryRow(ctx, `
		SELECT b.id, b.tenant_id, b.company_id, b.created_at, b.updated_at,
		       b.gift_card_id, b.transaction_type, b.amount, b.balance_after,
		       COALESCE(b.reference_type, ''), COALESCE(b.reference_id, ''), COALESCE(b.description, '')
		FROM gift_card_transactions b
		WHERE b.tenant_id = $1 AND b.company_id = $2 AND b.gift_card_id = $3 AND b.deleted_at IS NULL
		  AND b.transaction_type = $4
		  AND NOT EXISTS (
		      SELECT 1 FROM gift_card_transactions r
		      WHERE r.tenant_id = b.tenant_id AND r.gift_card_id = b.gift_card_id AND r.deleted_at IS NULL
		        AND r.transaction_type = $5 AND r.reference_type = $4 AND r.reference_id = b.id)
		ORDER BY b.created_at DESC, b.id DESC
		LIMIT 1`, tenantID, companyID, cardID, types.LedgerBreakage, types.LedgerBreakageReversal,
	).Scan(&l.ID, &l.TenantID, &l.CompanyID, &l.CreatedAt, &l.UpdatedAt,
		&l.GiftCardID, &l.TransactionType, &l.Amount, &l.BalanceAfter, &l.ReferenceType, &l.ReferenceID, &l.Notes)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &l, nil
}

// ReinstateBreakage implements types.Repository.
func (r *postgresRepository) ReinstateBreakage(ctx context.Context, tenantID, cardID string, amount float64) (float64, error) {
	companyID := giftCardCompanyID(ctx)
	if companyID == "" {
		return 0, types.ErrBreakageNotApplied
	}
	var balance float64
	err := r.Querier(ctx).QueryRow(ctx, `
		UPDATE gift_cards SET balance = COALESCE(balance, 0) + $1, status = 'ACTIVE', updated_at = $2
		WHERE id = $3 AND tenant_id = $4 AND company_id = $5 AND `+giftCardActiveFilter+`
		  AND upper(status) = 'EXPIRED'
		RETURNING balance`, amount, time.Now().UTC(), cardID, tenantID, companyID,
	).Scan(&balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, types.ErrBreakageNotApplied
	}
	return balance, err
}

// RecognizedBreakage implements types.Repository.
func (r *postgresRepository) RecognizedBreakage(ctx context.Context, tenantID, companyID, currency string) (float64, int64, error) {
	ctx = r.ReadCtx(ctx)
	var amount float64
	var cards int64
	err := r.Querier(ctx).QueryRow(ctx, `
		WITH open_breakage AS (
			SELECT b.gift_card_id, -b.amount AS amount
			FROM gift_card_transactions b
			JOIN gift_cards g ON g.id = b.gift_card_id AND g.tenant_id = b.tenant_id
			WHERE b.tenant_id = $1 AND b.company_id = $2 AND b.deleted_at IS NULL
			  AND b.transaction_type = $4
			  AND upper(btrim(g.currency)) = upper(btrim($3))
			  AND NOT EXISTS (
			      SELECT 1 FROM gift_card_transactions r
			      WHERE r.tenant_id = b.tenant_id AND r.gift_card_id = b.gift_card_id AND r.deleted_at IS NULL
			        AND r.transaction_type = $5 AND r.reference_type = $4 AND r.reference_id = b.id))
		SELECT COALESCE(SUM(amount), 0)::float8, COUNT(DISTINCT gift_card_id) FROM open_breakage`,
		tenantID, companyID, currency, types.LedgerBreakage, types.LedgerBreakageReversal,
	).Scan(&amount, &cards)
	return amount, cards, err
}
