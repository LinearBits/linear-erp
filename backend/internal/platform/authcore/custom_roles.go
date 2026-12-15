package authcore

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// DBTX is the minimal interface needed by CustomRoleLoader for querying.
// Satisfied by *pgxpool.Pool, pgx.Tx, and *sql.DB.
type DBTX interface {
	QueryContext(ctx context.Context, query string, args ...any) (Rows, error)
}

// Rows is the minimal row scanner interface. Satisfied by *sql.Rows and pgx.Rows.
type Rows interface {
	Next() bool
	Scan(dest ...any) error
	Close() error
	Err() error
}

// CustomRoleLoader loads custom role permissions from the role_permissions table.
type CustomRoleLoader struct {
	db    DBTX
	mu    sync.RWMutex
	cache map[string]*cachedRole
	ttl   time.Duration
}

type cachedRole struct {
	permissions map[string]map[Action]bool
	loadedAt    time.Time
}

// DefaultCustomRoleCacheTTL is the in-process cache lifetime for custom-role
// permissions. DEF-027: kept deliberately short so that, absent cross-instance
// pub/sub invalidation, a revoked grant stops being honored on every replica
// within seconds rather than minutes. Local InvalidateCache (called on edit/
// delete) still gives the mutating instance immediate consistency.
const DefaultCustomRoleCacheTTL = 15 * time.Second

// NewCustomRoleLoader creates a loader with the default short cache TTL.
func NewCustomRoleLoader(db DBTX) *CustomRoleLoader {
	return &CustomRoleLoader{
		db:    db,
		cache: make(map[string]*cachedRole),
		ttl:   DefaultCustomRoleCacheTTL,
	}
}

// LoadCustomRolePermissions loads permissions for a custom role from the
// role_permissions table. Results are cached in memory with a TTL.
func (l *CustomRoleLoader) LoadCustomRolePermissions(
	ctx context.Context,
	roleID string,
) (map[string]map[Action]bool, error) {
	l.mu.RLock()
	if cached, ok := l.cache[roleID]; ok && time.Since(cached.loadedAt) < l.ttl {
		l.mu.RUnlock()
		return cached.permissions, nil
	}
	l.mu.RUnlock()

	scope := tenant.FromContext(ctx)
	if scope.TenantID != "" {
		ctx = tenant.WithScope(ctx, scope)
	}

	rows, err := l.db.QueryContext(
		ctx,
		`SELECT resource, action, granted FROM role_permissions WHERE role_id = $1`,
		roleID,
	)
	if err != nil {
		logging.LogInfraFailure(ctx, "auth.custom_roles.query_failed", "auth.CustomRoleLoader.LoadCustomRolePermissions", "query", err)
		return nil, err
	}
	defer rows.Close()

	perms := make(map[string]map[Action]bool)
	for rows.Next() {
		var resource, action string
		var granted bool
		if err := rows.Scan(&resource, &action, &granted); err != nil {
			logging.LogInfraFailure(ctx, "auth.custom_roles.scan_failed", "auth.CustomRoleLoader.LoadCustomRolePermissions", "scan", err)
			return nil, err
		}
		canonRes := NormalizeResource(resource)
		canonAct := NormalizeAction(action)
		if _, ok := perms[canonRes]; !ok {
			perms[canonRes] = make(map[Action]bool)
		}
		perms[canonRes][canonAct] = granted
	}
	if err := rows.Err(); err != nil {
		logging.LogInfraFailure(ctx, "auth.custom_roles.rows_failed", "auth.CustomRoleLoader.LoadCustomRolePermissions", "rows_err", err)
		return nil, err
	}

	// Empty RLS results look like "no overrides". Cache only when a tenant
	// was applied or at least one grant row was actually read.
	if len(perms) > 0 || scope.TenantID != "" {
		l.mu.Lock()
		l.cache[roleID] = &cachedRole{permissions: perms, loadedAt: time.Now()}
		l.mu.Unlock()
	}

	return perms, nil
}

// InvalidateCache removes a role's cached permissions.
// Should be called after custom role CRUD operations.
func (l *CustomRoleLoader) InvalidateCache(roleID string) {
	l.mu.Lock()
	delete(l.cache, roleID)
	l.mu.Unlock()
}

// InvalidateAll clears the entire cache.
func (l *CustomRoleLoader) InvalidateAll() {
	l.mu.Lock()
	l.cache = make(map[string]*cachedRole)
	l.mu.Unlock()
}

// HasCustomPermission checks if a custom role has a specific permission.
// Falls back to the base role if no custom override exists for the resource.
func (l *CustomRoleLoader) HasCustomPermission(
	ctx context.Context,
	roleID, baseRoleType, resource string,
	action Action,
) (bool, error) {
	perms, err := l.LoadCustomRolePermissions(ctx, roleID)
	if err != nil {
		return false, err
	}

	canonRes := NormalizeResource(resource)
	canonAct := NormalizeAction(string(action))
	rawRes := strings.ToLower(strings.TrimSpace(resource))

	// Check custom overrides first (literal module keys, then canonical keys).
	if resPerms, ok := perms[rawRes]; ok {
		if granted, exists := resPerms[canonAct]; exists {
			return granted, nil
		}
	}
	if resPerms, ok := perms[canonRes]; ok {
		if granted, exists := resPerms[canonAct]; exists {
			return granted, nil
		}
	}

	// Fall back to base role permissions from the static registry
	if baseRoleType != "" {
		return HasPermission(baseRoleType, resource, canonAct), nil
	}

	return false, nil
}
