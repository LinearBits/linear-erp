package authcore

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RolePolicy holds ABAC policy loaded from roles.data_scope / field_permissions / restrictions.
type RolePolicy struct {
	DataScope        map[string]any
	FieldPermissions map[string]map[string]bool
	Restrictions     map[string]any
}

// RolePolicyLoader loads role ABAC policy from the roles table.
type RolePolicyLoader struct {
	db    DBTX
	mu    sync.RWMutex
	cache map[string]*cachedRolePolicy
	ttl   time.Duration
}

type cachedRolePolicy struct {
	policy   *RolePolicy
	loadedAt time.Time
}

// NewRolePolicyLoader creates a loader with the default short cache TTL.
func NewRolePolicyLoader(db DBTX) *RolePolicyLoader {
	return &RolePolicyLoader{
		db:    db,
		cache: make(map[string]*cachedRolePolicy),
		ttl:   DefaultCustomRoleCacheTTL,
	}
}

func rolePolicyCacheKey(roleID, roleType, tenantID string) string {
	if roleID != "" {
		// roleID is a globally-unique UUID; no tenant scoping needed.
		return "id:" + roleID
	}
	// System-role policy is loaded WHERE tenant_id = $1 AND base_role_type = $2, so the
	// cache key MUST include tenantID — otherwise two tenants sharing a base_role_type
	// name (manager/cashier/...) collide and one tenant's ABAC policy poisons the
	// other's (cross-tenant data-scope / field-permission leak).
	return "type:" + tenantID + ":" + roleType
}

// LoadRolePolicy loads ABAC policy for a custom role (by ID) or system role (by type).
func (l *RolePolicyLoader) LoadRolePolicy(
	ctx context.Context,
	roleID, roleType, tenantID string,
) (*RolePolicy, error) {
	if tenantID == "" {
		tenantID = tenant.FromContext(ctx).TenantID
	}
	if tenantID != "" {
		scope := tenant.FromContext(ctx)
		scope.TenantID = tenantID
		ctx = tenant.WithScope(ctx, scope)
	}

	key := rolePolicyCacheKey(roleID, roleType, tenantID)
	l.mu.RLock()
	if cached, ok := l.cache[key]; ok && time.Since(cached.loadedAt) < l.ttl {
		l.mu.RUnlock()
		return cached.policy, nil
	}
	l.mu.RUnlock()

	policy := &RolePolicy{}
	found := false

	if roleID != "" {
		queryCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		rows, err := l.db.QueryContext(queryCtx,
			`SELECT data_scope, field_permissions, restrictions FROM roles WHERE id = $1`,
			roleID,
		)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelError, "auth.role_policy.query_failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "auth.RolePolicyLoader.LoadRolePolicy"),
				slog.String(logging.FieldFailureStep, "query_by_id"),
				slog.String("role_id", roleID),
			)
			return nil, err
		}
		policy, found, err = scanRolePolicyRow(rows)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelError, "auth.role_policy.scan_failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "auth.RolePolicyLoader.LoadRolePolicy"),
				slog.String(logging.FieldFailureStep, "scan_by_id"),
				slog.String("role_id", roleID),
			)
			return nil, err
		}
	} else if roleType != "" && tenantID != "" {
		queryCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		// Only the tenant's own system-role row carries a system role's policy.
		// A custom role is also stored with base_role_type = its base, and its
		// policy belongs to its holders (loaded by id above), never to everyone
		// holding the plain base role.
		rows, err := l.db.QueryContext(queryCtx,
			`SELECT data_scope, field_permissions, restrictions FROM roles
			 WHERE tenant_id = $1 AND base_role_type = $2
			   AND is_system_role = true AND deleted_at IS NULL
			 LIMIT 1`,
			tenantID, roleType,
		)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelError, "auth.role_policy.query_failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "auth.RolePolicyLoader.LoadRolePolicy"),
				slog.String(logging.FieldFailureStep, "query_by_type"),
				slog.String("role_type", roleType),
				slog.String("tenant_id", tenantID),
			)
			return nil, err
		}
		policy, found, err = scanRolePolicyRow(rows)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelError, "auth.role_policy.scan_failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "auth.RolePolicyLoader.LoadRolePolicy"),
				slog.String(logging.FieldFailureStep, "scan_by_type"),
				slog.String("role_type", roleType),
				slog.String("tenant_id", tenantID),
			)
			return nil, err
		}
	}

	// An empty RLS result looks identical to "no policy". Only cache when the
	// tenant GUC was applied or a real row was read — otherwise a later
	// scoped retry would inherit "allow all".
	if found || tenantID != "" {
		l.storePolicy(key, policy)
	}
	return policy, nil
}

