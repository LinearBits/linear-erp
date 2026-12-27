package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel/attribute"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	customertypes "github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type PostgresRepository struct {
	*postgres.BaseRepository[customertypes.Customer]
	postgres.RepoBase
}

func NewRepository(pool db.Pool) *PostgresRepository {
	return &PostgresRepository{
		BaseRepository: postgres.NewBaseRepository[customertypes.Customer](pool, "customers"),
		RepoBase:       postgres.RepoBase{Pool: pool},
	}
}

func (r *PostgresRepository) BulkCreate(ctx context.Context, items []customertypes.Customer) error {
	return r.BaseRepository.BulkCreate(ctx, items)
}

func (r *PostgresRepository) BulkUpdate(ctx context.Context, items []customertypes.Customer) error {
	return r.BaseRepository.BulkUpdate(ctx, items)
}

func (r *PostgresRepository) GetByPhone(
	ctx context.Context,
	tenantID, companyID, phone string,
) (*customertypes.Customer, error) {
	return r.lookupCustomer(ctx, tenantID, companyID, "phone", customertypes.NormalizePhone(phone), "GetByPhone")
}

func (r *PostgresRepository) GetByEmail(
	ctx context.Context,
	tenantID, companyID, email string,
) (*customertypes.Customer, error) {
	return r.lookupCustomer(ctx, tenantID, companyID, "email", email, "GetByEmail")
}

func (r *PostgresRepository) lookupCustomer(
	ctx context.Context,
	tenantID, companyID, field, value, operation string,
) (*customertypes.Customer, error) {
	ctx = r.ReadCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	ctx, span := observability.StartSpan(ctx, "db."+operation)
	span.SetAttributes(attribute.String("db.entity", "Customer"), attribute.String("db.operation", operation))
	defer span.End()
	return r.getOne(ctx, tenantID, companyID, field, value)
}

func positivePageLimit(limit, fallback int32) int32 {
	if limit <= 0 {
		return fallback
	}
	return limit
}

func (r *PostgresRepository) SearchCustomers(
	ctx context.Context,
	tenantID, companyID, query string,
	options store.QueryOptions,
) (customertypes.ListResult[customertypes.Customer], error) {
	ctx = r.ReadCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return customertypes.ListResult[customertypes.Customer]{}, err
	}
	ctx, span := observability.StartSpan(ctx, "db.SearchCustomers")
	span.SetAttributes(attribute.String("db.entity", "Customer"), attribute.String("db.operation", "SearchCustomers"))
	defer span.End()
	limit := positivePageLimit(options.Pagination.Limit, 100)
	offset := options.Pagination.Offset
	items, total, err := postgres.ScanListJSON[customertypes.Customer](ctx, r.Querier(ctx), postgres.ListJSONOpts{
		Table:    "customers",
		WhereSQL: "tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL AND (full_name ILIKE '%' || $3 || '%' OR email ILIKE '%' || $3 || '%' OR phone ILIKE '%' || $3 || '%')",
		// The search text is literal: % and _ in it are not wildcards.
		Args:    []any{tenantID, companyID, strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(query)},
		OrderBy: "created_at DESC",
		Limit:   int(limit),
		Offset:  int(offset),
	})
	if err != nil {
		logging.LogErrorEvent(ctx, "db.customer.search.failed", err)
		return customertypes.ListResult[customertypes.Customer]{}, err
	}
	return customertypes.ListResult[customertypes.Customer]{Items: items, Total: total}, nil
}

func (r *PostgresRepository) GetCustomerBalance(
	ctx context.Context,
	tenantID, companyID, customerID string,
) (float64, error) {
	ctx = r.ReadCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return 0, err
	}
	ctx, span := observability.StartSpan(ctx, "db.GetCustomerBalance")
	span.SetAttributes(
		attribute.String("db.entity", "Customer"),
		attribute.String("db.operation", "GetCustomerBalance"),
	)
	defer span.End()
	var bal float64
	q := r.Querier(ctx)
	err := q.QueryRow(ctx, "SELECT COALESCE(account_balance,0) FROM customers WHERE tenant_id=$1 AND company_id=$2 AND id=$3 AND deleted_at IS NULL", tenantID, companyID, customerID).
		Scan(&bal)
	if err != nil {
		logging.LogErrorEvent(ctx, "db.customer.get_balance.failed", err)
	}
	return bal, err
}

