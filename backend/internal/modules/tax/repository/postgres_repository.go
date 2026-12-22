package repository

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"

	"github.com/LinearBits/linear-erp/internal/modules/tax/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"

	"github.com/jackc/pgx/v5"
)

// taxCacheTTL is how long zone and rule data is cached in-process.
const taxCacheTTL = 5 * time.Minute

// cachedZone holds a cached TaxZone with its expiry.
type cachedZone struct {
	zone      *types.TaxZone
	expiresAt time.Time
}

// cachedRules holds a cached slice of TaxRules with its expiry.
type cachedRules struct {
	rules     []*types.TaxRule
	expiresAt time.Time
}

type postgresRepository struct {
	pool            db.Pool
	rdb             *redis.Client // nil in single-instance / Redis-unavailable deployments
	cacheMu         sync.RWMutex
	cacheGeneration uint64
	zoneCache       sync.Map // key: "{tenantID}:{companyID}" → cachedZone
	rulesCache      sync.Map // key: "{tenantID}:{companyID}:{zoneID}" → cachedRules
}

// NewPostgresRepository creates the tax repository.  Pass rdb to enable
// cross-replica cache invalidation via Redis pub/sub; nil is safe (TTL-only).
func NewPostgresRepository(pool db.Pool, rdb *redis.Client) types.Repository {
	r := &postgresRepository{pool: pool, rdb: rdb}
	plugincaps.RegisterTaxCacheInvalidator(r.InvalidateTaxCache)
	return r
}

// publishInvalidation notifies all replicas (including this one via the
// subscriber) to evict tax cache entries for the given tenant.
func (r *postgresRepository) publishInvalidation(ctx context.Context, tenantID string) {
	if r.rdb == nil || tenantID == "" {
		return
	}
	if err := r.rdb.Publish(ctx, plugincaps.TaxCacheInvalidationChannel, tenantID).Err(); err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "tax_cache.publish_invalidation_failed",
			slog.String("tenant_id", tenantID),
			logging.ErrorAttr(err),
		)
	}
}

// InvalidateTaxCache removes all cached entries for the given tenant.
// Called after successful zone/rule CRUD to ensure subsequent reads reflect DB state.
func (r *postgresRepository) InvalidateTaxCache(tenantID string) {
	r.cacheMu.Lock()
	defer r.cacheMu.Unlock()
	r.cacheGeneration++
	prefix := tenantID + ":"
	r.zoneCache.Range(func(k, _ any) bool {
		if key, ok := k.(string); ok {
			if len(key) >= len(prefix) && key[:len(prefix)] == prefix {
				r.zoneCache.Delete(k)
			}
		}
		return true
	})
	r.rulesCache.Range(func(k, _ any) bool {
		if key, ok := k.(string); ok {
			if len(key) >= len(prefix) && key[:len(prefix)] == prefix {
				r.rulesCache.Delete(k)
			}
		}
		return true
	})
}

// EvictTenantCache drops the tenant's cached zones/rules here and on every
// other replica (via Redis pub/sub when configured).
func (r *postgresRepository) EvictTenantCache(ctx context.Context, tenantID string) {
	if tenantID == "" {
		return
	}
	r.InvalidateTaxCache(tenantID)
	r.publishInvalidation(ctx, tenantID)
}

