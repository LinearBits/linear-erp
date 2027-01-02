package repository

import (
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/sqlbuilder"
	"github.com/LinearBits/linear-erp/internal/pkg/maps"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// jsonPathFilterKey is the one JSON path form a filter key may take: a column
// and a quoted key, e.g. metadata->>'product_id'.
var jsonPathFilterKey = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*->>'[a-zA-Z_][a-zA-Z0-9_]*'$`)

// jsonDotPathFilterKey matches safe single-level dot-notation JSONB filter keys
// permitted by entitypolicy.ValidateFilterFields (e.g. raw_payload.is_rfq).
var jsonDotPathFilterKey = regexp.MustCompile(`^(metadata|raw_payload)\.([a-zA-Z_][a-zA-Z0-9_]*)$`)

func parseJSONDotPathFilter(key string) (column, field string, ok bool) {
	m := jsonDotPathFilterKey.FindStringSubmatch(key)
	if len(m) != 3 {
		return "", "", false
	}
	return m[1], m[2], true
}

const (
	includeDeletedFilterKey = "include_deleted"
	onlyDeletedFilterKey    = "only_deleted"
	// ProductVariant-only hint: when true, skip parent product archived/deleted guard.
	includeArchivedProductsFilterKey = "include_archived_products"
	includeArchivedFilterKey         = "include_archived"
)

// injectIncludeArchived returns a copy of filters, with "include_archived" set
// to true when requested so ApplyDefaultArchivedFilter skips the default
// archived=false. The compile steps after it delete and rewrite keys
// (__fields, unknown columns, created_by), which must not reach the caller's
// map: a caller that reuses it for a count and a page would lose them.
func injectIncludeArchived(filters map[string]any, includeArchived bool) map[string]any {
	if !includeArchived {
		return maps.CloneAnyOrNil(filters)
	}
	out := maps.CloneAny(filters)
	out[includeArchivedFilterKey] = true
	return out
}

func boolFilterValue(v any) bool {
	switch value := v.(type) {
	case bool:
		return value
	case string:
		return strings.EqualFold(strings.TrimSpace(value), "true")
	default:
		return false
	}
}

// buildWhereClauseForEntity applies entity-specific WHERE rules, then defers to buildWhereClause.
func buildWhereClauseForEntity(entity string, filters map[string]any, baseIdx int) (string, []any, error) {
	entityKey := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(entity), "_", ""))
	entityKey = strings.ReplaceAll(entityKey, "-", "")
	if entityKey == "product" {
		if filters["category_id"] != nil || filters["barcode"] != nil {
			return buildCatalogWhereClause(entity, filters, baseIdx)
		}
	}
	// Variants should not surface rows for deleted or archived parent products (catalog list UX).
	if entityKey == "productvariant" {
		filtersCopy := maps.CloneAnyOrNil(filters)
		includeArchivedProducts := boolFilterValue(filtersCopy[includeArchivedProductsFilterKey])
		delete(filtersCopy, includeArchivedProductsFilterKey)

		var whereSQL string
		var args []any
		var err error
		if filtersCopy["barcode"] != nil {
			whereSQL, args, err = buildCatalogWhereClause(entity, filtersCopy, baseIdx)
		} else {
			whereSQL, args, err = buildWhereClause(entity, filtersCopy, baseIdx)
		}
		if err != nil {
			return "", nil, err
		}
		if includeArchivedProducts {
			return whereSQL, args, nil
		}
		parentActive := `EXISTS (SELECT 1 FROM "products" p WHERE p."id" = "product_variants"."product_id" AND p."tenant_id" = "product_variants"."tenant_id" AND p."company_id" = "product_variants"."company_id" AND p."deleted_at" IS NULL AND COALESCE(p."archived", false) = false)`
		where := whereSQL + " AND " + parentActive
		return where, args, nil
	}
	if companyID, ok := filters[userMemberOfCompanyFilterKey]; ok && entityKey == "user" {
		filtersCopy := maps.CloneAnyOrNil(filters)
		delete(filtersCopy, userMemberOfCompanyFilterKey)
		whereSQL, args, err := buildWhereClause(entity, filtersCopy, baseIdx)
		if err != nil {
			return "", nil, err
		}
		args = append(args, companyID)
		return whereSQL + " AND " + userCompanyMembershipPart(baseIdx+len(args)-1), args, nil
	}
	if entityKey == "document" {
		if pid, has := filters["product_id"]; has {
			filtersCopy := maps.CloneAnyOrNil(filters)
			delete(filtersCopy, "product_id")
			filtersCopy["entity_type"] = "Product"
			filtersCopy["entity_id"] = pid
			return buildWhereClause(entity, filtersCopy, baseIdx)
		}
	}
	return buildWhereClause(entity, filters, baseIdx)
}

func buildWhereClause(entity string, filters map[string]any, baseIdx int) (string, []any, error) {
	parts, args, err := buildWhereParts(entity, filters, baseIdx)
	if err != nil {
		return "", nil, err
	}
	return sqlbuilder.WhereAND(parts), args, nil
}

// buildCatalogWhereClause applies product/variant-specific barcode and category filters.
func buildCatalogWhereClause(entity string, filters map[string]any, baseIdx int) (string, []any, error) {
	filtersCopy := maps.CloneAnyOrNil(filters)
	catVal, hasCat := filtersCopy["category_id"]
	barcodeVal, hasBarcode := filtersCopy["barcode"]
	if hasCat {
		delete(filtersCopy, "category_id")
	}
	if hasBarcode {
		delete(filtersCopy, "barcode")
	}
	parts, args, err := buildWhereParts(entity, filtersCopy, baseIdx)
	if err != nil {
		return "", nil, err
	}
	if hasBarcode {
		barcodePart, barcodeArgs, err := buildCatalogBarcodeParts(barcodeVal, baseIdx+len(args))
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, barcodePart)
		args = append(args, barcodeArgs...)
	}
	if hasCat {
		catPart, catArgs, err := buildProductCategoryParts(catVal, baseIdx+len(args))
		if err != nil {
			return "", nil, err
		}
		parts = append(parts, catPart)
		args = append(args, catArgs...)
	}
	return sqlbuilder.WhereAND(parts), args, nil
}

// buildCatalogBarcodeParts matches primary barcode or any entry in barcodes TEXT[].
func buildCatalogBarcodeParts(v any, placeholder int) (string, []any, error) {
	s := strings.TrimSpace(fmt.Sprint(v))
	sLower := strings.ToLower(s)
	if s == "" || s == "<nil>" || sLower == "undefined" || sLower == "null" {
		return "", nil, fmt.Errorf("empty barcode filter")
	}
	p := pgkit.LiteralSQL(strconv.Itoa(placeholder))
	frag := pgkit.FormatSQL(
		`(TRIM(COALESCE(barcode, '')) = $%[1]s OR $%[1]s = ANY(COALESCE(barcodes, '{}'::text[]))
OR TRIM(COALESCE(packaging->>'package_barcode', '')) = $%[1]s
OR EXISTS (
  SELECT 1 FROM jsonb_array_elements(COALESCE(packaging->'additional_packages', '[]'::jsonb)) AS pkg
  WHERE TRIM(COALESCE(pkg->>'package_barcode', pkg->>'barcode', '')) = $%[1]s
)
OR EXISTS (
  SELECT 1 FROM jsonb_array_elements(COALESCE(packaging->'inner_packages', '[]'::jsonb)) AS pkg
  WHERE TRIM(COALESCE(pkg->>'package_barcode', pkg->>'barcode', '')) = $%[1]s
))`,
		p,
	).SQL()
	return frag, []any{s}, nil
}

// buildProductCategoryParts builds SQL for filtering by catalog membership: legacy category_id
// or any id in category_ids (JSONB array of strings).
func buildProductCategoryParts(v any, placeholder int) (string, []any, error) {
	if opMap, ok := v.(map[string]any); ok {
		if inVal, hasIn := opMap["$in"]; hasIn {
			sl, err := toSlice(inVal)
			if err != nil || len(sl) == 0 {
				return "", nil, fmt.Errorf("invalid $in for category_id")
			}
			ids := make([]string, 0, len(sl))
			for _, x := range sl {
				s := strings.TrimSpace(fmt.Sprint(x))
				if s != "" {
					ids = append(ids, s)
				}
			}
			if len(ids) == 0 {
				return "", nil, fmt.Errorf("empty category_id $in")
			}
			p := pgkit.LiteralSQL(strconv.Itoa(placeholder))
			frag := pgkit.FormatSQL(
				"(category_id = ANY($%[1]s::text[]) OR EXISTS (SELECT 1 FROM jsonb_array_elements_text(COALESCE(category_ids, '[]'::jsonb)) AS elem WHERE elem = ANY($%[1]s::text[])))",
				p,
			).SQL()
			return frag, []any{ids}, nil
		}
	}
	s := strings.TrimSpace(fmt.Sprint(v))
	sLower := strings.ToLower(s)
	if s == "" || s == "<nil>" || sLower == "undefined" || sLower == "null" {
		return "(category_id IS NULL AND COALESCE(category_ids, '[]'::jsonb) = '[]'::jsonb)", nil, nil
	}
	frag := fmt.Sprintf(
		"(category_id = $%d OR (COALESCE(category_ids, '[]'::jsonb) @> jsonb_build_array($%d::text)))",
		placeholder, placeholder,
	)
	return frag, []any{s}, nil
}

func buildWhereParts(entity string, filters map[string]any, baseIdx int) ([]string, []any, error) {
	entityKey := normalizeEntityKey(entity)
	includeDeleted := boolFilterValue(filters[includeDeletedFilterKey])
	onlyDeleted := boolFilterValue(filters[onlyDeletedFilterKey])

	parts := make([]string, 0, len(filters)+1)
	if onlyDeleted && !entitypolicy.IsSoftDeletable(entityKey) {
		// No deleted_at column: nothing is deleted. The predicate used to be
		// written anyway and failed in Postgres (a 500).
		parts = append(parts, "FALSE")
	} else if onlyDeleted {
		parts = append(parts, "deleted_at IS NOT NULL")
	} else if !includeDeleted && entitypolicy.IsSoftDeletable(entityKey) {
		parts = append(parts, "deleted_at IS NULL")
	}
	args := make([]any, 0, len(filters)*2)

	if len(filters) > 0 {
		keys := make([]string, 0, len(filters))
		for k := range filters {
			if k == includeDeletedFilterKey || k == onlyDeletedFilterKey || k == includeArchivedProductsFilterKey ||
				k == includeArchivedFilterKey {
				continue
			}
			if !safeColumn.MatchString(k) && !strings.HasPrefix(k, customfields.Prefix) {
				if _, jsonKey, isDot := parseJSONDotPathFilter(k); isDot {
					if entitypolicy.IsSecretField(jsonKey) || entitypolicy.IsSecretInput(jsonKey) {
						return nil, nil, apperr.BadRequest("invalid json path filter: " + k)
					}
				} else {
					if !strings.Contains(k, "->>") {
						return nil, nil, apperr.BadRequest("invalid filter field: " + k)
					}
					// The key is written into the SQL as it is, and it comes from the
					// request past the filter allowlist: anything but column->>'key'
					// on a column that is not a secret, naming a key that is not a
					// secret, is refused.
					column, jsonKey, _ := strings.Cut(k, "->>")
					trimmedJSONKey := strings.Trim(jsonKey, "'")
					if !jsonPathFilterKey.MatchString(k) || entitypolicy.IsSecretField(column) ||
						entitypolicy.IsSecretField(trimmedJSONKey) || entitypolicy.IsSecretInput(trimmedJSONKey) {
						return nil, nil, apperr.BadRequest("invalid json path filter: " + k)
					}
				}
			}
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v := filters[k]

			if k == entitypolicy.RowAlternativesKey {
				part, na, err := buildRowAlternatives(v, baseIdx, args)
				if err != nil {
					return nil, nil, err
				}
				parts = append(parts, part)
				args = na
				continue
			}
			if strings.HasPrefix(k, customfields.Prefix) {
				part, na, err := buildCustomFilter(k, v, baseIdx, args)
				if err != nil {
					return nil, nil, err
				}
				parts = append(parts, part)
				args = na
				continue
			}
			// A JSON path key (metadata->>'product_id') was checked above and is
			// used as written.
			//
			// PERFORMANCE: predicates of the form `metadata->>'key' = $n` are NOT
			// indexable by the default GIN index on the jsonb column and force a
			// sequential scan plus per-row JSON extraction. They are fine for
			// admin/ad-hoc queries but expensive on hot, high-volume paths. For any
			// frequently filtered JSON key, add a matching expression (B-tree) index
			// in a migration, e.g.:
			//   CREATE INDEX idx_<table>_meta_product_id
			//     ON <table> ((metadata->>'product_id'));
			// Index creation must live in a migration; it cannot be done from here.
			columnExpr := k
			if col, jsonKey, isDot := parseJSONDotPathFilter(k); isDot {
				if _, isOp := v.(map[string]any); isOp {
					columnExpr = fmt.Sprintf("(%s->>'%s')", col, jsonKey)
				} else if v == nil {
					parts = append(parts, fmt.Sprintf("((%s->'%s') IS NULL OR (%s->'%s') = 'null'::jsonb)", col, jsonKey, col, jsonKey))
					continue
				} else {
					rawJSON, err := json.Marshal(map[string]any{jsonKey: v})
					if err != nil {
						return nil, nil, apperr.BadRequest("invalid json path filter: " + k)
					}
					parts = append(parts, fmt.Sprintf("%s @> $%d::jsonb", col, baseIdx+len(args)))
					args = append(args, string(rawJSON))
					continue
				}
			}

			if (k == "tenant_id" || k == "company_id") && entitypolicy.IncludesNullTenantRows(entityKey) {
				// Global entities surface both tenant-owned rows AND platform-seeded rows
				// (tenant_id IS NULL) in a single query.  The OR-NULL predicate below is
				// intentional for the following entity types:
				//
				//   Legitimate reference data (platform-seeded, shared across all tenants):
				//     - module            (modules)                  — plugin catalogue
				//     - currency          (currencies)               — ISO currency codes
				//     - taxrate/taxrule   (tax_rules)                — default tax rates
				//     - role              (roles)                    — built-in system roles
				//     - platformlogictemplate    (platform_logic_templates)
				//     - platformworkflowtemplate (platform_workflow_templates)
				//     - cashtransactionreason    (cash_transaction_reasons)
				//       Tenant-scoped creates inject tenant_id in Create (postgres_entity_repository_crud.go).
				//
				//   Platform-admin observability tables (SysAdmin*, TrafficRule,
				//   DataAnonymizationRule, FeatureFlag): intentionally cross-tenant;
				//   access gated by platform_admin RBAC.
				//
				// See docs/reviews/global-entity-audit.md for the full audit.
				//
				// tenant_id is uuid (migration 000241); do not compare to '' — Postgres rejects
				// ''::uuid. company_id remains text and may still be stored as empty string.
				if k == "tenant_id" {
					parts = append(
						parts,
						fmt.Sprintf(
							"(%s = $%d OR %s IS NULL)",
							columnExpr,
							baseIdx+len(args),
							columnExpr,
						),
					)
				} else {
					parts = append(
						parts,
						fmt.Sprintf(
							"(%s = $%d OR %s IS NULL OR %s = '')",
							columnExpr,
							baseIdx+len(args),
							columnExpr,
							columnExpr,
						),
					)
				}
				args = append(args, v)
				continue
			}
			if opMap, ok := v.(map[string]any); ok {
				if inVal, hasIn := opMap["$in"]; hasIn {
					frag, na, err := buildRelationFilter(columnExpr, inVal, baseIdx, args)
					if err != nil {
						return nil, nil, err
					}
					parts = append(parts, frag)
					args = na
					if len(opMap) == 1 {
						continue
					}
					opMap = maps.CloneAny(opMap)
					delete(opMap, "$in")
				}
				if len(opMap) > 0 {
					frags, na, err := buildNumericFilter(columnExpr, opMap, baseIdx, args)
					if err != nil {
						return nil, nil, err
					}
					parts = append(parts, frags...)
					args = na
				}
				continue
			}
			if v == nil {
				parts = append(parts, columnExpr+" IS NULL")
				continue
			}
			if s, ok := v.(string); ok && s == noOwnerColumnID {
				parts = append(parts, "FALSE")
				continue
			}
			parts = append(parts, columnExpr+" = $"+strconv.Itoa(baseIdx+len(args)))
			args = append(args, v)
		}
	}

	return parts, args, nil
}

// buildRowAlternatives compiles a record scope of several conditions. Only the
// server's own type is accepted: a list a client sent under the key is not
// one.
func buildRowAlternatives(v any, baseIdx int, args []any) (string, []any, error) {
	alternatives, ok := v.(entitypolicy.RowAlternatives)
	if !ok {
		return "", nil, apperr.BadRequest("invalid filter field: " + entitypolicy.RowAlternativesKey)
	}
	part, err := alternatives.SQL(
		func(column string) (string, error) {
			if !safeColumn.MatchString(column) {
				return "", apperr.BadRequest("invalid filter field: " + column)
			}
			return column, nil
		},
		func(value any) string {
			args = append(args, value)
			return fmt.Sprintf("$%d", baseIdx+len(args)-1)
		},
	)
	return part, args, err
}

func toSlice(v any) ([]any, error) {
	if v == nil {
		return nil, fmt.Errorf("nil value")
	}
	switch val := v.(type) {
	case []any:
		return val, nil
	case []string:
		out := make([]any, len(val))
		for i, s := range val {
			out[i] = s
		}
		return out, nil
	default:
		rv := reflect.ValueOf(v)
		if rv.Kind() != reflect.Slice {
			return nil, fmt.Errorf("not a slice")
		}
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = rv.Index(i).Interface()
		}
		return out, nil
	}
}
