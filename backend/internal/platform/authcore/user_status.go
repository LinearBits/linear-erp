package authcore

import (
	"context"
	"strings"
	"sync"
	"time"

	platformcache "github.com/LinearBits/linear-erp/internal/platform/cache"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	// Short TTL keeps the stale-authz window small while removing the DB hit
	// on every authenticated request (PERF: mirrors company_scope_middleware's
	// PERF-001 cache). Deactivating a user is tolerated to lag by up to this TTL.
	userStatusCacheTTL = 60 * time.Second
	// Upper bound avoids unbounded memory growth under high user churn.
	userStatusCacheMaxEntries = 50_000
)

var userStatusDecisionCache = newUserStatusCache()

func newUserStatusCache() *platformcache.LocalTTLCache[string, bool] {
	return platformcache.NewLocalTTLCache[string, bool](userStatusCacheTTL, userStatusCacheMaxEntries)
}

// ForgetTenantUserStatus drops this process's cached active/inactive decisions
// for a tenant's users, so a suspension or reactivation applies on their next
// request instead of after the cache TTL. Other replicas follow within the TTL.
func ForgetTenantUserStatus(tenantID string) {
	prefix := strings.TrimSpace(tenantID) + "/"
	if prefix == "/" {
		return
	}
	userStatusDecisionCache.RemoveWhere(func(key string) bool { return strings.HasPrefix(key, prefix) })
}

// ForgetUserStatus drops this process's cached active/inactive decisions for
// userID across all tenants, so an account deactivation or detachment applies
// immediately.
func ForgetUserStatus(userID string) {
	suffix := "/" + strings.TrimSpace(userID)
	if suffix == "/" {
		return
	}
	userStatusDecisionCache.RemoveWhere(func(key string) bool { return strings.HasSuffix(key, suffix) })
}

// ForgetEveryUserStatus is ForgetUserStatus for every account.
func ForgetEveryUserStatus() {
	userStatusDecisionCache.RemoveWhere(func(string) bool { return true })
}

// UserStatusChecker validates that an authenticated user account is still
// active in the tenant its token was issued for (empty for platform and
// pre-onboarding accounts). Register via SetUserStatusChecker at startup (DEF-009).
type UserStatusChecker interface {
	IsUserActive(ctx context.Context, userID, tenantID string) (bool, error)
}

var (
	userStatusCheckerMu sync.RWMutex
	userStatusChecker   UserStatusChecker
)

// SetUserStatusChecker registers the checker used by ActiveUserMiddleware.
func SetUserStatusChecker(c UserStatusChecker) {
	userStatusCheckerMu.Lock()
	userStatusChecker = c
	userStatusCheckerMu.Unlock()
}

func getUserStatusChecker() UserStatusChecker {
	userStatusCheckerMu.RLock()
	defer userStatusCheckerMu.RUnlock()
	return userStatusChecker
}

// GetUserStatusChecker returns the registered user status checker (may be nil).
func GetUserStatusChecker() UserStatusChecker {
	return getUserStatusChecker()
}

// IsActiveUserStatus reports whether a users.status value permits API access:
// the rule every sign-in applies too (identity.AccountStatusUsable).
func IsActiveUserStatus(status string) bool {
	return identity.AccountStatusUsable(status)
}

// dbUserStatusChecker loads users.status for per-request active checks.
type dbUserStatusChecker struct {
	db DBTX
}

// NewDBUserStatusChecker returns a UserStatusChecker backed by the users table.
// db must apply the tenant scope on the query context (the RLS app pool).
func NewDBUserStatusChecker(db DBTX) UserStatusChecker {
	return &dbUserStatusChecker{db: db}
}

// IsUserActive reports whether the user exists in tenantID, is active, and the
// tenant itself is live (not deleted, deactivated or archived).
func (c *dbUserStatusChecker) IsUserActive(ctx context.Context, userID, tenantID string) (bool, error) {
	if c == nil || c.db == nil || strings.TrimSpace(userID) == "" {
		return true, nil
	}

	now := time.Now()
	cacheKey := tenantID + "/" + userID
	if active, ok := userStatusDecisionCache.Get(now, cacheKey); ok {
		return active, nil
	}

	// The query runs in the token's tenant; tenantless accounts are platform
	// operators and pre-onboarding owners, whose rows no tenant policy admits.
	if tenantID == "" {
		ctx = tenant.BypassContext(ctx)
	} else {
		ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: userID})
	}
	rows, err := c.db.QueryContext(
		ctx,
		`SELECT CASE WHEN COALESCE(u.is_active, TRUE) THEN COALESCE(u.status, '') ELSE 'inactive' END,
		        u.tenant_id IS NULL OR EXISTS (
		          SELECT 1 FROM tenants t
		           WHERE t.id = u.tenant_id AND t.deleted_at IS NULL AND COALESCE(t.is_active, TRUE)
		             AND NOT COALESCE(t.archived, FALSE))
		   FROM workspace_members u
		  WHERE u.id = $1 AND u.deleted_at IS NULL
		    AND u.tenant_id IS NOT DISTINCT FROM NULLIF($2, '')::uuid`,
		userID, tenantID,
	)
	if err != nil {
		logging.LogInfraFailure(ctx, "auth.user_status.query_failed", "auth.dbUserStatusChecker.IsUserActive", "query", err)
		return false, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			logging.LogInfraFailure(ctx, "auth.user_status.rows_failed", "auth.dbUserStatusChecker.IsUserActive", "rows_err", err)
			return false, err
		}
		// Do not cache "not found" — avoids pinning a false negative if the
		// row is momentarily unreadable (e.g. replica lag) rather than truly gone.
		return false, nil
	}
	var status string
	var tenantLive bool
	if err := rows.Scan(&status, &tenantLive); err != nil {
		logging.LogInfraFailure(ctx, "auth.user_status.scan_failed", "auth.dbUserStatusChecker.IsUserActive", "scan", err)
		return false, err
	}
	if err := rows.Err(); err != nil {
		logging.LogInfraFailure(ctx, "auth.user_status.rows_failed", "auth.dbUserStatusChecker.IsUserActive", "rows_err", err)
		return false, err
	}
	active := IsActiveUserStatus(status) && tenantLive
	userStatusDecisionCache.Set(now, cacheKey, active)
	return active, nil
}
