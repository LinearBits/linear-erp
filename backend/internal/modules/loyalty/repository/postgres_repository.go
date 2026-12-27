package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/refguard"
)

type postgresRepository struct {
	postgres.RepoBase
	mirror PointsMirror
}

// PointsMirror copies a loyalty account's totals onto its customer
// (customers.loyalty_mirror), in the transaction that changed the account.
type PointsMirror interface {
	MirrorLoyaltyBalance(ctx context.Context, balance plugincaps.CustomerLoyaltyBalance) error
}

// BalanceWatcher is a PointsMirror that also tells whoever acts on a
// customer's points (memberships) that they moved. It cannot fail the change:
// that is already written.
type BalanceWatcher interface {
	BalanceSaved(ctx context.Context, balance plugincaps.CustomerLoyaltyBalance)
}

type rowScanner interface {
	Scan(dest ...any) error
}

const accountEntity = "LoyaltyAccount"

// selectChangedAccountSQL ends a statement whose "acc" CTE changed one account
// and returned it whole: it returns the account's totals, which
// applyAccountChange copies onto the customer, and its row.
const selectChangedAccountSQL = `
		SELECT id, COALESCE(tenant_id::text, ''), COALESCE(company_id, ''), customer_id,
			total_points, total_earned, total_redeemed, COALESCE(tier, ''), to_jsonb(acc)
		FROM acc`

// NewPostgresRepository stores loyalty accounts in pool. loyalty_accounts
// holds the balance; customers.loyalty_points / total_points_earned /
// total_points_redeemed are the read copy customer screens and the POS show,
// which mirror keeps in step (nil: no copy).
func NewPostgresRepository(pool db.Pool, mirror PointsMirror) types.Repository {
	return &postgresRepository{RepoBase: postgres.RepoBase{Pool: pool}, mirror: mirror}
}

// applyAccountChange runs a statement that changes one account, copies the
// account's new totals onto its customer and announces the account, in one
// transaction (the caller's, when ctx carries one). newID is the id the
// account has when the statement made it. It returns the account id and its
// total_points; pgx.ErrNoRows when no account changed.
func (r *postgresRepository) applyAccountChange(ctx context.Context, newID, query string, args ...any) (string, float64, error) {
	var accountID string
	var balance plugincaps.CustomerLoyaltyBalance
	err := postgres.RunInTx(ctx, r.Pool, func(tx pgx.Tx) error {
		var account map[string]any
		if err := tx.QueryRow(ctx, query, args...).Scan(&accountID,
			&balance.TenantID, &balance.CompanyID, &balance.CustomerID,
			&balance.TotalPoints, &balance.TotalEarned, &balance.TotalRedeemed, &balance.Tier, &account,
		); err != nil {
			return err
		}
		ctx := db.ContextWithTx(ctx, tx)
		if r.mirror != nil {
			if err := r.mirror.MirrorLoyaltyBalance(ctx, balance); err != nil {
				return err
			}
		}
		if accountID == newID {
			return crud.PublishCreated(ctx, accountEntity, accountID, account)
		}
		return crud.PublishUpdated(ctx, accountEntity, accountID, nil, account)
	})
	if err != nil {
		return "", 0, err
	}
	if watcher, ok := r.mirror.(BalanceWatcher); ok {
		watcher.BalanceSaved(ctx, balance)
	}
	return accountID, balance.TotalPoints, nil
}

func scanLoyaltyAccount(row rowScanner) (*types.LoyaltyAccount, error) {
	var acc types.LoyaltyAccount
	var createdByID *string
	if err := row.Scan(
		&acc.ID, &acc.TenantID, &acc.CompanyID, &acc.CreatedAt, &acc.UpdatedAt, &createdByID,
		&acc.CustomerID, &acc.Name, &acc.Status, &acc.TotalPoints, &acc.Tier, &acc.TotalEarned, &acc.TotalRedeemed,
	); err != nil {
		return nil, err
	}
	if createdByID != nil {
		acc.CreatedByID = *createdByID
	}
	return &acc, nil
}

