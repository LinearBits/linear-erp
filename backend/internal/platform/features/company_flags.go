package features

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/cache"
	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// companyFlagCacheTTL bounds how long another replica serves a flag after a
// write; the replica that wrote drops its entries at once (InvalidateCompanyFlags).
const companyFlagCacheTTL = 15 * time.Second

// DefaultCompanyFlags is every company feature flag with its default;
// a flag outside this map is refused on write (ValidateCompanyFlags).
var DefaultCompanyFlags = map[string]bool{
	// Off by default: the points of a sale follow the loyalty program's own rate
	// and tiers, and the example table of loyalty.calculate stays out of it,
	// until an administrator turns loyalty rules on (Settings > Workflow). A
	// table the company publishes itself counts without it (LogicKeyEnabled).
	"pos_loyalty_program":  false,
	"pos_gift_cards":       true,
	"pos_customer_display": false,
	"pos_hospitality_mode": false,
	// The till asks who sold the order, for commission.
	"pos_salesperson":      false,
	"pos_discounts":        true,
	"pos_returns":          true,
	"advanced_promotions":  true,
	"logic_engine_pricing": true,
}

// LogicKeyFeatureFlags maps logic catalog keys to optional company feature flags.
// Keys omitted here are active whenever published logic tables exist (no company flag).
//
// Catalog primary keys:
//
//	gated: pricing.resolve → logic_engine_pricing
//	gated: promotions.apply → advanced_promotions
//	gated: loyalty.calculate → pos_loyalty_program
//	ungated: promotions.stack_policy, loyalty.validate_redemption
//	ungated: sales.credit_check, sales.discount_approval
//	ungated: pos.checkout.validate, pos.return.policy, pos.session.open, pos.session.close
//	ungated: pos.overring.policy, approval.route
var LogicKeyFeatureFlags = map[string]string{
	"pricing.resolve":   "logic_engine_pricing",
	"promotions.apply":  "advanced_promotions",
	"loyalty.calculate": "pos_loyalty_program",
}

// CompanyFlagReader resolves company-scoped feature flags from the CompanySettings
// "feature_flags" row (see Service).
type CompanyFlagReader interface {
	IsEnabled(ctx context.Context, flagName string) bool
}

// savedFlagReader is a reader that also tells a flag somebody set from one at
// its default.
type savedFlagReader interface {
	Saved(ctx context.Context, flagName string) (on, set bool)
}

// OwnRule reports whether the rule that runs under a logic key was written in
// the company or its workspace, whatever the key's switch says.
type OwnRule func(ctx context.Context, logicKey string) (bool, error)

type companyFlags struct {
	repo  entitystore.EntityRepository
	cache *cache.LocalTTLCache[string, map[string]bool]
}

var (
	companyFlagsMu     sync.RWMutex
	companyFlagsReader CompanyFlagReader
	ownRule            OwnRule
)

// RegisterCompanyFlags wires the global company flag reader (typically at app startup).
func RegisterCompanyFlags(reader CompanyFlagReader) {
	companyFlagsMu.Lock()
	companyFlagsReader = reader
	companyFlagsMu.Unlock()
}

// RegisterOwnRule wires the answer of the module that keeps the rules.
func RegisterOwnRule(ask OwnRule) {
	companyFlagsMu.Lock()
	ownRule = ask
	companyFlagsMu.Unlock()
}

// StopCompanyFlags stops the background pruner goroutine for the global company
// flag cache. Call this during application shutdown.
func StopCompanyFlags() {
	companyFlagsMu.RLock()
	reader := companyFlagsReader
	companyFlagsMu.RUnlock()
	if c, ok := reader.(interface{ Stop() }); ok {
		c.Stop()
	}
}

// InvalidateCompanyFlags drops the cached flags of every company of tenantID,
// so the next read sees a write made by Service.SetFlags.
func InvalidateCompanyFlags(tenantID string) {
	companyFlagsMu.RLock()
	reader := companyFlagsReader
	companyFlagsMu.RUnlock()
	if c, ok := reader.(*companyFlags); ok && tenantID != "" {
		prefix := tenantID + ":"
		c.cache.RemoveWhere(func(k string) bool { return strings.HasPrefix(k, prefix) })
	}
}

// Stop stops the background cache pruner for this companyFlags reader.
func (c *companyFlags) Stop() {
	c.cache.Close()
}

// NewCompanyFlags creates a reader backed by CompanySettings entity rows.
func NewCompanyFlags(repo entitystore.EntityRepository) CompanyFlagReader {
	return &companyFlags{
		repo:  repo,
		cache: cache.NewLocalTTLCache[string, map[string]bool](companyFlagCacheTTL, 10_000),
	}
}

func companyFlagCacheKey(tenantID, companyID string) string {
	return tenantID + ":" + companyID
}

func (c *companyFlags) IsEnabled(ctx context.Context, flagName string) bool {
	on, _ := c.Saved(ctx, flagName)
	return on
}

