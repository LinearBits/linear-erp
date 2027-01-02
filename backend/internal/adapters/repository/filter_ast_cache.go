package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/LinearBits/linear-erp/internal/pkg/maps"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const filterASTCacheMax = 4096

type compiledFilterAST struct {
	whereSQL string
	args     []any
}

var filterASTCache struct {
	sync.RWMutex
	entries map[string]compiledFilterAST
	keys    []string
	oldest  int
}

func (r *PostgresEntityRepository) compileEntityFilterQuery(
	ctx context.Context,
	entity string,
	filters map[string]any,
	baseIdx int,
) (string, []any, error) {
	if _, ok := filters["company_id"]; ok && entitypolicy.NormalizeEntity(entity) == "user" {
		filters = maps.CloneAnyOrNil(filters)
		rewriteUserCompanyFilter(entity, filters)
	}
	filters = restrictTenantlessSetupAdminReads(ctx, entity, filters)
	filters = normalizeAndScopeEntityFilters(ctx, entity, filters)
	if r != nil && r.db != nil {
		if table, err := r.resolveReadTable(entity); err == nil {
			r.dropUnknownFilterColumns(ctx, table, filters)
			if err := r.checkJSONPathFilterColumns(ctx, table, filters); err != nil {
				return "", nil, err
			}
		}
	}
	if err := r.readCustomFilters(ctx, entity, filters); err != nil {
		return "", nil, err
	}
	filters = entitypolicy.ApplyDefaultArchivedFilter(entity, filters)

	cacheKey, keyErr := filterASTCacheKey(entity, baseIdx, filters)
	if keyErr != nil {
		logEntityAttrFailure(ctx, "filter_ast_cache.key_failed", "repository.compileEntityFilterQuery", "cache_key", "entity", entity, keyErr)
	} else if cached, ok := loadCompiledFilterAST(cacheKey); ok {
		whereSQL, args := applyUserRoleReadCompanyScope(ctx, entity, cached.whereSQL, cloneArgs(cached.args))
		return whereSQL, args, nil
	}

	whereSQL, args, err := buildWhereClauseForEntity(entity, filters, baseIdx)
	if err != nil {
		logEntityAttrFailure(ctx, "filter_ast_cache.compile_failed", "repository.compileEntityFilterQuery", "build_where", "entity", entity, err)
		return "", nil, err
	}
	if keyErr == nil {
		storeCompiledFilterAST(cacheKey, compiledFilterAST{whereSQL: whereSQL, args: cloneArgs(args)})
	}
	whereSQL, args = applyUserRoleReadCompanyScope(ctx, entity, whereSQL, args)
	return whereSQL, args, nil
}

// tenantlessSetupAdminOwnerColumn maps the platform-level entities a
// pre-onboarding (tenant-less) setup_admin can read to the column naming the
// row's owner.
var tenantlessSetupAdminOwnerColumn = map[string]string{
	"user":        "id",
	"userrole":    "member_id",
	"usersession": "user_id",
	"tenant":      "created_by_id",
}

// tenantlessSetupAdminOwner returns the owner column and value that a
// pre-onboarding (tenant-less) setup_admin may use. ok is false when the
// caller is not in that bootstrap state or the entity has no owner pin.
func tenantlessSetupAdminOwner(entity string, scope tenant.Scope) (column, owner string, ok bool) {
	if strings.TrimSpace(scope.TenantID) != "" || !scope.IsSetupAdmin() || scope.IsPlatformSuperUser() {
		return "", "", false
	}
	column, ok = tenantlessSetupAdminOwnerColumn[entitypolicy.NormalizeEntity(entity)]
	if !ok {
		return "", "", false
	}
	owner = strings.TrimSpace(scope.UserID)
	if owner == "" {
		owner = noOwnerColumnID
	}
	return column, owner, true
}

// restrictTenantlessSetupAdminReads limits a self-signup setup_admin that has
// no tenant yet to its own rows. That account keeps database RLS bypass so it
// can bootstrap its workspace, which otherwise let it list every tenant's
// users, role assignments and sessions.
func restrictTenantlessSetupAdminReads(ctx context.Context, entity string, filters map[string]any) map[string]any {
	col, owner, ok := tenantlessSetupAdminOwner(entity, tenant.FromContext(ctx))
	if !ok {
		return filters
	}
	out := make(map[string]any, len(filters)+1)
	for k, v := range filters {
		out[k] = v
	}
	out[col] = owner
	return out
}