// AdjustStoreCredit atomically moves store_credit_balance by delta and returns
// the balance before and after. A debit never takes it below zero
// (InsufficientBalance). The row lock of the UPDATE serializes concurrent
// redemptions of the same customer.
func (r *PostgresRepository) AdjustStoreCredit(
	ctx context.Context,
	tenantID, companyID, customerID string,
	delta float64,
) (before, after float64, err error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return 0, 0, err
	}
	ctx, span := observability.StartSpan(ctx, "db.AdjustStoreCredit")
	span.SetAttributes(attribute.String("db.entity", "Customer"), attribute.String("db.operation", "AdjustStoreCredit"))
	defer span.End()
	q := r.Querier(ctx)
	err = q.QueryRow(ctx,
		`UPDATE customers SET store_credit_balance = COALESCE(store_credit_balance, 0) + $1::numeric, updated_at = NOW()
		 WHERE tenant_id = $2 AND company_id = $3 AND id = $4 AND deleted_at IS NULL
		   AND COALESCE(store_credit_balance, 0) + $1::numeric >= 0
		 RETURNING COALESCE(store_credit_balance, 0) - $1::numeric, COALESCE(store_credit_balance, 0)`,
		delta, tenantID, companyID, customerID).Scan(&before, &after)
	if err == nil {
		return before, after, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		logging.LogErrorEvent(ctx, "db.customer.adjust_store_credit.failed", err)
		return 0, 0, apperr.Wrap("customers.adjust_store_credit", err)
	}
	var current float64
	if lerr := q.QueryRow(ctx,
		`SELECT COALESCE(store_credit_balance, 0) FROM customers WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND deleted_at IS NULL`,
		tenantID, companyID, customerID).Scan(&current); lerr != nil {
		if errors.Is(lerr, pgx.ErrNoRows) {
			return 0, 0, apperr.NotFound("Customer", customerID)
		}
		return 0, 0, apperr.Wrap("customers.adjust_store_credit.read", lerr)
	}
	return current, current, apperr.InsufficientBalance(fmt.Sprintf(
		"insufficient store credit: %s available, %s requested", money.ExactText(current), money.ExactText(-delta)))
}

// AcquireCreditIdempotencyLock takes a transaction-scoped advisory lock keyed on
// the (tenant, company, reference) idempotency tuple. Concurrent credits for the
// same reference block here until the holder's transaction commits/rolls back,
// so the in-tx FindTransactionByReference pre-check becomes authoritative and a
// duplicate can never double-increment the balance. Must run on the tx-aware
// querier (it joins the caller's transaction so the lock auto-releases on commit).
func (r *PostgresRepository) AcquireCreditIdempotencyLock(
	ctx context.Context,
	tenantID, companyID, refType, refID string,
) error {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return apperr.Wrap("customer acquire credit idempotency lock resolve scope", err)
	}
	key := tenantID + "|" + companyID + "|" + refType + "|" + refID
	_, err := r.Querier(ctx).Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, key)
	if err != nil {
		return apperr.Wrap("customer acquire credit idempotency lock", err)
	}
	return nil
}

// getOne looks up a customer by a single field. field must be one of "phone" or "email" (allowlist).
func (r *PostgresRepository) getOne(
	ctx context.Context,
	tenantID, companyID, field, value string,
) (*customertypes.Customer, error) {
	var q string
	switch field {
	case "phone", "email":
		q = "SELECT row_to_json(t) FROM customers t WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL AND " + field + " = $3 LIMIT 1"
	default:
		return nil, fmt.Errorf("customer getOne: invalid field %q (allowed: phone, email)", field)
	}
	var raw []byte
	if err := r.Querier(ctx).QueryRow(ctx, q, tenantID, companyID, value).Scan(&raw); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("Customer", value)
		}
		return nil, apperr.Wrap("customers.get_one", err)
	}
	var out customertypes.Customer
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, apperr.Wrap("customers.get_one.unmarshal", err)
	}
	return &out, nil
}

