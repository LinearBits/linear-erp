package repository

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ReservationExpiryJob releases stock holds whose expires_at has passed: each
// expired active hold is marked "expired" and its quantity moves from
// quantity_reserved back to quantity_available, exactly like a release, in one
// transaction per tenant/company. Without it abandoned carts and terminals kept
// their holds forever and available stock only ever shrank.
//
// It is safe on several replicas at once: holds are claimed by an UPDATE ...
// WHERE status = 'active' after the stock levels are locked, so a hold is
// released by exactly one run.
type ReservationExpiryJob struct {
	pool          db.Pool
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool
	now           func() time.Time
}

const (
	reservationExpiryScopePage = 200
	inventoryPluginID          = "inventory"
)

// NewReservationExpiryJob builds the job. pluginEnabled, when set, skips
// tenants without the inventory plugin.
func NewReservationExpiryJob(pool db.Pool, pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool) *ReservationExpiryJob {
	return &ReservationExpiryJob{pool: pool, pluginEnabled: pluginEnabled, now: time.Now}
}

const expiredReservationScopesSQL = `
SELECT tenant_id::text, company_id
FROM stock_reservations
WHERE status = 'active' AND deleted_at IS NULL
  AND expires_at IS NOT NULL AND expires_at < $1
  AND tenant_id IS NOT NULL AND company_id IS NOT NULL
GROUP BY 1, 2
ORDER BY MIN(expires_at), 1, 2`

const expiredReservationKeysSQL = `
SELECT DISTINCT product_id, COALESCE(product_variant_id, ''), warehouse_id
FROM stock_reservations
WHERE tenant_id = $1::uuid AND company_id = $2
  AND status = 'active' AND deleted_at IS NULL
  AND expires_at IS NOT NULL AND expires_at < $3
  AND product_id IS NOT NULL AND warehouse_id IS NOT NULL`

const lockReservationStockLevelsSQL = `
SELECT id FROM stock_levels
WHERE tenant_id = $1::uuid AND company_id = $2 AND deleted_at IS NULL
  AND (product_id, COALESCE(product_variant_id, ''), warehouse_id) IN (SELECT * FROM unnest($3::text[], $4::text[], $5::text[]))
ORDER BY id
FOR UPDATE`

const expireReservationsSQL = `
UPDATE stock_reservations
SET status = 'expired', released_at = $3, updated_at = $3
WHERE tenant_id = $1::uuid AND company_id = $2
  AND status = 'active' AND deleted_at IS NULL
  AND expires_at IS NOT NULL AND expires_at < $3
  AND (product_id, COALESCE(product_variant_id, ''), warehouse_id) IN (SELECT * FROM unnest($4::text[], $5::text[], $6::text[]))
RETURNING to_jsonb(stock_reservations)`

// releaseReservedStockBatchSQL mirrors a release across all expired holds in
// one round-trip: never frees more than is reserved, and available never
// exceeds on-hand.
const releaseReservedStockBatchSQL = `
UPDATE stock_levels sl
SET quantity_available = LEAST(sl.quantity_on_hand, sl.quantity_available + LEAST(sl.quantity_reserved, u.qty)),
    quantity_reserved  = sl.quantity_reserved - LEAST(sl.quantity_reserved, u.qty),
    updated_at = $7
FROM unnest($3::text[], $4::text[], $5::text[], $6::numeric[]) AS u(product_id, product_variant_id, warehouse_id, qty)
WHERE sl.tenant_id = $1::uuid AND sl.company_id = $2
  AND sl.product_id = u.product_id
  AND sl.product_variant_id IS NOT DISTINCT FROM NULLIF(u.product_variant_id, '')
  AND sl.warehouse_id = u.warehouse_id
  AND sl.deleted_at IS NULL`

