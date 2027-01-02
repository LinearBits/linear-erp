package repository

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/maps"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func buildInsertParts(payload map[string]any) ([]string, []string, []any, error) {
	keys := make([]string, 0, len(payload))
	for k := range payload {
		if !safeColumn.MatchString(k) {
			return nil, nil, nil, fmt.Errorf("unsafe insert column: %s", k)
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	vals := make([]string, len(keys))
	args := make([]any, len(keys))
	for idx, k := range keys {
		vals[idx] = "$" + strconv.Itoa(idx+1)
		args[idx] = coerceWholeNumber(payload[k])
	}
	return keys, vals, args, nil
}

// coerceWholeNumber turns a JSON number (float64) that is a whole integer into
// int64 so integer and bigint columns are not bound as double precision.
func coerceWholeNumber(v any) any {
	f, ok := v.(float64)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) {
		return v
	}
	// float64 rounds MaxInt64 up to 2^63, which is outside int64.
	if f >= 1<<63 || f < math.MinInt64 {
		return v
	}
	return int64(f)
}

func asString(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprintf("%v", v)
}

func normalizeCreatePayload(entityKey string, payload map[string]any) map[string]any {
	if payload == nil {
		return map[string]any{}
	}

	return payload
}

func userRoleRequiresAuthUserID(payload map[string]any) bool {
	raw, exists := payload["is_active"]
	if !exists || raw == nil {
		return true
	}
	if active, ok := raw.(bool); ok {
		return active
	}
	return true
}

// unknownPayloadColumns returns the payload keys the target table has no
// column for; callers reject the write rather than lose the fields.
func (r *PostgresEntityRepository) unknownPayloadColumns(ctx context.Context, table string, payload map[string]any) ([]string, error) {
	var unknown []string
	for key := range payload {
		exists, err := r.columnExistsErr(ctx, table, key)
		if err != nil {
			return nil, err
		}
		if !exists {
			unknown = append(unknown, key)
		}
	}
	sort.Strings(unknown)
	return unknown, nil
}

func validateWriteScope(entityKey string, scope tenant.Scope) error {
	// Tenant-bootstrap signup (e.g. publicRegisterCustomer) assigns setup_admin before a tenant exists;
	// JWT scope has no role yet, but request context carries SignupModeTenantBootstrap.
	if entitypolicy.NormalizeEntity(entityKey) == "userrole" &&
		strings.TrimSpace(scope.TenantID) == "" &&
		(scope.SignupMode == tenant.SignupModeTenantBootstrap || scope.IsSetupAdmin()) {
		return nil
	}
	if scope.IsSuperAdmin() || scope.IsSetupAdmin() {
		behavior := entitypolicy.GetBehavior(entityKey)
		if behavior.TenantScoped && strings.TrimSpace(scope.TenantID) == "" {
			return tenant.MissingTenantScopeError(entityKey)
		}
		return nil
	}
	behavior := entitypolicy.GetBehavior(entityKey)
	if behavior.TenantScoped && strings.TrimSpace(scope.TenantID) == "" {
		return tenant.MissingTenantScopeError(entityKey)
	}
	if behavior.CompanyScoped && strings.TrimSpace(scope.CompanyID) == "" {
		key := entitypolicy.NormalizeEntity(entityKey)
		// Audit logs are tenant instrumentation; INSERT may omit company_id until headers catch up.
		if key != "auditlog" || strings.TrimSpace(scope.TenantID) == "" {
			return tenant.MissingCompanyScopeError(entityKey)
		}
	}
	return nil
}

// tenantlessSetupAdminMayRead names the global entities a signup owner without
// a tenant may read: the ones restrictTenantlessSetupAdminReads pins to the
// caller's own rows, and "module", a platform catalogue with no tenant data.
func tenantlessSetupAdminMayRead(entityKey string) bool {
	key := entitypolicy.NormalizeEntity(entityKey)
	if _, pinned := tenantlessSetupAdminOwnerColumn[key]; pinned {
		return true
	}
	return key == "module"
}

func validateReadScope(entityKey string, scope tenant.Scope) error {
	if entitypolicy.NormalizeEntity(entityKey) == "userrole" &&
		strings.TrimSpace(scope.TenantID) == "" &&
		(scope.SignupMode == tenant.SignupModeTenantBootstrap || scope.IsSetupAdmin()) {
		return nil
	}
	behavior := entitypolicy.GetBehavior(entityKey)
	if behavior.Global {
		if scope.IsSuperAdmin() {
			return nil
		}
		if scope.IsSetupAdmin() {
			// A signup owner has no tenant until onboarding creates one, and
			// that account reads with row-level security off. With no tenant
			// there is no tenant predicate either, so "global" read every
			// tenant's rows of the entity. Before it has a tenant it reads
			// only its own account rows (pinned to it by the owner column)
			// and the platform's module catalogue.
			if strings.TrimSpace(scope.TenantID) != "" || tenantlessSetupAdminMayRead(entityKey) {
				return nil
			}
			return tenant.MissingTenantScopeError(entityKey)
		}
	}
	if behavior.TenantScoped && strings.TrimSpace(scope.TenantID) == "" {
		return tenant.MissingTenantScopeError(entityKey)
	}
	if behavior.CompanyScoped && strings.TrimSpace(scope.CompanyID) == "" {
		key := entitypolicy.NormalizeEntity(entityKey)
		if key != "auditlog" || strings.TrimSpace(scope.TenantID) == "" {
			return tenant.MissingCompanyScopeError(entityKey)
		}
	}
	return nil
}