// Saved is the flag as the company's row has it, or its default when nobody
// set it.
func (c *companyFlags) Saved(ctx context.Context, flagName string) (on, set bool) {
	if v, ok := c.load(ctx)[flagName]; ok {
		return v, true
	}
	return defaultCompanyFlag(flagName), false
}

func (c *companyFlags) load(ctx context.Context) map[string]bool {
	scope := tenant.FromContext(ctx)
	key := companyFlagCacheKey(scope.TenantID, scope.CompanyID)
	now := time.Now()
	if v, ok := c.cache.Get(now, key); ok {
		return v
	}

	var saved map[string]bool
	if c.repo != nil && scope.TenantID != "" && scope.CompanyID != "" {
		items, _, err := c.repo.List(ctx, "CompanySettings", map[string]any{
			"tenant_id":  scope.TenantID,
			"company_id": scope.CompanyID,
			"key":        companyFlagsSettingKey,
		}, 1, 0)
		if err != nil {
			lctx := logging.WithOperation(ctx, "features", "company_flags")
			logging.InfraEvent(
				lctx, slog.LevelWarn, "features.company_flags.read_failed",
				logging.ErrorAttr(err),
			)
			// A failed read is not cached: the next request retries.
			return nil
		}
		for _, item := range items {
			saved = parseCompanyFlagMap(item["value"])
		}
	}

	c.cache.Set(now, key, saved)
	return saved
}

func defaultCompanyFlag(flagName string) bool {
	if v, ok := DefaultCompanyFlags[flagName]; ok {
		return v
	}
	return false
}

func mergeCompanyFlags(base, overlay map[string]bool) map[string]bool {
	if len(overlay) == 0 {
		return base
	}
	out := make(map[string]bool, len(base)+len(overlay))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range overlay {
		out[k] = v
	}
	return out
}

func parseCompanyFlagMap(raw any) map[string]bool {
	if raw == nil {
		return nil
	}
	switch val := raw.(type) {
	case map[string]bool:
		return val
	case map[string]any:
		out := make(map[string]bool, len(val))
		for k, v := range val {
			out[k] = parseBoolish(v)
		}
		return out
	case json.RawMessage:
		var obj map[string]any
		if json.Unmarshal(val, &obj) == nil {
			return parseCompanyFlagMap(obj)
		}
	default:
		b, err := json.Marshal(raw)
		if err != nil {
			return nil
		}
		var obj map[string]any
		if json.Unmarshal(b, &obj) == nil {
			return parseCompanyFlagMap(obj)
		}
	}
	return nil
}

func parseBoolish(v any) bool {
	switch val := v.(type) {
	case bool:
		return val
	case string:
		return val == "true"
	case float64:
		return val != 0
	default:
		return false
	}
}

// LogicKeyFeatureFlag returns the company flag gating a logic key, if any.
func LogicKeyFeatureFlag(logicKey string) string {
	return LogicKeyFeatureFlags[logicKey]
}

// LogicKeyEnabled reports whether a logic key may execute for the current company.
// Keys without a mapped flag are always enabled when published. A flag that is
// off by default keeps the platform's example out until somebody sets it: a
// rule the company wrote counts from the moment it is published, and stops
// with it.
func LogicKeyEnabled(ctx context.Context, logicKey string) bool {
	flagName := LogicKeyFeatureFlag(logicKey)
	if flagName == "" {
		return true
	}
	companyFlagsMu.RLock()
	own := ownRule
	companyFlagsMu.RUnlock()
	on, set := SavedCompanyFlag(ctx, flagName)
	if on || set || own == nil {
		return on
	}
	wrote, err := own(ctx, logicKey)
	if err != nil {
		logging.LogInfraFailure(ctx, "features.own_rule.read_failed", "features.LogicKeyEnabled", "own_rule", err)
		return false
	}
	return wrote
}

// SavedCompanyFlag is a company flag as somebody set it, or its default when
// nobody did.
func SavedCompanyFlag(ctx context.Context, flagName string) (on, set bool) {
	companyFlagsMu.RLock()
	reader := companyFlagsReader
	companyFlagsMu.RUnlock()
	switch reader := reader.(type) {
	case nil:
		return defaultCompanyFlag(flagName), false
	case savedFlagReader:
		return reader.Saved(ctx, flagName)
	default:
		return reader.IsEnabled(ctx, flagName), true
	}
}

// CompanyFlagEnabled reports a company flag of the company in ctx (its saved
// value, else the default), e.g. pos_gift_cards for a gift-card tender.
func CompanyFlagEnabled(ctx context.Context, flagName string) bool {
	companyFlagsMu.RLock()
	reader := companyFlagsReader
	companyFlagsMu.RUnlock()
	if reader == nil {
		return defaultCompanyFlag(flagName)
	}
	return reader.IsEnabled(ctx, flagName)
}
