package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	posInitCacheTTL     = 2 * time.Minute
	posInitCacheMax     = 256
	posInitListCap      = 500
	posInitSecondaryCap = 100
)

// posInitMode is the validated POS initialization mode. It controls which
// slices of the payload are loaded (register / essential / secondary).
type posInitMode string

const (
	posModeRegisterOnly posInitMode = "register_only"
	posModeEssential    posInitMode = "essential"
	posModeSecondary    posInitMode = "secondary"
	posModeFull         posInitMode = "full"
)

// normalizePosInitMode maps the raw client mode to a validated posInitMode;
// "" is full.
func normalizePosInitMode(raw string) (posInitMode, error) {
	switch raw {
	case "", "full":
		return posModeFull, nil
	case "essential":
		return posModeEssential, nil
	case "register_only":
		return posModeRegisterOnly, nil
	case "secondary":
		return posModeSecondary, nil
	default:
		return "", apperr.BadRequest(
			"invalid mode for getPosInitData; allowed: register_only, essential, secondary, full",
		)
	}
}

func (m posInitMode) loadsRegister() bool {
	return m == posModeRegisterOnly || m == posModeEssential || m == posModeFull
}

func (m posInitMode) loadsEssential() bool { return m == posModeEssential || m == posModeFull }

func (m posInitMode) loadsSecondary() bool { return m == posModeSecondary || m == posModeFull }

// --- response cache -------------------------------------------------------

type posInitCacheEntry struct {
	resp *types.PosInitResponse
	exp  time.Time
}

var (
	posInitCacheMu sync.Mutex
	posInitCache   = make(map[string]posInitCacheEntry)
)

// posInitCacheKey keys a cached response by its caller too: the customer and
// promotion lists are read with the caller's own data scope (own records
// only, for some roles), so one user's lists are never served to another.
func posInitCacheKey(resolved tenant.ResolvedScope, req types.GetPosInitRequest) string {
	return fmt.Sprintf(
		"%q:%q:%q:%q:%q:%d:%d:%q:%q:%q",
		resolved.TenantID,
		resolved.CompanyID,
		resolved.UserID,
		req.Mode,
		req.RegisterID,
		req.Page,
		req.Size,
		strings.TrimSpace(req.Search),
		strings.TrimSpace(req.CategoryID),
		strings.TrimSpace(req.BrandID),
	)
}

func loadPosInitCache(key string) (*types.PosInitResponse, bool) {
	posInitCacheMu.Lock()
	defer posInitCacheMu.Unlock()
	if entry, ok := posInitCache[key]; ok {
		if time.Now().Before(entry.exp) && entry.resp != nil {
			return entry.resp, true
		}
		delete(posInitCache, key)
	}
	return nil, false
}

func storePosInitCache(key string, resp *types.PosInitResponse) {
	posInitCacheMu.Lock()
	defer posInitCacheMu.Unlock()
	now := time.Now()
	if _, replacing := posInitCache[key]; !replacing && len(posInitCache) >= posInitCacheMax {
		var oldestKey string
		var oldestExpiry time.Time
		oldestFound := false
		for cachedKey, entry := range posInitCache {
			if !now.Before(entry.exp) || entry.resp == nil {
				delete(posInitCache, cachedKey)
				continue
			}
			if !oldestFound || entry.exp.Before(oldestExpiry) {
				oldestKey, oldestExpiry, oldestFound = cachedKey, entry.exp, true
			}
		}
		if len(posInitCache) >= posInitCacheMax {
			delete(posInitCache, oldestKey)
		}
	}
	posInitCache[key] = posInitCacheEntry{resp: resp, exp: now.Add(posInitCacheTTL)}
}

// --- query plan + payload -------------------------------------------------

// posInitQuery captures the resolved pagination, scope filters and search
// constraints for a single getPosInitData call.
type posInitQuery struct {
	res          pagination.Result
	scopeFilters map[string]any
	search       string
	categoryID   string
	brandID      string
	// paginated is true when the client drives server-side search/filtering.
	// In that mode variants are fetched on-demand instead of bulk-loaded.
	paginated bool
}

