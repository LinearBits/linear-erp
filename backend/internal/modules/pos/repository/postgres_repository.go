package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"

	"go.opentelemetry.io/otel/attribute"
)

type PostgresRepository struct {
	*postgres.BaseRepository[types.CashierSession]
	postgres.RepoBase
	// salePayments resolves finance's records of the sale payments (nil: the
	// sales' own payment method and total stand for their tenders).
	salePayments SalePaymentsResolver
}

// NewRepository returns the Postgres types.POSRepository.
func NewRepository(pool db.Pool) *PostgresRepository {
	return &PostgresRepository{
		BaseRepository: postgres.NewBaseRepository[types.CashierSession](pool, "cashier_sessions"),
		RepoBase:       postgres.RepoBase{Pool: pool},
	}
}

// IncrementSessionTotals adds a completed sale to its session: total_sales,
// total_transactions, total_cash, total_card, and mirrors the cash delta onto the
// register's current_balance.
//
// Only an open session takes sales. A closed session has been counted,
// reconciled and snapshotted, so a sale posted against it (or against an id
// that does not resolve) is rejected with a Conflict and the caller's sale
// transaction rolls back, instead of silently rewriting closed EOD totals or
// updating nothing.
//
// ATOMICITY REQUIREMENT: this function issues two separate SQL statements (session UPDATE +
// register UPDATE). Callers MUST invoke it inside a transaction so that a failure on the
// second statement rolls back the first.
func (r *PostgresRepository) IncrementSessionTotals(
	ctx context.Context,
	tenantID, companyID, sessionID string,
	total float64,
	transactionDelta int,
	cashDelta, cardDelta, mobileDelta float64,
) error {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return err
	}
	if err := requireSessionCashTransaction(ctx, cashDelta); err != nil {
		return err
	}
	ctx, span := observability.StartSpan(ctx, "db.IncrementSessionTotals")
	span.SetAttributes(
		attribute.String("db.entity", "CashierSession"),
		attribute.String("db.operation", "IncrementSessionTotals"),
	)
	defer span.End()
	q := r.Querier(ctx)
	tag, err := q.Exec(ctx,
		`UPDATE cashier_sessions SET
			total_sales = COALESCE(total_sales,0) + $1,
			total_transactions = COALESCE(total_transactions,0) + $2,
			total_cash = COALESCE(total_cash,0) + $3,
			total_card = COALESCE(total_card,0) + $4,
			total_mobile = COALESCE(total_mobile,0) + $5,
			updated_at = NOW()
		WHERE tenant_id = $6 AND company_id = $7 AND id = $8
		  AND deleted_at IS NULL AND status = 'open'`,
		total, transactionDelta, cashDelta, cardDelta, mobileDelta, tenantID, companyID, sessionID)
	if err != nil {
		return apperr.Wrap("pos.increment_session_totals.session", err)
	}
	if tag.RowsAffected() == 0 {
		var status string
		switch err := q.QueryRow(ctx,
			`SELECT COALESCE(status, '') FROM cashier_sessions
			WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND deleted_at IS NULL`,
			tenantID, companyID, sessionID).Scan(&status); {
		case errors.Is(err, pgx.ErrNoRows):
			return apperr.NotFound("CashierSession", sessionID)
		case err != nil:
			return apperr.Wrap("pos.increment_session_totals.session_status", err)
		}
		return apperr.Conflict("cashier session is not open").WithDetails(map[string]any{"reason": "session_not_open", "status": status})
	}
	if err := crud.PublishUpdated(rulehooks.Settled(ctx), "CashierSession", sessionID, nil, map[string]any{
		"id": sessionID, "tenant_id": tenantID, "company_id": companyID,
	}); err != nil {
		return apperr.Wrap("pos.increment_session_totals.announce", err)
	}
	return r.incrementSessionRegisterBalance(ctx, tenantID, companyID, sessionID, cashDelta)
}