func scanRolePolicyRow(rows Rows) (*RolePolicy, bool, error) {
	defer rows.Close()
	policy := &RolePolicy{}
	if !rows.Next() {
		return policy, false, rows.Err()
	}
	var dataScopeRaw, fieldPermsRaw, restrictionsRaw []byte
	if err := rows.Scan(&dataScopeRaw, &fieldPermsRaw, &restrictionsRaw); err != nil {
		return nil, false, err
	}
	if len(dataScopeRaw) > 0 && string(dataScopeRaw) != "null" {
		dataScope, err := parseRoleDataScope(dataScopeRaw)
		if err != nil {
			return nil, false, err
		}
		policy.DataScope = dataScope
	}
	if len(fieldPermsRaw) > 0 && string(fieldPermsRaw) != "null" {
		perms, err := parseFieldPermissions(fieldPermsRaw)
		if err != nil {
			return nil, false, fmt.Errorf("parse role field_permissions: %w", err)
		}
		policy.FieldPermissions = perms
	}
	if len(restrictionsRaw) > 0 && string(restrictionsRaw) != "null" {
		if err := json.Unmarshal(restrictionsRaw, &policy.Restrictions); err != nil {
			return nil, false, fmt.Errorf("parse role restrictions: %w", err)
		}
	}
	return policy, true, rows.Err()
}

// parseFieldPermissions reads roles.field_permissions, shaped
// {resource: {field: bool}} (false = hidden), keyed by canonical resource. The
// fields under "resource:edit" are only kept from being written.
func parseFieldPermissions(raw []byte) (map[string]map[string]bool, error) {
	var entries map[string]map[string]bool
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, err
	}
	out := make(map[string]map[string]bool, len(entries))
	for key, fields := range entries {
		resource, readOnly := strings.CutSuffix(key, readOnlySuffix)
		canon := resolveResource(resource)
		if readOnly {
			canon += readOnlySuffix
		}
		if out[canon] == nil {
			out[canon] = make(map[string]bool, len(fields))
		}
		for field, allowed := range fields {
			out[canon][field] = allowed
		}
	}
	return out, nil
}

func (l *RolePolicyLoader) storePolicy(key string, policy *RolePolicy) {
	l.mu.Lock()
	l.cache[key] = &cachedRolePolicy{policy: policy, loadedAt: time.Now()}
	l.mu.Unlock()
}

// InvalidateCache removes the cached policy for a custom role by UUID.
// It is a no-op when roleID is empty.
func (l *RolePolicyLoader) InvalidateCache(roleID string) {
	if roleID == "" {
		return
	}
	l.mu.Lock()
	delete(l.cache, "id:"+roleID)
	l.mu.Unlock()
}

// InvalidateAll clears the entire policy cache.
func (l *RolePolicyLoader) InvalidateAll() {
	l.mu.Lock()
	l.cache = make(map[string]*cachedRolePolicy)
	l.mu.Unlock()
}

// parseRoleDataScope reads roles.data_scope, a text column holding either the
// JSON object {"type": "own"} or the bare type ("own"). A bare type used to
// fail the parse, and every permission check of the role then answered 403.
func parseRoleDataScope(raw []byte) (map[string]any, error) {
	var scope map[string]any
	if err := json.Unmarshal(raw, &scope); err == nil {
		return scope, nil
	}
	var bare string
	if err := json.Unmarshal(raw, &bare); err == nil {
		raw = []byte(bare)
	}
	t := strings.ToLower(strings.TrimSpace(string(raw)))
	if t == "" || strings.ContainsAny(t, "{}[]\"") {
		return nil, fmt.Errorf("parse role data_scope: unsupported value %q", string(raw))
	}
	return map[string]any{"type": t}, nil
}