func newPosInitQuery(req types.GetPosInitRequest, resolved tenant.ResolvedScope) posInitQuery {
	res := pagination.ResolveWithMax(req.Page, req.Size, posInitListCap)

	search := strings.TrimSpace(req.Search)
	categoryID := strings.TrimSpace(req.CategoryID)
	brandID := strings.TrimSpace(req.BrandID)

	return posInitQuery{
		res:          res,
		scopeFilters: map[string]any{"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID},
		search:       search,
		categoryID:   categoryID,
		brandID:      brandID,
		paginated:    search != "" || categoryID != "" || brandID != "" || req.Page > 0 || req.Size > 0,
	}
}

func newPosInitPayload(q posInitQuery) types.PosInitPayload {
	return types.PosInitPayload{
		Products:                []types.Product{},
		Categories:              []types.Category{},
		Variants:                []types.ProductVariant{},
		Customers:               []types.Customer{},
		Brands:                  []types.Brand{},
		PriceLists:              []types.PriceList{},
		Promotions:              []types.Promotion{},
		Coupons:                 []types.Coupon{},
		ProductsMissingVariants: []string{},
		Page:                    int(q.res.Page),
		Size:                    int(q.res.Size),
		VariantFetchComplete:    !q.paginated,
		ProductFetchComplete:    true,
	}
}

// --- concurrent collector -------------------------------------------------

// posInitCollector guards concurrent writes into the payload while the
// essential/secondary fetches run in parallel.
type posInitCollector struct {
	mu      sync.Mutex
	payload *types.PosInitPayload
}

func (c *posInitCollector) setProducts(ctx context.Context, items []map[string]any, total int64, hasMore bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := assignConverted(ctx, items, &c.payload.Products, "products"); err != nil {
		return err
	}
	c.payload.ProductsTotal = total
	c.payload.ProductsHasMore = hasMore
	return nil
}

func (c *posInitCollector) setList(ctx context.Context, key string, items []map[string]any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch key {
	case "categories":
		return assignConverted(ctx, items, &c.payload.Categories, "categories")
	case "variants":
		return assignConverted(ctx, items, &c.payload.Variants, "variants")
	case "customers":
		return assignConverted(ctx, items, &c.payload.Customers, "customers")
	case "brands":
		return assignConverted(ctx, items, &c.payload.Brands, "brands")
	case "priceLists":
		return assignConverted(ctx, items, &c.payload.PriceLists, "pricelists")
	case "promotions":
		return assignConverted(ctx, items, &c.payload.Promotions, "promotions")
	case "coupons":
		return assignConverted(ctx, items, &c.payload.Coupons, "coupons")
	}
	return fmt.Errorf("unknown POS init list %q", key)
}

func assignConverted[T any](ctx context.Context, items []map[string]any, dst *[]T, label string) error {
	converted, err := conv.ToStructResult[[]T](items)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "pos.init_data."+label+"_conversion_failed",
			slog.String("error", err.Error()),
		)
		return fmt.Errorf("convert POS %s: %w", label, err)
	}
	*dst = converted
	return nil
}

// --- entity fetch specs ---------------------------------------------------

type posEntityFetch struct {
	entity string
	key    string
	step   string
	limit  int
}

// optional reports a fetch whose failure is logged and answered with an empty
// list instead of failing the whole init.
func (f posEntityFetch) optional() bool {
	return f.key == "promotions" || f.key == "coupons"
}

var (
	posInitCategoryFetch = posEntityFetch{"Category", "categories", "list_categories", posInitListCap}
	posInitVariantFetch  = posEntityFetch{"ProductVariant", "variants", "list_variants", posInitListCap}

	posInitSecondaryFetches = []posEntityFetch{
		{"Customer", "customers", "list_customers", posInitSecondaryCap},
		{"Brand", "brands", "list_brands", posInitListCap},
		{"PriceList", "priceLists", "list_price_lists", 1000},
		{"Promotion", "promotions", "list_promotions", 1000},
		{"Coupon", "coupons", "list_coupons", 1000},
	}
)

// --- scope helpers --------------------------------------------------------

// loadRegisterForPosScope resolves a register by ID and rejects records outside the resolved tenant/company scope.
func (s *DefaultService) loadRegisterForPosScope(
	ctx context.Context,
	registerID string,
	resolved tenant.ResolvedScope,
) (*types.Register, error) {
	raw, err := s.Repo().Get(ctx, "Register", registerID)
	if err != nil {
		if apperr.IsNotFound(err) {
			logging.InfraEvent(
				ctx, slog.LevelInfo, "pos.init_data.register_not_found",
				slog.String("operation", "GetPosInitData"),
				slog.String("step", "get_register"),
				slog.String("register_id", registerID),
				slog.String("tenant_id", resolved.TenantID),
				slog.String("company_id", resolved.CompanyID),
			)
			return nil, apperr.NotFound("Register", registerID)
		}
		return nil, logging.LogInfraErrorAndReturn(ctx,
			"pos.init_data.register_get_failed",
			"GetPosInitData", "get_register", err)
	}
	reg, convErr := conv.ToStructResult[*types.Register](raw)
	if convErr != nil || reg == nil || strings.TrimSpace(reg.ID) == "" {
		return nil, apperr.BadRequest("could not decode register for POS initialization")
	}
	rt := strings.TrimSpace(reg.TenantID)
	rc := strings.TrimSpace(reg.CompanyID)
	if rt != strings.TrimSpace(resolved.TenantID) || rc != strings.TrimSpace(resolved.CompanyID) {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "pos.init_data.register_scope_mismatch",
			slog.String("operation", "GetPosInitData"),
			slog.String("register_id", registerID),
			slog.String("register_tenant_id", rt),
			slog.String("register_company_id", rc),
			slog.String("scope_tenant_id", resolved.TenantID),
			slog.String("scope_company_id", resolved.CompanyID),
		)
		return nil, apperr.Forbidden("register is not accessible in the selected company scope")
	}
	return reg, nil
}