// AdjustSessionTotalsForVoid reverses a voided sale's contribution to its
// session: total_sales, total_transactions and the cash/card tender rollups
// (cashDelta/cardDelta are negative). A void is represented as "the sale never
// happened", so total_refunds is NOT touched — consumers computing
// total_sales − total_refunds would otherwise subtract a void twice.
//
// Only an open session may be adjusted. A closed session has already been
// counted, reconciled and snapshotted; rewriting it would falsify its EOD
// record and move the closed register's balance while the refund cash actually
// leaves today's drawer. Such a void is rejected (process a return instead).
// A session id that does not resolve is NotFound so the sale void fails.
func (r *PostgresRepository) AdjustSessionTotalsForVoid(
	ctx context.Context,
	tenantID, companyID, sessionID string,
	saleTotal float64,
	cashDelta float64,
	cardDelta float64,
	mobileDelta float64,
) error {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return err
	}
	if err := requireSessionCashTransaction(ctx, cashDelta); err != nil {
		return err
	}
	ctx, span := observability.StartSpan(ctx, "db.AdjustSessionTotalsForVoid")
	span.SetAttributes(
		attribute.String("db.entity", "CashierSession"),
		attribute.String("db.operation", "AdjustSessionTotalsForVoid"),
	)
	defer span.End()
	q := r.Querier(ctx)
	tag, err := q.Exec(ctx,
		`UPDATE cashier_sessions SET
			total_sales = COALESCE(total_sales,0) - $1,
			total_transactions = COALESCE(total_transactions,0) - 1,
			total_cash = COALESCE(total_cash,0) + $5,
			total_card = COALESCE(total_card,0) + $6,
			total_mobile = COALESCE(total_mobile,0) + $7,
			updated_at = NOW()
		WHERE tenant_id = $2 AND company_id = $3 AND id = $4
		  AND deleted_at IS NULL AND status = 'open'
		  AND COALESCE(total_sales,0) >= $1
		  AND COALESCE(total_transactions,0) >= 1
		  AND COALESCE(total_cash,0) + $5 >= 0
		  AND COALESCE(total_card,0) + $6 >= 0
		  AND COALESCE(total_mobile,0) + $7 >= 0`,
		saleTotal, tenantID, companyID, sessionID, cashDelta, cardDelta, mobileDelta)
	if err != nil {
		return apperr.Wrap("pos.adjust_session_totals_for_void.session", err)
	}
	if tag.RowsAffected() == 0 {
		var status string
		lookupErr := q.QueryRow(ctx,
			`SELECT COALESCE(status, '') FROM cashier_sessions
			WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND deleted_at IS NULL`,
			tenantID, companyID, sessionID).Scan(&status)
		if errors.Is(lookupErr, pgx.ErrNoRows) {
			return apperr.NotFound("CashierSession", sessionID)
		}
		if lookupErr != nil {
			return apperr.Wrap("pos.adjust_session_totals_for_void.status", lookupErr)
		}
		if status == "open" {
			return apperr.Conflict("cashier session totals are below the sale being voided").
				WithDetails(map[string]any{"reason": "session_totals_underflow"})
		}
		return apperr.Conflict("the sale belongs to a closed POS session and can no longer be voided; process a return instead").
			WithDetails(map[string]any{"reason": "session_closed"})
	}
	if err := crud.PublishUpdated(rulehooks.Settled(ctx), "CashierSession", sessionID, nil, map[string]any{
		"id": sessionID, "tenant_id": tenantID, "company_id": companyID,
	}); err != nil {
		return apperr.Wrap("pos.adjust_session_totals_for_void.announce", err)
	}
	return r.incrementSessionRegisterBalance(ctx, tenantID, companyID, sessionID, cashDelta)
}

func requireSessionCashTransaction(ctx context.Context, cashDelta float64) error {
	if cashDelta != 0 && db.TxFromContext(ctx) == nil {
		return apperr.Internal("cash session totals require a transaction", nil)
	}
	return nil
}

func (r *PostgresRepository) incrementSessionRegisterBalance(ctx context.Context, tenantID, companyID, sessionID string, cashDelta float64) error {
	if cashDelta == 0 {
		return nil
	}
	tag, err := r.Querier(ctx).Exec(ctx,
		`UPDATE registers SET
			current_balance = COALESCE(current_balance, 0) + $1,
			updated_at = NOW()
		WHERE tenant_id = $2 AND company_id = $3
		  AND deleted_at IS NULL AND status = 'open' AND id = (
			SELECT register_id FROM cashier_sessions
			WHERE tenant_id = $2 AND company_id = $3 AND id = $4 AND deleted_at IS NULL
		)`,
		cashDelta, tenantID, companyID, sessionID)
	if err != nil {
		return apperr.Wrap("pos.increment_session_register_balance", err)
	}
	if tag.RowsAffected() != 1 {
		return apperr.Conflict("cashier session register is unavailable; cash could not be posted").
			WithDetails(map[string]any{"reason": "register_unavailable"})
	}
	if err := crud.PublishUpdated(rulehooks.Settled(ctx), "Register", sessionID, nil, map[string]any{
		"tenant_id": tenantID, "company_id": companyID, "session_id": sessionID,
	}); err != nil {
		return apperr.Wrap("pos.increment_session_register_balance.announce", err)
	}
	return nil
}