func (r *PostgresEntityRepository) applyWriteDefaults(
	ctx context.Context,
	table string,
	entityKey string,
	payload map[string]any,
	isCreate bool,
) {
	now := time.Now().UTC()

	if isCreate && r.tableHasColumn(ctx, table, "created_at") && payload["created_at"] == nil {
		payload["created_at"] = now
	}
	if actor := strings.TrimSpace(tenant.FromContext(ctx).UserID); actor != "" {
		owners := []string{"updated_by", "updated_by_id"}
		if isCreate {
			owners = append(owners, "created_by", "created_by_id")
		}
		for _, col := range owners {
			if strings.TrimSpace(asString(payload[col])) == "" && r.tableHasColumn(ctx, table, col) {
				payload[col] = actor
			}
		}
	}
	if r.tableHasColumn(ctx, table, "updated_at") && payload["updated_at"] == nil {
		payload["updated_at"] = now
	}
	if isCreate && entitypolicy.ShouldDefaultActive(entityKey) && r.tableHasColumn(ctx, table, "status") {
		if strings.TrimSpace(asString(payload["status"])) == "" {
			payload["status"] = "active"
		}
	}
	if entityKey == "PriceList" || table == "price_lists" {
		normalizePriceListWritePayload(payload)
	}
}

// normalizeProductWritePayload is defined in product_write_normalize.go.

// normalizePriceListWritePayload avoids PostgreSQL 22007 by mapping empty
// date/timestamp strings to NULL before dynamic INSERT/UPDATE.
func normalizePriceListWritePayload(payload map[string]any) {
	if payload == nil {
		return
	}
	normalizeTimestampKey := func(key string) {
		v, ok := payload[key]
		if !ok {
			return
		}
		if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
			payload[key] = nil
		}
	}
	normalizeTimestampKey("effective_from")
	normalizeTimestampKey("effective_to")
	normalizeTimestampKey("valid_from")
	normalizeTimestampKey("valid_to")
}

// dropUnknownFilterColumns removes filter keys that do not exist in the
// target table and are not special query engine/builder instructions.
// This prevents dynamic query crashes when frontend libraries pass generic
// parameters (like is_active) to entities that lack them. A key whose column
// lookup failed is kept: dropping it would run the query without that
// predicate (the tenant, the company, a customer's own rows).
func (r *PostgresEntityRepository) dropUnknownFilterColumns(ctx context.Context, table string, filters map[string]any) {
	if filters == nil {
		return
	}
	specialKeys := map[string]bool{
		"include_deleted":           true,
		"only_deleted":              true,
		"include_archived_products": true,
		"include_archived":          true,
		"__fields":                  true,
		// PERF: lets internal batch callers (export) that discard the total
		// count opt out of the correlated count(*) in listInternalWithTotal.
		"__skip_total":                  true,
		userMemberOfCompanyFilterKey:    true,
		entitypolicy.RowAlternativesKey: true,
	}
	if table == "users" || table == "workspace_members" {
		rewriteUserCompanyFilter("User", filters)
	}
	r.resolveOwnerFilterColumn(ctx, table, filters)
	r.resolveRowAlternatives(ctx, table, filters)
	for key := range filters {
		if key == "tenant_id" || key == "company_id" {
			if r.db == nil {
				continue
			}
			if exists, known := r.columnExists(ctx, table, key); known && !exists {
				delete(filters, key)
			}
			continue
		}
		if specialKeys[key] {
			continue
		}
		if _, _, isDotJSON := parseJSONDotPathFilter(key); isDotJSON || strings.Contains(key, "->>") || strings.HasPrefix(key, customfields.Prefix) {
			// Allow JSONB path expressions like "metadata->>'product_id'" or
			// "raw_payload.is_rfq", and the company's own fields.
			continue
		}
		if exists, known := r.columnExists(ctx, table, key); known && !exists {
			logDroppedFilter(ctx, table, key, "filter")
			delete(filters, key)
		}
	}
}

// noOwnerColumnID matches no row id or user id (ids are UUIDs); it keeps an owner-scoped filter
// fail-closed on tables that record no owner.
const noOwnerColumnID = "-no-owner-"

// resolveOwnerFilterColumn maps the "own" data-scope filter (created_by) onto
// the owner column the table actually has. Without this, tables that only
// have created_by_id (or user_id) silently dropped the filter as an unknown
// column and returned every row to own-scoped roles.
func (r *PostgresEntityRepository) resolveOwnerFilterColumn(ctx context.Context, table string, filters map[string]any) {
	owner, ok := filters["created_by"]
	if !ok || r.db == nil || r.tableHasColumn(ctx, table, "created_by") {
		return
	}
	delete(filters, "created_by")
	for _, col := range []string{"created_by_id", "user_id"} {
		if r.tableHasColumn(ctx, table, col) {
			filters[col] = owner
			return
		}
	}
	filters["id"] = noOwnerColumnID
}

// resolveRowAlternatives maps each alternative of a record scope onto the
// columns the table has. An alternative that names a column the table lacks
// matches nothing: dropping the condition would show the rows it held back.
func (r *PostgresEntityRepository) resolveRowAlternatives(ctx context.Context, table string, filters map[string]any) {
	alternatives, ok := filters[entitypolicy.RowAlternativesKey].(entitypolicy.RowAlternatives)
	if !ok || r.db == nil {
		return
	}
	out := make(entitypolicy.RowAlternatives, len(alternatives))
	for i, alternative := range alternatives {
		row := maps.CloneAny(alternative)
		r.resolveOwnerFilterColumn(ctx, table, row)
		for column := range row {
			if exists, known := r.columnExists(ctx, table, column); known && !exists {
				row = map[string]any{"id": noOwnerColumnID}
				break
			}
		}
		out[i] = row
	}
	filters[entitypolicy.RowAlternativesKey] = out
}

// ---------------------------------------------------------------------------
// Typed repository accessors
// ---------------------------------------------------------------------------