func (s *DefaultService) ensurePosEmployeeAccess(ctx context.Context, resolved tenant.ResolvedScope) error {
	if resolved.IsSuperAdmin() || resolved.IsSetupAdmin() || resolved.Role == "tenant_admin" {
		return nil
	}

	userID := strings.TrimSpace(resolved.UserID)
	if userID == "" {
		return s.Forbidden("POS terminal access requires an active employee profile")
	}

	employee, err := s.hrLookup.FindEmployeeByUser(ctx, resolved.TenantID, resolved.CompanyID, userID)
	if err != nil {
		if !apperr.IsNotFound(err) {
			return logging.LogInfraErrorAndReturn(
				ctx,
				"pos.employee_access.lookup_failed",
				"GetPosInitData",
				"verify_employee_access",
				err,
			)
		}
		scopedEmpID := strings.TrimSpace(resolved.EmployeeID)
		if scopedEmpID == "" {
			return s.Forbidden("POS terminal access requires an active employee profile")
		}
		employee, err = s.hrLookup.GetEmployee(ctx, resolved.TenantID, resolved.CompanyID, scopedEmpID)
		if err != nil {
			if apperr.IsNotFound(err) {
				return s.Forbidden("POS terminal access requires an active employee profile")
			}
			return logging.LogInfraErrorAndReturn(
				ctx,
				"pos.employee_access.lookup_failed",
				"GetPosInitData",
				"verify_employee_access",
				err,
			)
		}
		if linkedUser := strings.TrimSpace(conv.AsString(employee["user_id"])); linkedUser != "" && linkedUser != userID {
			return s.Forbidden("POS terminal access requires an active employee profile")
		}
	}
	rawEmployees := []map[string]any{employee}

	employees, convErr := conv.ToStructResult[[]types.Employee](rawEmployees)
	if convErr != nil {
		return convErr
	}
	if len(employees) == 0 {
		return s.Forbidden("POS terminal access requires an active employee profile")
	}

	employmentStatus := strings.ToLower(strings.TrimSpace(employees[0].EmploymentStatus))
	if (employmentStatus != "" && employmentStatus != "active") ||
		identity.EmploymentOver(ctx, s.deps.CRUD, employee, s.deps.Now(ctx)) {
		return s.Forbidden("POS terminal access requires an active employee profile")
	}

	return nil
}

// --- orchestrator ---------------------------------------------------------

func (s *DefaultService) GetPosInitData(ctx context.Context, req types.GetPosInitRequest) (*types.PosInitResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetPosInitData")
	defer span.End()
	start := time.Now()
	ctx = logging.WithOperation(ctx, "pos", "GetPosInitData")

	mode, err := normalizePosInitMode(req.Mode)
	if err != nil {
		return nil, err
	}

	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return nil, err
	}
	if err := s.ensurePosEmployeeAccess(ctx, resolved); err != nil {
		return nil, err
	}

	// A response with products carries their stock and the register's state,
	// which the till's own sale moves: served from the cache, the refetch after
	// a sale would put the pre-sale stock back. Only the secondary lists
	// (customers, brands, price lists, promotions, coupons) are reused.
	cacheable := !mode.loadsEssential()
	cacheKey := posInitCacheKey(resolved, req)
	if cacheable {
		if resp, ok := loadPosInitCache(cacheKey); ok {
			return resp, nil
		}
	}

	query := newPosInitQuery(req, resolved)
	logPosInitStart(ctx, resolved, query)

	payload := newPosInitPayload(query)
	if mode.loadsRegister() && req.RegisterID != "" {
		reg, err := s.loadRegisterForPosScope(ctx, req.RegisterID, resolved)
		if err != nil {
			return nil, err
		}
		if err := s.blindRegister(ctx, reg); err != nil {
			return nil, err
		}
		payload.Register = reg
	}
	if mode == posModeRegisterOnly {
		if whID, whErr := s.registerWarehouseID(ctx, resolved, payload.Register); whErr == nil {
			payload.StockWarehouseID = whID
		}
		return &types.PosInitResponse{Success: true, Data: payload}, nil
	}

	if err := s.loadPosInitData(ctx, mode, resolved, query, &payload); err != nil {
		return nil, err
	}
	if err := s.applyRegisterStock(ctx, resolved, &payload); err != nil {
		return nil, err
	}

	logPosInitComplete(ctx, start, payload)

	resp := &types.PosInitResponse{Success: true, Data: payload}
	if cacheable {
		storePosInitCache(cacheKey, resp)
	}
	return resp, nil
}

// loadPosInitData fans out the essential/secondary fetches concurrently and
// merges the results into payload.
