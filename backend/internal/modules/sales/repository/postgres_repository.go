package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/dbgen"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"go.opentelemetry.io/otel/attribute"
)

type PostgresRepository struct {
	*postgres.BaseRepository[salestypes.Sale]
	postgres.RepoBase
}

// NewRepository returns the sales Postgres repository: sale rows and the
// journal postings queue.
func NewRepository(pool db.Pool) *PostgresRepository {
	return &PostgresRepository{
		BaseRepository: postgres.NewBaseRepository[salestypes.Sale](pool, "sales"),
		RepoBase:       postgres.RepoBase{Pool: pool},
	}
}

func saleInsertArgs(sale *salestypes.Sale, saleRaw []byte) dbgen.CreateSaleIdempotentParams {
	var saleDate pgtype.Timestamptz
	if sale != nil && !sale.CreatedAt.IsZero() {
		_ = saleDate.Scan(sale.CreatedAt.UTC())
	}
	return dbgen.CreateSaleIdempotentParams{
		ID:             sale.ID,
		CompanyID:      postgres.TextOptional(sale.CompanyID),
		TenantID:       postgres.UUIDOptional(sale.TenantID),
		CustomerID:     postgres.TextOptional(sale.CustomerID),
		RegisterID:     postgres.TextOptional(sale.RegisterID),
		SessionID:      postgres.TextOptional(sale.SessionID),
		CashierID:      postgres.TextOptional(sale.CashierID),
		SaleNumber:     postgres.TextOptional(sale.SaleNumber),
		Status:         postgres.TextOptional(sale.Status),
		PaymentMethod:  postgres.TextOptional(sale.PaymentMethod),
		Subtotal:       postgres.NumericFromAmount(sale.Subtotal, money.Decimals(sale.Currency)),
		Tax:            postgres.NumericFromAmount(sale.Tax, money.Decimals(sale.Currency)),
		Discount:       postgres.NumericFromAmount(sale.Discount, money.Decimals(sale.Currency)),
		Total:          postgres.NumericFromAmount(sale.Total, money.Decimals(sale.Currency)),
		SaleDate:       saleDate,
		RawPayload:     saleRaw,
		ExchangeRate:   postgres.NumericOne(),
		IdempotencyKey: postgres.TextOptional(sale.IdempotencyKey),
	}
}

func (r *PostgresRepository) CreateSaleWithItems(ctx context.Context, sale *salestypes.Sale, items []salestypes.SaleItem) error {
	if err := r.ResolveScope(ctx, &sale.TenantID, &sale.CompanyID); err != nil {
		return err
	}
	for i := range items {
		items[i].TenantID, items[i].CompanyID = sale.TenantID, sale.CompanyID
	}

	ctx, span := observability.StartSpan(ctx, "db.CreateSaleWithItems")
	span.SetAttributes(attribute.String("db.entity", "Sale"), attribute.String("db.operation", "CreateSaleWithItems"))
	defer span.End()
	saleRaw, err := json.Marshal(sale)
	if err != nil {
		return fmt.Errorf("marshal sale: %w", err)
	}
	itemRaws := make([]string, len(items))
	for i := range items {
		raw, err := json.Marshal(items[i])
		if err != nil {
			return fmt.Errorf("marshal sale item %d: %w", i, err)
		}
		itemRaws[i] = string(raw)
	}
	return postgres.RunInTx(ctx, r.Pool, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		createdSale, err := q.CreateSaleIdempotent(ctx, saleInsertArgs(sale, saleRaw))
		if errors.Is(err, pgx.ErrNoRows) {
			// The checkout holds the idempotency-key lock and looked this key up
			// first, so a conflict here means another path wrote the row: never
			// carry on and apply the sale's effects a second time.
			return apperr.Conflict("a sale with this idempotency key already exists")
		}
		if err != nil {
			return fmt.Errorf("insert sale headers: %w", err)
		}

		// Update the sale ID to the inserted one (in case it differs)
		sale.ID = createdSale.ID
		sale.CreatedAt = createdSale.CreatedAt.Time

		if _, err := tx.Exec(ctx, `
UPDATE sales
SET customer_name = NULLIF($1, ''),
    cashier_name = NULLIF($2, ''),
    invoice_number = COALESCE(NULLIF($3, ''), invoice_number),
    amount_received = COALESCE(amount_received, $4),
    change_given = COALESCE(change_given, $5),
    created_by = COALESCE(NULLIF($9, ''), created_by),
    request_hash = NULLIF($10, ''),
    order_type = NULLIF($11, ''),
    sales_rep_id = NULLIF($12, ''),
    updated_at = NOW()
WHERE id = $6 AND tenant_id = $7 AND company_id = $8
`, sale.CustomerName, sale.CashierName, sale.SaleNumber, sale.AmountReceived, sale.ChangeGiven, sale.ID, sale.TenantID, sale.CompanyID, sale.CreatedBy, sale.RequestHash, sale.OrderType, sale.SalesRepID); err != nil {
			return fmt.Errorf("persist sale display columns: %w", err)
		}
		if len(sale.Items) > 0 {
			if _, err := tx.Exec(ctx, `
UPDATE sales
SET items = $1::jsonb, updated_at = NOW()
WHERE id = $2 AND tenant_id = $3 AND company_id = $4
`, []byte(sale.Items), sale.ID, sale.TenantID, sale.CompanyID); err != nil {
				return fmt.Errorf("persist sale items snapshot: %w", err)
			}
		}
		if len(sale.AppliedPromotions) > 0 && string(sale.AppliedPromotions) != "null" {
			if _, err := tx.Exec(ctx, `
UPDATE sales
SET applied_promotions = $1::jsonb, updated_at = NOW()
WHERE id = $2 AND tenant_id = $3 AND company_id = $4
`, []byte(sale.AppliedPromotions), sale.ID, sale.TenantID, sale.CompanyID); err != nil {
				return fmt.Errorf("persist sale applied promotions: %w", err)
			}
		}
		batch := &pgx.Batch{}
		for i := range items {
			productID := any(nil)
			if strings.TrimSpace(items[i].ProductID) != "" {
				productID = items[i].ProductID
			}
			productVariantID := any(nil)
			if strings.TrimSpace(items[i].ProductVariantID) != "" {
				productVariantID = items[i].ProductVariantID
			}
			batch.Queue(`
INSERT INTO sale_items (
  sale_id, tenant_id, company_id, product_id, product_variant_id, item_name,
  quantity, unit_price, discount_total, tax_total, line_total, raw_payload
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12::jsonb)
`, sale.ID, sale.TenantID, sale.CompanyID, productID, productVariantID, items[i].ItemName, items[i].Quantity, items[i].UnitPrice, items[i].DiscountTotal, items[i].TaxTotal, items[i].LineTotal, itemRaws[i])
		}
		br := tx.SendBatch(ctx, batch)
		defer br.Close()
		for i := 0; i < batch.Len(); i++ {
			if _, err := br.Exec(); err != nil {
				return err
			}
		}
		return nil
	})
}