func scanLoyaltyLedger(row rowScanner) (*types.LoyaltyLedger, error) {
	var ledger types.LoyaltyLedger
	var createdByID *string
	if err := row.Scan(
		&ledger.ID, &ledger.TenantID, &ledger.CompanyID, &ledger.CreatedAt, &ledger.UpdatedAt, &createdByID,
		&ledger.AccountID, &ledger.CustomerID, &ledger.TransactionType, &ledger.Points, &ledger.BalanceAfter,
		&ledger.ReferenceType, &ledger.ReferenceID, &ledger.Notes, &ledger.TransactionID,
	); err != nil {
		return nil, err
	}
	if createdByID != nil {
		ledger.CreatedByID = *createdByID
	}
	return &ledger, nil
}

func (r *postgresRepository) GetAccount(ctx context.Context, tenantID, companyID, customerID string) (*types.LoyaltyAccount, error) {
	ctx = r.ReadCtx(ctx)
	query := `
		SELECT id, tenant_id, company_id, created_at, updated_at, created_by_id,
		       customer_id, COALESCE(name, ''), status, COALESCE(total_points, 0), COALESCE(tier, ''),
		       COALESCE(total_earned, 0), COALESCE(total_redeemed, 0)
		FROM loyalty_accounts
		WHERE tenant_id = $1 AND company_id = $2 AND customer_id = $3
		  AND voided = FALSE AND archived = FALSE AND customer_id IS NOT NULL
		LIMIT 1
	`
	acc, err := scanLoyaltyAccount(r.Querier(ctx).QueryRow(ctx, query, tenantID, companyID, customerID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil // Not found
		}
		return nil, err
	}
	return acc, nil
}

// CreateAccount idempotently creates the loyalty account for (tenant_id,
// company_id, customer_id). Two concurrent "first awards" for a brand-new customer both
// reach this path (AwardAtomic found no row); the partial unique index
// uq_loyalty_accounts_tenant_company_customer_active (migration 000311) collapses them
// onto a single row via ON CONFLICT, folding the second award's points into the
// existing balance instead of creating a duplicate account that splits points.
// An inactive conflicting account is not credited. Returns the canonical
// account id and resulting total_points for the ledger entry.
func (r *postgresRepository) CreateAccount(ctx context.Context, account *types.LoyaltyAccount) (string, float64, error) {
	// The customer lives in another suite: the decoupled key is checked here
	// (and the customer held until the award commits), as the database did.
	if err := refguard.Default().CheckWrite(ctx, r.Querier(ctx), "loyalty_accounts", map[string]any{
		"tenant_id": account.TenantID, "company_id": account.CompanyID, "customer_id": account.CustomerID,
	}); err != nil {
		return "", 0, err
	}
	query := `
		WITH acc AS (
		INSERT INTO loyalty_accounts (
			id, tenant_id, company_id, created_at, updated_at, created_by_id,
			customer_id, total_points, tier, total_earned, total_redeemed
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (tenant_id, company_id, customer_id) WHERE voided = FALSE AND archived = FALSE AND customer_id IS NOT NULL AND company_id IS NOT NULL
		DO UPDATE SET
			total_points = loyalty_accounts.total_points + EXCLUDED.total_points,
			total_earned = loyalty_accounts.total_earned + EXCLUDED.total_earned,
			updated_at = EXCLUDED.updated_at
		WHERE LOWER(COALESCE(loyalty_accounts.status, 'active')) = 'active'
		RETURNING loyalty_accounts.*
		)` + selectChangedAccountSQL
	id, balance, err := r.applyAccountChange(ctx, account.ID, query,
		account.ID, account.TenantID, account.CompanyID, account.CreatedAt, account.UpdatedAt, account.CreatedByID,
		account.CustomerID, account.TotalPoints, account.Tier, account.TotalEarned, account.TotalRedeemed,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", 0, types.ErrInactiveAccount
		}
		return "", 0, err
	}
	return id, balance, nil
}