// RunOnce expires every hold that is past due and returns how many it released.
func (j *ReservationExpiryJob) RunOnce(ctx context.Context) (int, error) {
	if j == nil || j.pool == nil {
		return 0, nil
	}
	now := j.now()
	rows, err := j.pool.Query(tenant.BypassContext(ctx), expiredReservationScopesSQL, now)
	if err != nil {
		return 0, fmt.Errorf("list expired reservation scopes: %w", err)
	}
	type scope struct{ tenantID, companyID string }
	var scopes []scope
	for rows.Next() {
		var sc scope
		if err := rows.Scan(&sc.tenantID, &sc.companyID); err != nil {
			rows.Close()
			return 0, err
		}
		scopes = append(scopes, sc)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	// The cap counts the companies worked on: one with inventory off keeps its
	// holds, and would otherwise take a turn on every run.
	var released, failed, tried int
	for _, sc := range scopes {
		if tried >= reservationExpiryScopePage {
			break
		}
		if !pluginkit.CompanyHasApps(ctx, j.pluginEnabled, sc.tenantID, sc.companyID, inventoryPluginID) {
			continue
		}
		tried++
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: sc.tenantID, CompanyID: sc.companyID})
		n, err := j.expireScope(scoped, sc.tenantID, sc.companyID, now)
		if err != nil {
			failed++
			logging.InfraEvent(ctx, slog.LevelError, "inventory.reservation_expiry.scope_failed",
				logging.ErrorAttr(err),
				slog.String("tenant_id", sc.tenantID),
				slog.String("company_id", sc.companyID),
			)
			continue
		}
		released += n
	}
	if failed > 0 {
		return released, fmt.Errorf("%d reservation scope(s) failed to expire", failed)
	}
	return released, nil
}

func (j *ReservationExpiryJob) expireScope(ctx context.Context, tenantID, companyID string, now time.Time) (int, error) {
	var released int
	err := postgres.WithTx(ctx, j.pool, func(tx pgx.Tx) error {
		released = 0
		keyRows, err := tx.Query(ctx, expiredReservationKeysSQL, tenantID, companyID, now)
		if err != nil {
			return err
		}
		var products, variants, warehouses []string
		for keyRows.Next() {
			var p, v, w string
			if err := keyRows.Scan(&p, &v, &w); err != nil {
				keyRows.Close()
				return err
			}
			products = append(products, p)
			variants = append(variants, v)
			warehouses = append(warehouses, w)
		}
		keyRows.Close()
		if err := keyRows.Err(); err != nil {
			return err
		}
		if len(products) == 0 {
			return nil
		}
		// Stock levels first, then holds: the same order reserve/release use.
		lockRows, err := tx.Query(ctx, lockReservationStockLevelsSQL, tenantID, companyID, products, variants, warehouses)
		if err != nil {
			return err
		}
		lockRows.Close()
		if err := lockRows.Err(); err != nil {
			return err
		}

		expRows, err := tx.Query(ctx, expireReservationsSQL, tenantID, companyID, now, products, variants, warehouses)
		if err != nil {
			return err
		}
		expired, err := pgx.CollectRows(expRows, pgx.RowTo[map[string]any])
		if err != nil {
			return err
		}
		released = len(expired)
		totals := map[[3]string]float64{}
		for _, hold := range expired {
			totals[[3]string{conv.AsString(hold["product_id"]), conv.AsString(hold["product_variant_id"]), conv.AsString(hold["warehouse_id"])}] += conv.ToFloat64(hold["quantity"])
			// Its time was up, which is no decision for a rule.
			if err := crud.PublishStatusChange(rulehooks.Settled(db.ContextWithTx(ctx, tx)), "StockReservation", conv.AsString(hold["id"]), map[string]any{"status": "active"}, hold); err != nil {
				return err
			}
		}
		if len(totals) > 0 {
			relProducts := make([]string, 0, len(totals))
			relVariants := make([]string, 0, len(totals))
			relWarehouses := make([]string, 0, len(totals))
			relQtys := make([]float64, 0, len(totals))
			for key, qty := range totals {
				if qty <= 0 {
					continue
				}
				relProducts = append(relProducts, key[0])
				relVariants = append(relVariants, key[1])
				relWarehouses = append(relWarehouses, key[2])
				relQtys = append(relQtys, qty)
			}
			if len(relProducts) > 0 {
				if _, err := tx.Exec(ctx, releaseReservedStockBatchSQL, tenantID, companyID, relProducts, relVariants, relWarehouses, relQtys, now); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return released, err
}