func (r *PostgresRepository) CreateTransaction(ctx context.Context, tx *customertypes.CustomerTransaction) error {
	if err := r.ResolveScope(ctx, &tx.TenantID, &tx.CompanyID); err != nil {
		return apperr.Wrap("customer create transaction resolve scope", err)
	}
	ctx, span := observability.StartSpan(ctx, "db.CreateTransaction")
	span.SetAttributes(
		attribute.String("db.entity", "CustomerTransaction"),
		attribute.String("db.operation", "CreateTransaction"),
	)
	defer span.End()
	raw, err := json.Marshal(tx)
	if err != nil {
		return apperr.Wrap("customer create transaction marshal", err)
	}
	// Typed columns feed every list/filter (the customer's history, void
	// reversals); raw_payload keeps the reference the idempotency index covers.
	_, err = r.Querier(ctx).Exec(ctx, `
		INSERT INTO customer_transactions
			(id, tenant_id, company_id, raw_payload, customer_id, transaction_type, reference_type, reference_id,
			 payment_method, performed_by, amount, balance_after, notes, transaction_date)
		VALUES ($1,$2,$3,$4::jsonb,$5,$6,NULLIF($7,''),NULLIF($8,''),NULLIF($9,''),NULLIF($10,''),$11,$12,NULLIF($13,''),NOW())`,
		tx.ID, tx.TenantID, tx.CompanyID, string(raw), tx.CustomerID, tx.TransactionType, tx.ReferenceType, tx.ReferenceID,
		tx.PaymentMethod, tx.PerformedBy, tx.Amount, tx.BalanceAfter, tx.Notes)
	if err != nil {
		return apperr.Wrap("customer create transaction", err)
	}
	return nil
}

// FindTransactionByReference returns a ledger row matching reference_type/id in raw_payload.
func (r *PostgresRepository) FindTransactionByReference(
	ctx context.Context,
	tenantID, companyID, referenceType, referenceID string,
) (*customertypes.CustomerTransaction, error) {
	ctx = r.ReadCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	if referenceType == "" || referenceID == "" {
		return nil, nil
	}
	ctx, span := observability.StartSpan(ctx, "db.FindTransactionByReference")
	defer span.End()
	var id string
	var raw []byte
	err := r.Querier(ctx).QueryRow(ctx, `
		SELECT id, raw_payload FROM customer_transactions
		WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
		  AND raw_payload->>'reference_type' = $3
		  AND raw_payload->>'reference_id' = $4
		ORDER BY created_at DESC
		LIMIT 1`, tenantID, companyID, referenceType, referenceID).Scan(&id, &raw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperr.Wrap("customers.find_transaction_by_reference", err)
	}
	var out customertypes.CustomerTransaction
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, apperr.Wrap("customers.find_transaction_by_reference.unmarshal", err)
	}
	out.ID = id
	return &out, nil
}

// CreateInteraction persists a new CRM touchpoint.
func (r *PostgresRepository) CreateInteraction(ctx context.Context, i *customertypes.CustomerInteraction) error {
	if err := r.ResolveScope(ctx, &i.TenantID, &i.CompanyID); err != nil {
		return apperr.Wrap("customer create interaction resolve scope", err)
	}
	ctx, span := observability.StartSpan(ctx, "db.CreateInteraction")
	span.SetAttributes(attribute.String("db.entity", "CustomerInteraction"), attribute.String("db.operation", "create"))
	defer span.End()
	if i.ID == "" {
		i.ID = uuid.NewString()
	}
	meta, err := json.Marshal(i.Metadata)
	if err != nil {
		return apperr.Wrap("customer create interaction marshal", err)
	}
	_, err = r.Querier(ctx).Exec(ctx, `
		INSERT INTO customer_interactions
			(id, tenant_id, company_id, entity_type, entity_id, channel, direction,
			 subject, body, outcome, follow_up_at, performed_by, performed_by_name,
			 shared_with_customer, metadata, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15::jsonb,NOW(),NOW())`,
		i.ID, i.TenantID, i.CompanyID, i.EntityType, i.EntityID, i.Channel, i.Direction,
		i.Subject, i.Body, i.Outcome, i.FollowUpAt, i.PerformedBy, i.PerformedByName,
		i.SharedWithCustomer, string(meta))
	if err != nil {
		logging.LogErrorEvent(ctx, "db.customer.create_interaction.failed", err)
		return apperr.Wrap("customer create interaction", err)
	}
	return nil
}