func (r *postgresRepository) RedeemAtomic(ctx context.Context, tenantID, companyID, customerID string, points float64) (string, float64, error) {
	// Single conditional UPDATE: deduct only when the account holds enough
	// points. This is atomic at the row level, so two concurrent (or retried)
	// redemptions cannot both succeed against the same balance.
	query := `
		WITH acc AS (
		UPDATE loyalty_accounts SET
			total_points = total_points - $1,
			total_redeemed = total_redeemed + $1,
			updated_at = $2
		WHERE tenant_id = $3 AND company_id = $4 AND customer_id = $5
		  AND voided = FALSE AND archived = FALSE AND customer_id IS NOT NULL
		  AND LOWER(COALESCE(status, 'active')) = 'active'
		  AND total_points >= $1
		RETURNING loyalty_accounts.*
		)` + selectChangedAccountSQL
	accountID, newBalance, err := r.applyAccountChange(ctx, "", query, points, time.Now().UTC(), tenantID, companyID, customerID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", 0, types.ErrRedeemNotApplied
		}
		return "", 0, err
	}
	return accountID, newBalance, nil
}

func (r *postgresRepository) AwardAtomic(ctx context.Context, tenantID, companyID, customerID, newAccountID string, points float64) (string, float64, error) {
	// Atomic conditional credit against an existing account: the increment is
	// computed at the row level (total_points = total_points + $1) so concurrent
	// or retried awards cannot lose updates. Returns ErrRedeemNotApplied (no row
	// matched) so the caller can create the account on first award.
	query := `
		WITH acc AS (
		UPDATE loyalty_accounts SET
			total_points = total_points + $1,
			total_earned = total_earned + $1,
			updated_at = $2
		WHERE tenant_id = $3 AND company_id = $4 AND customer_id = $5
		  AND voided = FALSE AND archived = FALSE AND customer_id IS NOT NULL
		  AND LOWER(COALESCE(status, 'active')) = 'active'
		RETURNING loyalty_accounts.*
		)` + selectChangedAccountSQL
	accountID, newBalance, err := r.applyAccountChange(ctx, "", query, points, time.Now().UTC(), tenantID, companyID, customerID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", 0, types.ErrRedeemNotApplied
		}
		return "", 0, err
	}
	return accountID, newBalance, nil
}

func (r *postgresRepository) RestoreAtomic(ctx context.Context, tenantID, companyID, customerID string, points float64) (string, float64, error) {
	query := `
		WITH acc AS (
		UPDATE loyalty_accounts SET
			total_points = total_points + $1,
			total_earned = total_earned + $1,
			updated_at = $2
		WHERE tenant_id = $3 AND company_id = $4 AND customer_id = $5
		  AND voided = FALSE AND archived = FALSE AND customer_id IS NOT NULL
		RETURNING loyalty_accounts.*
		)` + selectChangedAccountSQL
	accountID, newBalance, err := r.applyAccountChange(ctx, "", query, points, time.Now().UTC(), tenantID, companyID, customerID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", 0, types.ErrRedeemNotApplied
		}
		return "", 0, err
	}
	return accountID, newBalance, nil
}

func (r *postgresRepository) SetTier(ctx context.Context, tenantID, companyID, customerID, tier, tierID string) error {
	query := `
		WITH acc AS (
		UPDATE loyalty_accounts SET
			tier = $1,
			tier_id = NULLIF($2, ''),
			updated_at = $3
		WHERE tenant_id = $4 AND company_id = $5 AND customer_id = $6
		  AND voided = FALSE AND archived = FALSE
		RETURNING loyalty_accounts.*
		)` + selectChangedAccountSQL
	_, _, err := r.applyAccountChange(ctx, "", query, tier, tierID, time.Now().UTC(), tenantID, companyID, customerID)
	return err
}