func applyUserRoleReadCompanyScope(
	ctx context.Context,
	entity, whereSQL string,
	args []any,
) (string, []any) {
	if entitypolicy.NormalizeEntity(entity) != "userrole" {
		return whereSQL, args
	}
	scope := tenant.FromContext(ctx)
	if tenant.IsTenantAdminRole(scope.Role) || scope.IsSetupAdmin() {
		return whereSQL, args
	}
	companyID := strings.TrimSpace(scope.CompanyID)
	if companyID == "" {
		return whereSQL + " AND (company_id IS NULL OR company_id = '')", args
	}
	args = append(args, companyID)
	return whereSQL + fmt.Sprintf(" AND (company_id = $%d OR company_id IS NULL OR company_id = '')", len(args)), args
}

// compileEntityFilterQuery is a test/helper entry that skips table-metadata
// stripping when no repository pool is attached.
func compileEntityFilterQuery(
	ctx context.Context,
	entity string,
	filters map[string]any,
	baseIdx int,
) (string, []any, error) {
	return (&PostgresEntityRepository{}).compileEntityFilterQuery(ctx, entity, filters, baseIdx)
}

func filterASTCacheKey(entity string, baseIdx int, filters map[string]any) (string, error) {
	prefix := entity + "|" + strconv.Itoa(baseIdx) + "|"
	if len(filters) == 0 {
		return prefix + "{}", nil
	}
	raw, err := json.Marshal(filters)
	if err != nil {
		return "", err
	}
	return prefix + string(raw), nil
}

func loadCompiledFilterAST(key string) (compiledFilterAST, bool) {
	filterASTCache.RLock()
	defer filterASTCache.RUnlock()
	entry, ok := filterASTCache.entries[key]
	return entry, ok
}

func storeCompiledFilterAST(key string, entry compiledFilterAST) {
	filterASTCache.Lock()
	defer filterASTCache.Unlock()
	if filterASTCache.entries == nil {
		filterASTCache.entries = make(map[string]compiledFilterAST)
	}
	if _, exists := filterASTCache.entries[key]; !exists {
		// Retain insertion order for constant-time eviction when the cache is full.
		if len(filterASTCache.keys) == filterASTCacheMax {
			delete(filterASTCache.entries, filterASTCache.keys[filterASTCache.oldest])
			filterASTCache.keys[filterASTCache.oldest] = key
			filterASTCache.oldest = (filterASTCache.oldest + 1) % filterASTCacheMax
		} else {
			filterASTCache.keys = append(filterASTCache.keys, key)
		}
	}
	filterASTCache.entries[key] = entry
}

// InvalidateFilterASTCache clears compiled filter AST entries after schema or
// policy changes so list queries cannot serve stale WHERE clauses.
func InvalidateFilterASTCache() {
	filterASTCache.Lock()
	defer filterASTCache.Unlock()
	filterASTCache.entries = nil
	filterASTCache.keys = nil
	filterASTCache.oldest = 0
}

func cloneArgs(args []any) []any {
	if len(args) == 0 {
		return nil
	}
	out := make([]any, len(args))
	copy(out, args)
	return out
}

// checkJSONPathFilterColumns refuses a JSON path filter (metadata->>'sku') on
// a column the table does not have. The key is written into the SQL as it is,
// so the query used to fail in Postgres and the caller got a 500 naming the
// column; a plain unknown column is dropped, but dropping this one would run
// the list without its filter.
func (r *PostgresEntityRepository) checkJSONPathFilterColumns(ctx context.Context, table string, filters map[string]any) error {
	for key := range filters {
		if col, _, isDot := parseJSONDotPathFilter(key); isDot {
			if exists, known := r.columnExists(ctx, table, col); known && !exists {
				return apperr.BadRequest("invalid json path filter: " + key)
			}
			continue
		}
		column, _, isPath := strings.Cut(key, "->>")
		if !isPath || !safeColumn.MatchString(column) {
			continue
		}
		if exists, known := r.columnExists(ctx, table, column); known && !exists {
			return apperr.BadRequest("invalid json path filter: " + key)
		}
	}
	return nil
}