func (r *postgresRepository) GetDefaultZone(ctx context.Context, tenantID, companyID string) (*types.TaxZone, error) {
	cacheKey := fmt.Sprintf("%s:%s", tenantID, companyID)
	cacheable := db.TxFromContext(ctx) == nil
	var generation uint64
	if cacheable {
		r.cacheMu.RLock()
		generation = r.cacheGeneration
		if v, ok := r.zoneCache.Load(cacheKey); ok {
			if cv, ok := v.(cachedZone); ok && time.Now().Before(cv.expiresAt) {
				zone := cloneTaxZone(cv.zone)
				r.cacheMu.RUnlock()
				return zone, nil
			}
		}
		r.cacheMu.RUnlock()
	}

	if tenantID != "" {
		scope := tenant.FromContext(ctx)
		scope.TenantID = tenantID
		scope.CompanyID = companyID
		ctx = tenant.WithScope(ctx, scope)
	}
	ctx = postgres.ReadQueryCtx(ctx, r.pool)
	// Scope to the caller's company (or tenant-wide rows where company_id IS NULL);
	// prefer company-specific config over tenant-wide defaults. ((company_id =
	// $2) DESC sorted the NULL of a tenant-wide row first.)
	query := `
		SELECT ` + zoneColumns + `
		FROM tax_zones
		WHERE tenant_id = $1 AND is_default = true AND COALESCE(archived, false) = false
		  AND COALESCE(voided, false) = false AND status = 'active'
		  AND (company_id = $2 OR company_id IS NULL)
		ORDER BY (company_id IS NOT NULL) DESC, created_at, id
		LIMIT 1
	`
	tz, err := scanZone(r.pool.QueryRow(ctx, query, tenantID, companyID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperr.Wrap("tax get default zone", err)
	}
	if cacheable {
		r.cacheMu.RLock()
		if r.cacheGeneration == generation {
			r.zoneCache.Store(cacheKey, cachedZone{zone: cloneTaxZone(tz), expiresAt: time.Now().Add(taxCacheTTL)})
		}
		r.cacheMu.RUnlock()
	}
	return tz, nil
}

func (r *postgresRepository) GetRulesByZone(ctx context.Context, tenantID, companyID, zoneID string) ([]*types.TaxRule, error) {
	rulesKey := fmt.Sprintf("%s:%s:%s", tenantID, companyID, zoneID)
	cacheable := db.TxFromContext(ctx) == nil
	var generation uint64
	if cacheable {
		r.cacheMu.RLock()
		generation = r.cacheGeneration
		if v, ok := r.rulesCache.Load(rulesKey); ok {
			if cv, ok := v.(cachedRules); ok && time.Now().Before(cv.expiresAt) {
				rules := cloneTaxRules(cv.rules)
				r.cacheMu.RUnlock()
				return rules, nil
			}
		}
		r.cacheMu.RUnlock()
	}

	ctx = postgres.ReadQueryCtx(ctx, r.pool)
	// Scope to the caller's company (or tenant-wide rows where company_id IS NULL)
	// to avoid leaking another company's rules within the same tenant.
	const query = `
		SELECT id, tenant_id::text, COALESCE(company_id, ''), COALESCE(tax_zone_id, ''),
		       COALESCE(name, ''), COALESCE(code, ''), COALESCE(rate, 0)::float8, COALESCE(type, ''),
		       COALESCE(priority, 0), is_compound, COALESCE(product_category, '')
		FROM tax_rules
		WHERE tenant_id = $1 AND tax_zone_id = $2 AND is_active = true AND archived = false
		  AND deleted_at IS NULL
		  AND (company_id = $3 OR company_id IS NULL)
		ORDER BY COALESCE(priority, 0), id`
	rules, err := pagination.ScanCapped(0, func(limit, offset int32) ([]*types.TaxRule, error) {
		paged, args := pagination.AppendLimitOffset(query, []any{tenantID, zoneID, companyID}, limit, offset)
		rows, err := r.pool.Query(ctx, paged, args...)
		if err != nil {
			return nil, apperr.Wrap("tax get rules by zone", err)
		}
		defer rows.Close()
		var page []*types.TaxRule
		for rows.Next() {
			var tr types.TaxRule
			if err := rows.Scan(
				&tr.ID, &tr.TenantID, &tr.CompanyID, &tr.TaxZoneID,
				&tr.Name, &tr.Code, &tr.Rate, &tr.Type,
				&tr.Priority, &tr.IsCompound, &tr.ProductCategory,
			); err != nil {
				return nil, apperr.Wrap("tax scan rule", err)
			}
			tr.IsActive = true
			page = append(page, &tr)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return page, nil
	})
	if err != nil {
		return nil, err
	}
	// Cache a copy so later caller mutations cannot corrupt it.
	if cacheable {
		r.cacheMu.RLock()
		if r.cacheGeneration == generation {
			r.rulesCache.Store(rulesKey, cachedRules{rules: cloneTaxRules(rules), expiresAt: time.Now().Add(taxCacheTTL)})
		}
		r.cacheMu.RUnlock()
	}
	return cloneTaxRules(rules), nil
}

const pastRulesSQL = `
	SELECT in_force_from, in_force_until, rules
	FROM (
		SELECT in_force_from, rules, LEAD(in_force_from) OVER (ORDER BY in_force_from) AS in_force_until
		FROM tax_rate_history
		WHERE tenant_id = $1 AND company_id = $2
	) charged
	WHERE in_force_from <= $4 AND in_force_until > $3
	ORDER BY in_force_from DESC
	LIMIT 100`

func (r *postgresRepository) GetPastRules(ctx context.Context, tenantID, companyID string, since, until time.Time) ([]types.PastRules, error) {
	rows, err := r.pool.Query(postgres.ReadQueryCtx(ctx, r.pool), pastRulesSQL, tenantID, companyID, since, until)
	if err != nil {
		return nil, apperr.Wrap("tax get past rules", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (types.PastRules, error) {
		var past types.PastRules
		err := row.Scan(&past.From, &past.Until, &past.Rules)
		return past, err
	})
	if err != nil {
		return nil, apperr.Wrap("tax read past rules", err)
	}
	return out, nil
}

func cloneTaxZone(z *types.TaxZone) *types.TaxZone {
	if z == nil {
		return nil
	}
	cp := *z
	return &cp
}

func cloneTaxRules(rules []*types.TaxRule) []*types.TaxRule {
	if rules == nil {
		return nil
	}
	out := make([]*types.TaxRule, len(rules))
	for i, rule := range rules {
		if rule == nil {
			continue
		}
		cp := *rule
		out[i] = &cp
	}
	return out
}

func (r *postgresRepository) GetZoneByID(ctx context.Context, tenantID, companyID, id string) (*types.TaxZone, error) {
	ctx = postgres.ReadQueryCtx(ctx, r.pool)
	tz, err := scanZone(r.pool.QueryRow(ctx,
		`SELECT `+zoneColumns+`
		 FROM tax_zones
		 WHERE id = $1 AND tenant_id = $2 AND COALESCE(archived, false) = false
		   AND COALESCE(voided, false) = false
		   AND (company_id = $3 OR company_id IS NULL)`,
		id, tenantID, companyID,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperr.Wrap("tax get zone by id", err)
	}
	return tz, nil
}

// zoneColumns reads the optional columns of a zone created through the
// generic entity API (which writes only what the form sent) without NULLs.
const zoneColumns = `id, tenant_id::text, COALESCE(company_id, ''), COALESCE(name, ''),
	COALESCE(country_code, ''), COALESCE(state_code, ''), COALESCE(city, ''),
	COALESCE(postal_code, ''), COALESCE(is_default, false)`

func scanZone(row pgx.Row) (*types.TaxZone, error) {
	var tz types.TaxZone
	if err := row.Scan(&tz.ID, &tz.TenantID, &tz.CompanyID, &tz.Name,
		&tz.CountryCode, &tz.StateCode, &tz.City, &tz.PostalCode, &tz.IsDefault); err != nil {
		return nil, err
	}
	return &tz, nil
}