// IncrementSessionRefunds adds a return refunded on an open session to its
// total_refunds. A return is paid by the session that is open when it is
// processed, so a closed one is a conflict.
func (r *PostgresRepository) IncrementSessionRefunds(
	ctx context.Context,
	tenantID, companyID, sessionID string,
	amount float64,
) error {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return err
	}
	ctx, span := observability.StartSpan(ctx, "db.IncrementSessionRefunds")
	span.SetAttributes(
		attribute.String("db.entity", "CashierSession"),
		attribute.String("db.operation", "IncrementSessionRefunds"),
	)
	defer span.End()
	tag, err := r.Querier(ctx).Exec(ctx,
		`UPDATE cashier_sessions SET
			total_refunds = COALESCE(total_refunds,0) + $1,
			updated_at = NOW()
		WHERE tenant_id = $2 AND company_id = $3 AND id = $4
		  AND deleted_at IS NULL AND status = 'open'`,
		amount, tenantID, companyID, sessionID)
	if err != nil {
		return apperr.Wrap("pos.increment_session_refunds", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.Conflict("the return's register session is not open").WithDetails(map[string]any{"reason": "session_not_open"})
	}
	if err := crud.PublishUpdated(rulehooks.Settled(ctx), "CashierSession", sessionID, nil, map[string]any{
		"id": sessionID, "tenant_id": tenantID, "company_id": companyID,
	}); err != nil {
		return apperr.Wrap("pos.increment_session_refunds.announce", err)
	}
	return nil
}

// IncrementRegisterBalance atomically adds delta to register.current_balance.
func (r *PostgresRepository) IncrementRegisterBalance(
	ctx context.Context,
	tenantID, companyID, registerID string,
	delta float64,
) error {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return err
	}
	ctx, span := observability.StartSpan(ctx, "db.IncrementRegisterBalance")
	span.SetAttributes(
		attribute.String("db.entity", "Register"),
		attribute.String("db.operation", "IncrementRegisterBalance"),
	)
	defer span.End()
	q := r.Querier(ctx)
	tag, err := q.Exec(ctx,
		`UPDATE registers SET
			current_balance = COALESCE(current_balance, 0) + $1,
			updated_at = NOW()
		WHERE tenant_id = $2 AND company_id = $3 AND id = $4`,
		delta, tenantID, companyID, registerID)
	if err != nil {
		return apperr.Wrap("pos.increment_register_balance", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("Register", registerID)
	}
	if err := crud.PublishUpdated(rulehooks.Settled(ctx), "Register", registerID, nil, map[string]any{
		"id": registerID, "tenant_id": tenantID, "company_id": companyID,
	}); err != nil {
		return apperr.Wrap("pos.increment_register_balance.announce", err)
	}
	return nil
}

// LockSessionStatus row-locks the session inside the caller's transaction so
// concurrent closes serialize, and returns the status seen under the lock.
func (r *PostgresRepository) LockSessionStatus(
	ctx context.Context,
	tenantID, companyID, sessionID string,
) (string, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return "", err
	}
	if db.TxFromContext(ctx) == nil {
		return "", apperr.Internal("LockSessionStatus requires a transaction", nil)
	}
	var status string
	err := r.Querier(ctx).QueryRow(ctx,
		`SELECT COALESCE(status, '') FROM cashier_sessions
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND deleted_at IS NULL
		FOR UPDATE`,
		tenantID, companyID, sessionID).Scan(&status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", apperr.NotFound("CashierSession", sessionID)
		}
		return "", apperr.Wrap("pos.lock_session_status", err)
	}
	return status, nil
}

// ResolveRegisterHome looks a register up by id in the caller's tenant only:
// a terminal paired to another company of the tenant finds its register before
// the session's company is aligned to it.
func (r *PostgresRepository) ResolveRegisterHome(ctx context.Context, registerID string) (string, string, error) {
	tenantID := tenant.FromContext(ctx).TenantID
	if tenantID == "" {
		return "", "", apperr.BadRequest("tenant scope required")
	}
	var homeTenant, homeCompany string
	err := r.Querier(ctx).QueryRow(ctx,
		`SELECT tenant_id::text, COALESCE(company_id::text, '') FROM registers
		WHERE id::text = $1 AND tenant_id::text = $2 AND deleted_at IS NULL`,
		registerID, tenantID).Scan(&homeTenant, &homeCompany)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", apperr.NotFound("register", registerID)
		}
		return "", "", apperr.Wrap("pos.resolve_register_home", err)
	}
	return homeTenant, homeCompany, nil
}