func (r *postgresRepository) AddLedgerEntry(ctx context.Context, entry *types.LoyaltyLedger) error {
	if err := refguard.Default().CheckWrite(ctx, r.Querier(ctx), "loyalty_ledgers", map[string]any{
		"tenant_id": entry.TenantID, "company_id": entry.CompanyID, "customer_id": entry.CustomerID,
	}); err != nil {
		return err
	}
	query := `
		INSERT INTO loyalty_ledgers (
			id, tenant_id, company_id, created_at, updated_at, created_by_id,
			account_id, customer_id, transaction_type, points, balance_after, reference_type, reference_id, notes, transaction_id
		) VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8, $9, $10, $11, $12, $13, $14, NULLIF($15, ''))
		RETURNING to_jsonb(loyalty_ledgers)
	`
	var row map[string]any
	if err := r.Querier(ctx).QueryRow(ctx, query,
		entry.ID, entry.TenantID, entry.CompanyID, entry.CreatedAt, entry.UpdatedAt, entry.CreatedByID,
		entry.AccountID, entry.CustomerID, entry.TransactionType, entry.Points, entry.BalanceAfter, entry.ReferenceType, entry.ReferenceID, entry.Notes,
		entry.TransactionID,
	).Scan(&row); err != nil {
		return err
	}
	return crud.PublishCreated(ctx, "LoyaltyLedger", entry.ID, row)
}