// ListInteractions returns interactions for the given entity, newest first.
func (r *PostgresRepository) ListInteractions(
	ctx context.Context,
	tenantID, companyID, entityType, entityID string,
	opts store.QueryOptions,
) (customertypes.ListResult[customertypes.CustomerInteraction], error) {
	ctx = r.ReadCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return customertypes.ListResult[customertypes.CustomerInteraction]{}, err
	}
	ctx, span := observability.StartSpan(ctx, "db.ListInteractions")
	span.SetAttributes(attribute.String("db.entity", "CustomerInteraction"), attribute.String("db.operation", "list"))
	defer span.End()
	limit := positivePageLimit(opts.Pagination.Limit, 50)
	offset := opts.Pagination.Offset
	items, total, err := postgres.ScanListJSON[customertypes.CustomerInteraction](ctx, r.Querier(ctx), postgres.ListJSONOpts{
		Table:    "customer_interactions",
		WhereSQL: "tenant_id=$1 AND company_id=$2 AND entity_type=$3 AND entity_id=$4 AND deleted_at IS NULL",
		Args:     []any{tenantID, companyID, entityType, entityID},
		OrderBy:  "created_at DESC",
		Limit:    int(limit),
		Offset:   int(offset),
	})
	if err != nil {
		logging.LogErrorEvent(ctx, "db.customer.list_interactions.failed", err)
		return customertypes.ListResult[customertypes.CustomerInteraction]{}, err
	}
	return customertypes.ListResult[customertypes.CustomerInteraction]{Items: items, Total: total}, nil
}

// CollectionContacts implements CustomerRepository.
func (r *PostgresRepository) CollectionContacts(ctx context.Context, tenantID, companyID string, customerIDs []string, perCustomer int) ([]customertypes.CustomerInteraction, error) {
	ctx = r.ReadCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT c.entity_id, c.channel, c.collection_outcome, to_char(c.promised_date, 'YYYY-MM-DD'),
			COALESCE(c.body, ''), COALESCE(c.performed_by_name, ''), c.created_at
		FROM (
			SELECT i.*, row_number() OVER (PARTITION BY i.entity_id ORDER BY i.created_at DESC, i.id) AS place
			FROM customer_interactions i
			WHERE i.tenant_id = $1::uuid AND i.company_id = $2 AND i.entity_type = 'customer' AND i.entity_id = ANY($3::text[])
				AND i.collection_outcome IS NOT NULL AND i.deleted_at IS NULL
		) c
		WHERE c.place <= $4
		ORDER BY c.created_at DESC, c.id`, tenantID, companyID, customerIDs, perCustomer)
	if err != nil {
		return nil, apperr.Wrap("list contacts about late payment", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (customertypes.CustomerInteraction, error) {
		var c customertypes.CustomerInteraction
		err := row.Scan(&c.EntityID, &c.Channel, &c.CollectionOutcome, &c.PromisedDate, &c.Body, &c.PerformedByName, &c.CreatedAt)
		return c, err
	})
}

// DeleteInteraction soft-deletes a single interaction.
func (r *PostgresRepository) DeleteInteraction(ctx context.Context, tenantID, companyID, id string) error {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return apperr.Wrap("customer delete interaction resolve scope", err)
	}
	ctx, span := observability.StartSpan(ctx, "db.DeleteInteraction")
	span.SetAttributes(attribute.String("db.entity", "CustomerInteraction"), attribute.String("db.operation", "delete"))
	defer span.End()
	_, err := r.Querier(ctx).Exec(ctx,
		`UPDATE customer_interactions SET deleted_at=NOW(),updated_at=NOW() WHERE tenant_id=$1 AND company_id=$2 AND id=$3 AND deleted_at IS NULL`,
		tenantID, companyID, id)
	if err != nil {
		logging.LogErrorEvent(ctx, "db.customer.delete_interaction.failed", err)
		return apperr.Wrap("customer delete interaction", err)
	}
	return nil
}

// CustomerPageOpen reports whether the company's customer page is open.
func (r *PostgresRepository) CustomerPageOpen(ctx context.Context) (bool, error) {
	scope := tenant.FromContext(ctx)
	var open bool
	err := db.Querier(ctx, r.Pool).QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM customer_pages WHERE tenant_id = $1 AND company_id = $2 AND is_open)`,
		scope.TenantID, scope.CompanyID).Scan(&open)
	return open, err
}
