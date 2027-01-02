package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/refguard"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type postgresRepository struct {
	postgres.RepoBase
}

func NewRepository(pool db.Pool) types.Repository {
	return &postgresRepository{RepoBase: postgres.RepoBase{Pool: pool}}
}

const giftCardActiveFilter = `deleted_at IS NULL AND COALESCE(archived, FALSE) = FALSE`

// GetByCode finds a card by its number as typed, else in upper case (numbers
// are stored upper case; one saved before that may still be mixed case).
func (r *postgresRepository) GetByCode(ctx context.Context, tenantID, companyID, code string) (*types.GiftCard, error) {
	code = strings.TrimSpace(code)
	card, err := r.getByExactCode(ctx, tenantID, companyID, code)
	if err != nil || card != nil || strings.ToUpper(code) == code {
		return card, err
	}
	return r.getByExactCode(ctx, tenantID, companyID, strings.ToUpper(code))
}

func (r *postgresRepository) getByExactCode(ctx context.Context, tenantID, companyID, code string) (*types.GiftCard, error) {
	ctx = r.ReadCtx(ctx)
	// card_number is unique per company (idx_gift_cards_code_company_unique).
	query := `
		SELECT id, tenant_id, company_id, created_at, updated_at,
		       card_number,
		       COALESCE(initial_balance, balance, 0),
		       COALESCE(balance, 0),
		       currency,
		       status,
		       expiry_date,
		       COALESCE(customer_id, '') AS customer_id
		FROM gift_cards
		WHERE tenant_id = $1 AND company_id = $2 AND card_number = $3 AND ` + giftCardActiveFilter + `
		ORDER BY created_at DESC
		LIMIT 1`
	var c types.GiftCard
	var expiresAt *time.Time
	err := r.Querier(ctx).QueryRow(ctx, query, tenantID, companyID, code).Scan(
		&c.ID, &c.TenantID, &c.CompanyID, &c.CreatedAt, &c.UpdatedAt,
		&c.Code, &c.InitialBalance, &c.CurrentBalance, &c.Currency, &c.Status, &expiresAt, &c.CustomerID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	c.ExpiresAt = expiresAt
	return &c, nil
}

func (r *postgresRepository) CodeInUse(ctx context.Context, tenantID, companyID, code string) (bool, error) {
	ctx = r.ReadCtx(ctx)
	code = strings.TrimSpace(code)
	upper := strings.ToUpper(code)
	var exists bool
	err := r.Querier(ctx).QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM gift_cards
			WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
			  AND (card_number = $3 OR card_number = $4)
		)`, tenantID, companyID, code, upper).Scan(&exists)
	return exists, err
}

func (r *postgresRepository) GetByID(ctx context.Context, tenantID, cardID string) (*types.GiftCard, error) {
	ctx = r.ReadCtx(ctx)
	companyID := giftCardCompanyID(ctx)
	query := `
		SELECT id, tenant_id, company_id, created_at, updated_at,
		       card_number,
		       COALESCE(initial_balance, balance, 0),
		       COALESCE(balance, 0),
		       currency,
		       status,
		       expiry_date,
		       COALESCE(customer_id, '') AS customer_id
		FROM gift_cards
		WHERE tenant_id = $1 AND ($2 = '' OR company_id = $2) AND id = $3 AND ` + giftCardActiveFilter
	var c types.GiftCard
	var expiresAt *time.Time
	err := r.Querier(ctx).QueryRow(ctx, query, tenantID, companyID, cardID).Scan(
		&c.ID, &c.TenantID, &c.CompanyID, &c.CreatedAt, &c.UpdatedAt,
		&c.Code, &c.InitialBalance, &c.CurrentBalance, &c.Currency, &c.Status, &expiresAt, &c.CustomerID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	c.ExpiresAt = expiresAt
	return &c, nil
}

// checkCardCustomer checks the card's customer, who lives in another suite,
// against the decoupled key (refguard), as the database did.
func checkCardCustomer(ctx context.Context, q refguard.Querier, card *types.GiftCard) error {
	if strings.TrimSpace(card.CustomerID) == "" {
		return nil
	}
	return refguard.Default().CheckWrite(ctx, q, "gift_cards", map[string]any{
		"tenant_id": card.TenantID, "company_id": card.CompanyID, "customer_id": card.CustomerID,
	})
}

func (r *postgresRepository) Create(ctx context.Context, card *types.GiftCard) error {
	if card == nil {
		return fmt.Errorf("gift card must not be nil")
	}
	if err := checkCardCustomer(ctx, r.Querier(ctx), card); err != nil {
		return err
	}
	query := `
		INSERT INTO gift_cards (
			id, tenant_id, company_id, created_at, updated_at,
			card_number, initial_balance, balance, status, expiry_date, customer_id, issued_by,
			currency, issued_date, created_by_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NULLIF($11, ''), NULLIF($12, ''), NULLIF($13, ''), $14, NULLIF($12, ''))
	`
	issuedAt := card.IssuedAt
	if issuedAt == nil {
		issuedAt = &card.CreatedAt
	}
	issuedBy := card.IssuedBy
	if issuedBy == "" {
		issuedBy = card.CreatedBy
	}
	_, err := r.Querier(ctx).Exec(ctx, query,
		card.ID, card.TenantID, card.CompanyID, card.CreatedAt, card.UpdatedAt,
		card.Code, card.InitialBalance, card.CurrentBalance, card.Status, card.ExpiresAt, card.CustomerID, issuedBy,
		strings.ToUpper(strings.TrimSpace(card.Currency)), issuedAt,
	)
	return err
}

func (r *postgresRepository) MarkExpired(ctx context.Context, tenantID, cardID string, expiryCutoff time.Time) (bool, error) {
	companyID := giftCardCompanyID(ctx)
	if companyID == "" {
		return false, types.ErrChargeNotApplied
	}
	tag, err := r.Querier(ctx).Exec(ctx, `
		UPDATE gift_cards SET status = 'EXPIRED', updated_at = NOW(), version = COALESCE(version, 0) + 1
		WHERE id = $1 AND tenant_id = $2 AND company_id = $3
		  AND `+giftCardActiveFilter+`
		  AND expiry_date IS NOT NULL AND expiry_date <= $4
		  AND UPPER(TRIM(COALESCE(status, ''))) IN ('ACTIVE', 'EXHAUSTED')`, cardID, tenantID, companyID, expiryCutoff)
	return tag.RowsAffected() > 0, err
}

func giftCardCompanyID(ctx context.Context) string {
	return strings.TrimSpace(tenant.FromContext(ctx).CompanyID)
}

func (r *postgresRepository) ChargeAtomic(ctx context.Context, tenantID, cardID string, amount float64, expiryCutoff time.Time) (float64, string, error) {
	companyID := giftCardCompanyID(ctx)
	if companyID == "" {
		return 0, "", types.ErrChargeNotApplied
	}
	query := `
		UPDATE gift_cards SET
			balance = balance - $1,
			status = CASE WHEN balance - $1 <= 0 THEN 'EXHAUSTED' ELSE status END,
			updated_at = $2,
			version = COALESCE(version, 0) + 1
		WHERE id = $3 AND tenant_id = $4 AND company_id = $5
		  AND ` + giftCardActiveFilter + `
		  AND UPPER(COALESCE(status, '')) = 'ACTIVE'
		  AND balance >= $1
		  AND (expiry_date IS NULL OR expiry_date > $6)
		RETURNING balance, status
	`
	var newBalance float64
	var newStatus string
	err := r.Querier(ctx).QueryRow(ctx, query, amount, time.Now().UTC(), cardID, tenantID, companyID, expiryCutoff).Scan(&newBalance, &newStatus)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, "", types.ErrChargeNotApplied
		}
		return 0, "", err
	}
	return newBalance, newStatus, nil
}

func (r *postgresRepository) LoadAtomic(ctx context.Context, tenantID, cardID string, amount float64, expiryCutoff time.Time) (float64, string, error) {
	companyID := giftCardCompanyID(ctx)
	if companyID == "" {
		return 0, "", types.ErrLoadNotApplied
	}
	query := `
		UPDATE gift_cards SET
			balance = balance + $1,
			status = 'ACTIVE',
			updated_at = $2,
			version = COALESCE(version, 0) + 1
		WHERE id = $3 AND tenant_id = $4 AND company_id = $5
		  AND ` + giftCardActiveFilter + `
		  AND UPPER(COALESCE(status, '')) IN ('ACTIVE', 'EXHAUSTED')
		  AND (expiry_date IS NULL OR expiry_date > $6)
		RETURNING balance, status
	`
	var newBalance float64
	var newStatus string
	err := r.Querier(ctx).QueryRow(ctx, query, amount, time.Now().UTC(), cardID, tenantID, companyID, expiryCutoff).Scan(&newBalance, &newStatus)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, "", types.ErrLoadNotApplied
		}
		return 0, "", err
	}
	return newBalance, newStatus, nil
}

func (r *postgresRepository) FindLedgerByReference(ctx context.Context, tenantID, giftCardID, transactionType, referenceType, referenceID string) (*types.GiftCardLedger, error) {
	ctx = r.ReadCtx(ctx)
	if referenceType == "" || referenceID == "" {
		return nil, nil
	}
	query := `
		SELECT id, tenant_id, company_id, created_at, updated_at,
		       gift_card_id, transaction_type, amount, balance_after, reference_type, reference_id,
		       COALESCE(description, ''), COALESCE(raw_payload->>'funding_request_hash', '')
		FROM gift_card_transactions
		WHERE tenant_id = $1 AND gift_card_id = $2 AND transaction_type = $3
		  AND reference_type = $4 AND reference_id = $5 AND deleted_at IS NULL
		LIMIT 1
	`
	var l types.GiftCardLedger
	err := r.Querier(ctx).QueryRow(ctx, query, tenantID, giftCardID, transactionType, referenceType, referenceID).Scan(
		&l.ID, &l.TenantID, &l.CompanyID, &l.CreatedAt, &l.UpdatedAt,
		&l.GiftCardID, &l.TransactionType, &l.Amount, &l.BalanceAfter, &l.ReferenceType, &l.ReferenceID, &l.Notes, &l.FundingRequestHash,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &l, nil
}

func (r *postgresRepository) AddLedgerEntry(ctx context.Context, entry *types.GiftCardLedger) error {
	if entry == nil {
		return fmt.Errorf("ledger entry must not be nil")
	}
	query := `
		INSERT INTO gift_card_transactions (
			id, tenant_id, company_id, created_at, updated_at,
			gift_card_id, transaction_type, amount, balance_after, reference_type, reference_id, description, raw_payload
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12,
		          CASE WHEN $13::text = '' THEN '{}'::jsonb ELSE jsonb_build_object('funding_request_hash', $13::text) END)
	`
	_, err := r.Querier(ctx).Exec(ctx, query,
		entry.ID, entry.TenantID, entry.CompanyID, entry.CreatedAt, entry.UpdatedAt,
		entry.GiftCardID, entry.TransactionType, entry.Amount, entry.BalanceAfter, entry.ReferenceType, entry.ReferenceID, entry.Notes, entry.FundingRequestHash,
	)
	return err
}

func (r *postgresRepository) ListRedemptionsForReference(ctx context.Context, tenantID, referenceType, referenceID string) ([]types.GiftCardLedger, error) {
	companyID := giftCardCompanyID(ctx)
	if companyID == "" || strings.TrimSpace(referenceType) == "" || strings.TrimSpace(referenceID) == "" {
		return nil, nil
	}
	query := `
		SELECT id, tenant_id, company_id, created_at, updated_at,
		       gift_card_id, transaction_type, amount, COALESCE(balance_after, 0), reference_type, reference_id, COALESCE(description, '')
		FROM gift_card_transactions
		WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
		  AND transaction_type = 'REDEEM'
		  AND reference_type = $3
		  AND (reference_id = $4 OR starts_with(reference_id, $4 || ':'))
		ORDER BY created_at, id
	`
	rows, err := r.Querier(ctx).Query(ctx, query, tenantID, companyID, referenceType, referenceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []types.GiftCardLedger
	for rows.Next() {
		var l types.GiftCardLedger
		if err := rows.Scan(
			&l.ID, &l.TenantID, &l.CompanyID, &l.CreatedAt, &l.UpdatedAt,
			&l.GiftCardID, &l.TransactionType, &l.Amount, &l.BalanceAfter, &l.ReferenceType, &l.ReferenceID, &l.Notes,
		); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *postgresRepository) RefundAtomic(ctx context.Context, tenantID, cardID string, amount float64, expiryCutoff time.Time) (float64, string, error) {
	companyID := giftCardCompanyID(ctx)
	if companyID == "" {
		return 0, "", types.ErrRefundNotApplied
	}
	query := `
		UPDATE gift_cards SET
			balance = COALESCE(balance, 0) + $1,
			status = CASE WHEN UPPER(COALESCE(status, '')) = 'EXHAUSTED' THEN 'ACTIVE' ELSE status END,
			updated_at = $2,
			version = COALESCE(version, 0) + 1
		WHERE id = $3 AND tenant_id = $4 AND company_id = $5 AND deleted_at IS NULL
		  AND UPPER(COALESCE(status, '')) IN ('ACTIVE', 'EXHAUSTED')
		  AND (expiry_date IS NULL OR expiry_date > $6)
		RETURNING balance, status
	`
	var newBalance float64
	var newStatus string
	err := r.Querier(ctx).QueryRow(ctx, query, amount, time.Now().UTC(), cardID, tenantID, companyID, expiryCutoff).Scan(&newBalance, &newStatus)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, "", types.ErrRefundNotApplied
		}
		return 0, "", err
	}
	return newBalance, newStatus, nil
}

func (r *postgresRepository) LockByIDIncludingArchived(ctx context.Context, tenantID, cardID string) (*types.GiftCard, error) {
	return r.lockCard(ctx, tenantID, giftCardCompanyID(ctx), cardID, false)
}

func (r *postgresRepository) LockByID(ctx context.Context, tenantID, cardID string) (*types.GiftCard, error) {
	companyID := giftCardCompanyID(ctx)
	if companyID == "" {
		return nil, nil
	}
	return r.lockCard(ctx, tenantID, companyID, cardID, true)
}

func (r *postgresRepository) lockCard(ctx context.Context, tenantID, companyID, cardID string, activeOnly bool) (*types.GiftCard, error) {
	filter := `deleted_at IS NULL`
	if activeOnly {
		filter = giftCardActiveFilter
	}
	query := `
		SELECT id, tenant_id, company_id, created_at, updated_at,
		       card_number,
		       COALESCE(initial_balance, balance, 0),
		       COALESCE(balance, 0),
		       currency,
		       status,
		       expiry_date,
		       COALESCE(customer_id, '') AS customer_id
		FROM gift_cards
		WHERE tenant_id = $1 AND ($2 = '' OR company_id = $2) AND id = $3 AND ` + filter + `
		FOR UPDATE`
	var c types.GiftCard
	var expiresAt *time.Time
	err := r.Querier(ctx).QueryRow(ctx, query, tenantID, companyID, cardID).Scan(
		&c.ID, &c.TenantID, &c.CompanyID, &c.CreatedAt, &c.UpdatedAt,
		&c.Code, &c.InitialBalance, &c.CurrentBalance, &c.Currency, &c.Status, &expiresAt, &c.CustomerID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	c.ExpiresAt = expiresAt
	return &c, nil
}

func (r *postgresRepository) LockKey(ctx context.Context, key string) error {
	if db.TxFromContext(ctx) == nil {
		return apperr.Internal("gift card lock requires a transaction", nil)
	}
	_, err := r.Querier(ctx).Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "giftcards:"+key)
	return err
}

func (r *postgresRepository) ListFundingForReference(ctx context.Context, tenantID, referenceType, referenceID string, children bool) ([]types.GiftCardLedger, error) {
	companyID := giftCardCompanyID(ctx)
	if companyID == "" || strings.TrimSpace(referenceType) == "" || strings.TrimSpace(referenceID) == "" {
		return nil, nil
	}
	match := `reference_id = $4`
	if children {
		match = `(reference_id = $4 OR starts_with(reference_id, $4 || ':'))`
	}
	query := `
		SELECT id, tenant_id, company_id, created_at, updated_at,
		       gift_card_id, transaction_type, amount, COALESCE(balance_after, 0), reference_type, reference_id,
		       COALESCE(description, ''), COALESCE(raw_payload->>'funding_request_hash', '')
		FROM gift_card_transactions
		WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
		  AND transaction_type IN ('ISSUE', 'LOAD')
		  AND reference_type = $3
		  AND ` + match + `
		ORDER BY created_at, id
	`
	rows, err := r.Querier(ctx).Query(ctx, query, tenantID, companyID, referenceType, referenceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []types.GiftCardLedger
	for rows.Next() {
		var l types.GiftCardLedger
		if err := rows.Scan(
			&l.ID, &l.TenantID, &l.CompanyID, &l.CreatedAt, &l.UpdatedAt,
			&l.GiftCardID, &l.TransactionType, &l.Amount, &l.BalanceAfter, &l.ReferenceType, &l.ReferenceID, &l.Notes, &l.FundingRequestHash,
		); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *postgresRepository) VoidFundingAtomic(ctx context.Context, tenantID, cardID string, amount float64, cancel bool) (float64, string, error) {
	companyID := giftCardCompanyID(ctx)
	if companyID == "" {
		return 0, "", types.ErrVoidNotApplied
	}
	query := `
		UPDATE gift_cards SET
			balance = COALESCE(balance, 0) - $1,
			status = CASE
				WHEN $6 THEN 'CANCELLED'
				WHEN COALESCE(balance, 0) - $1 <= 0 AND UPPER(COALESCE(status, '')) = 'ACTIVE' THEN 'EXHAUSTED'
				ELSE status
			END,
			updated_at = $2,
			version = COALESCE(version, 0) + 1
		WHERE id = $3 AND tenant_id = $4 AND company_id = $5 AND deleted_at IS NULL
		  AND COALESCE(balance, 0) >= $1
		RETURNING balance, status
	`
	var newBalance float64
	var newStatus string
	err := r.Querier(ctx).QueryRow(ctx, query, amount, time.Now().UTC(), cardID, tenantID, companyID, cancel).Scan(&newBalance, &newStatus)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, "", types.ErrVoidNotApplied
		}
		return 0, "", err
	}
	return newBalance, newStatus, nil
}

func (r *postgresRepository) SetPinHash(ctx context.Context, tenantID, cardID, pinHash string) error {
	companyID := giftCardCompanyID(ctx)
	_, err := r.Querier(ctx).Exec(ctx, `
		INSERT INTO gift_card_pins (gift_card_id, tenant_id, company_id, pin_hash, created_at, updated_at)
		VALUES ($1, $2, NULLIF($3, ''), $4, NOW(), NOW())
		ON CONFLICT (gift_card_id) DO UPDATE SET
			pin_hash = EXCLUDED.pin_hash,
			failed_attempts = 0, first_failed_at = NULL, locked_until = NULL,
			updated_at = NOW()
		WHERE gift_card_pins.tenant_id = EXCLUDED.tenant_id`, cardID, tenantID, companyID, pinHash)
	return err
}

func (r *postgresRepository) LockPinState(ctx context.Context, tenantID, cardID string) (*types.PinState, error) {
	companyID := giftCardCompanyID(ctx)
	if companyID == "" {
		return nil, nil
	}
	var st types.PinState
	err := r.Querier(ctx).QueryRow(ctx, `
		SELECT pin_hash, failed_attempts, first_failed_at, locked_until
		FROM gift_card_pins
		WHERE tenant_id = $1 AND gift_card_id = $2 AND (company_id = $3 OR company_id IS NULL)
		FOR UPDATE`, tenantID, cardID, companyID,
	).Scan(&st.Hash, &st.FailedAttempts, &st.FirstFailedAt, &st.LockedUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &st, nil
}

func (r *postgresRepository) SavePinAttempts(ctx context.Context, tenantID, cardID string, st types.PinState) error {
	_, err := r.Querier(ctx).Exec(ctx, `
		UPDATE gift_card_pins
		SET failed_attempts = $3, first_failed_at = $4, locked_until = $5, updated_at = NOW()
		WHERE tenant_id = $1 AND gift_card_id = $2`,
		tenantID, cardID, st.FailedAttempts, st.FirstFailedAt, st.LockedUntil)
	return err
}

func (r *postgresRepository) CompanyDefaults(ctx context.Context, tenantID, companyID string) (string, *time.Location, error) {
	var currency, timezone string
	err := r.Querier(ctx).QueryRow(ctx, `
		SELECT c.currency, COALESCE(c.timezone, '')
		FROM companies c
		WHERE c.id = $1 AND c.tenant_id = $2`, companyID, tenantID,
	).Scan(&currency, &timezone)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", time.UTC, apperr.NotFound("Company", companyID)
	}
	if err != nil {
		return "", time.UTC, err
	}
	return currency, validitywindow.Location(timezone), nil
}

// HeldBalances implements types.Repository.
func (r *postgresRepository) HeldBalances(ctx context.Context, tenantID, companyID, currency string) ([]types.HeldBalance, error) {
	ctx = r.ReadCtx(ctx)
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT upper(status), expiry_date, SUM(balance)::float8, COUNT(*)
		FROM gift_cards
		WHERE tenant_id = $1 AND company_id = $2 AND `+giftCardActiveFilter+`
		  AND upper(status) IN ('ACTIVE', 'EXPIRED') AND balance > 0
		  AND upper(btrim(currency)) = upper(btrim($3))
		GROUP BY upper(status), expiry_date`, tenantID, companyID, currency)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []types.HeldBalance{}
	for rows.Next() {
		var h types.HeldBalance
		if err := rows.Scan(&h.Status, &h.ExpiresAt, &h.Balance, &h.Cards); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