func (r *postgresRepository) FindLedgerByReference(ctx context.Context, tenantID, companyID, customerID, transactionType, referenceType, referenceID string) (*types.LoyaltyLedger, error) {
	ctx = r.ReadCtx(ctx)
	// Idempotency lookup: a non-empty reference uniquely identifies the logical
	// transaction, so a matching ledger row means the redemption already happened.
	if referenceType == "" || referenceID == "" {
		return nil, nil
	}
	query := `
		SELECT id, tenant_id, company_id, created_at, updated_at, created_by_id,
			COALESCE(account_id, ''), COALESCE(customer_id, ''), COALESCE(transaction_type, ''),
			COALESCE(points, 0), COALESCE(balance_after, 0), COALESCE(reference_type, ''),
			COALESCE(reference_id, ''), COALESCE(notes, ''), COALESCE(transaction_id, '')
		FROM loyalty_ledgers
		WHERE tenant_id = $1 AND company_id = $2 AND customer_id = $3 AND transaction_type = $4
		  AND UPPER(BTRIM(reference_type)) = UPPER(BTRIM($5)) AND BTRIM(reference_id) = BTRIM($6)
		LIMIT 1
	`
	ledger, err := scanLoyaltyLedger(r.Querier(ctx).QueryRow(ctx, query, tenantID, companyID, customerID, transactionType, referenceType, referenceID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return ledger, nil
}

func (r *postgresRepository) SumSalePoints(ctx context.Context, tenantID, companyID, customerID, saleID string) (float64, float64, error) {
	return r.SumDocumentPoints(ctx, tenantID, companyID, customerID, "SALE", saleID)
}

func (r *postgresRepository) SumDocumentPoints(ctx context.Context, tenantID, companyID, customerID, referenceType, referenceID string) (float64, float64, error) {
	query := `
		SELECT
			COALESCE(SUM(ABS(points)) FILTER (WHERE transaction_type = 'EARN'), 0),
			COALESCE(SUM(ABS(points)) FILTER (WHERE transaction_type = 'REDEEM'), 0)
		FROM loyalty_ledgers
		WHERE tenant_id = $1 AND company_id = $2 AND customer_id = $3
		  AND UPPER(BTRIM(reference_type)) = UPPER(BTRIM($4)) AND BTRIM(reference_id) = BTRIM($5)
		  AND COALESCE(voided, FALSE) = FALSE
	`
	var earned, redeemed float64
	if err := r.Querier(ctx).QueryRow(ctx, query, tenantID, companyID, customerID, referenceType, referenceID).Scan(&earned, &redeemed); err != nil {
		return 0, 0, err
	}
	return earned, redeemed, nil
}

func (r *postgresRepository) ReverseAtomic(ctx context.Context, tenantID, companyID, customerID string, earned, redeemed float64) (string, float64, error) {
	query := `
		WITH acc AS (
		UPDATE loyalty_accounts SET
			total_points = GREATEST(total_points - $1 + $2, 0),
			total_earned = GREATEST(total_earned - $1, 0),
			total_redeemed = GREATEST(total_redeemed - $2, 0),
			updated_at = $3
		WHERE tenant_id = $4 AND company_id = $5 AND customer_id = $6
		  AND voided = FALSE AND archived = FALSE AND customer_id IS NOT NULL
		RETURNING loyalty_accounts.*
		)` + selectChangedAccountSQL
	accountID, newBalance, err := r.applyAccountChange(ctx, "", query, earned, redeemed, time.Now().UTC(), tenantID, companyID, customerID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", 0, types.ErrRedeemNotApplied
		}
		return "", 0, err
	}
	return accountID, newBalance, nil
}

// GetAccountForUpdate returns the customer's unarchived account locked for the
// rest of the transaction, or nil when there is none.
func (r *postgresRepository) GetAccountForUpdate(ctx context.Context, tenantID, companyID, customerID string) (*types.LoyaltyAccount, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil, apperr.Internal("loyalty account lock requires a transaction", nil)
	}
	// A void and a first award must also serialize before an account row exists.
	if _, err := tx.Exec(ctx, `
		SELECT pg_advisory_xact_lock(hashtextextended(
			jsonb_build_array('loyalty-account'::text, $1::text, $2::text, $3::text)::text, 0
		))
	`, tenantID, companyID, customerID); err != nil {
		return nil, err
	}
	query := `
		SELECT id, tenant_id, company_id, created_at, updated_at, created_by_id,
		       customer_id, COALESCE(name, ''), status, COALESCE(total_points, 0), COALESCE(tier, ''),
		       COALESCE(total_earned, 0), COALESCE(total_redeemed, 0)
		FROM loyalty_accounts
		WHERE tenant_id = $1 AND company_id = $2 AND customer_id = $3
		  AND voided = FALSE AND archived = FALSE AND customer_id IS NOT NULL
		LIMIT 1
		FOR UPDATE
	`
	acc, err := scanLoyaltyAccount(tx.QueryRow(ctx, query, tenantID, companyID, customerID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return acc, nil
}

func (r *postgresRepository) SumSaleReturnPoints(ctx context.Context, tenantID, companyID, customerID, saleID string) (float64, float64, error) {
	query := `
		SELECT
			GREATEST(
				COALESCE(SUM(ABS(points)) FILTER (WHERE transaction_type = 'RETURN'), 0)
				- COALESCE(SUM(ABS(points)) FILTER (WHERE transaction_type = 'EARN' AND UPPER(BTRIM(reference_type)) = 'CREDIT_NOTE_VOID'), 0),
				0
			),
			COALESCE(SUM(ABS(points)) FILTER (WHERE transaction_type = 'RETURN_RESTORE'), 0)
		FROM loyalty_ledgers
		WHERE tenant_id = $1 AND company_id = $2 AND customer_id = $3
		  AND transaction_type IN ('RETURN', 'RETURN_RESTORE', 'EARN') AND transaction_id = $4
		  AND COALESCE(voided, FALSE) = FALSE
	`
	var reversed, restored float64
	if err := r.Querier(ctx).QueryRow(ctx, query, tenantID, companyID, customerID, saleID).Scan(&reversed, &restored); err != nil {
		return 0, 0, err
	}
	return reversed, restored, nil
}
