package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// buildAdvancedQuerySQL converts the AdvancedQuery map (sent by the frontend as req.Query)
// into additional SQL WHERE fragments that are ANDed together.
//
// Supported keys in advQuery:
//   - "custom_rules"         – []map[string]any with fields: field, operator, value, field_type
//   - "facets"               – map[string]any where each value is a []any of allowed values
//   - "autocomplete_filters" – []map[string]any with fields: field, value
//
// The "preset_filters" and "include_archived" keys are intentionally ignored here; they are
// handled elsewhere (preset filters are client-side only; include_archived is injected into
// the filters map by injectIncludeArchived before calling compileEntityFilterQuery).
//
// Returns a SQL fragment that starts with " AND …" (or "" when nothing applies), plus the
// updated args slice and any error.
func buildAdvancedQuerySQL(
	ctx context.Context,
	checker tableColumnChecker,
	table string,
	advQuery map[string]any,
	baseIdx int,
	args []any,
) (string, []any, error) {
	if len(advQuery) == 0 {
		return "", args, nil
	}

	var parts []string
	var err error

	args, parts, err = appendCustomRulesSQL(ctx, checker, table, advQuery["custom_rules"], baseIdx, args, parts)
	if err != nil {
		return "", nil, err
	}

	args, parts, err = appendFacetsSQL(ctx, checker, table, advQuery["facets"], baseIdx, args, parts)
	if err != nil {
		return "", nil, err
	}

	args, parts = appendAutocompleteFiltersSQL(
		ctx,
		checker,
		table,
		advQuery["autocomplete_filters"],
		baseIdx,
		args,
		parts,
	)

	if len(parts) == 0 {
		return "", args, nil
	}
	return " AND (" + strings.Join(parts, " AND ") + ")", args, nil
}

// ---------- custom_rules ----------

func appendCustomRulesSQL(
	ctx context.Context,
	checker tableColumnChecker,
	table string,
	rawRules any,
	baseIdx int,
	args []any,
	parts []string,
) ([]any, []string, error) {
	rules, ok := rawRules.([]any)
	if !ok || len(rules) == 0 {
		return args, parts, nil
	}
	for _, r := range rules {
		rule, ok := r.(map[string]any)
		if !ok {
			continue
		}
		field, _ := rule["field"].(string)
		field = strings.TrimSpace(field)
		if field == "" {
			continue
		}
		// A rule that cannot be applied is refused, not skipped: skipping it
		// returned the whole list as if it were the filtered one.
		if !isRuleColumn(field) {
			return args, parts, apperr.BadRequest(fmt.Sprintf("invalid filter rule field: %q", field))
		}
		// A field the table does not store (a column the page computes) has
		// nothing to compare on the server.
		if !checker.tableHasColumn(ctx, table, field) {
			logDroppedFilter(ctx, table, field, "rule")
			continue
		}
		operator, _ := rule["operator"].(string)
		operator = strings.TrimSpace(strings.ToLower(operator))
		if !customRuleOperators[operator] {
			return args, parts, apperr.BadRequest(fmt.Sprintf("unsupported filter rule operator %q on %s", operator, field))
		}
		value := rule["value"]
		fieldTypeHint := declaredFieldTypeFromAdvancedRule(rule)
		if operator == "in" || operator == "not_in" {
			if err := checkValueListSize(field, value); err != nil {
				return args, parts, err
			}
		}
		frag, newArgs, ok := buildCustomRuleFragment(field, operator, value, fieldTypeHint, baseIdx, args)
		if !ok {
			continue
		}
		args = newArgs
		parts = append(parts, frag)
	}
	return args, parts, nil
}

// buildCustomRuleFragment returns the SQL fragment for a single rule.
// ok=false means the operator/value combination cannot be expressed (skip it).
// fieldTypeHint is optional metadata from the client (fieldType / field_type), e.g. "boolean", "number".
func buildCustomRuleFragment(
	field, operator string,
	value any,
	fieldTypeHint string,
	baseIdx int,
	args []any,
) (string, []any, bool) {
	ph := func() int { return baseIdx + len(args) }

	switch operator {
	case "contains":
		str := fmt.Sprint(value)
		frag := fmt.Sprintf("strpos(lower(COALESCE(%s::text, '')), lower($%d::text)) > 0", field, ph())
		return frag, append(args, str), true

	case "not_contains":
		str := fmt.Sprint(value)
		frag := fmt.Sprintf("strpos(lower(COALESCE(%s::text, '')), lower($%d::text)) = 0", field, ph())
		return frag, append(args, str), true

	// starts_with/ends_with compare the text itself: a LIKE pattern built
	// from the value treated its % and _ as wildcards ("50%" matched "500").
	case "starts_with":
		str := fmt.Sprint(value)
		frag := fmt.Sprintf("left(lower(COALESCE(%s::text, '')), char_length($%d::text)) = lower($%d::text)", field, ph(), ph())
		return frag, append(args, str), true

	case "ends_with":
		str := fmt.Sprint(value)
		frag := fmt.Sprintf("right(lower(COALESCE(%s::text, '')), char_length($%d::text)) = lower($%d::text)", field, ph(), ph())
		return frag, append(args, str), true

	case "equals", "=":
		if b, ok := coerceComparableBool(value, fieldTypeHint); ok {
			frag := fmt.Sprintf("%s = $%d", field, ph())
			return frag, append(args, b), true
		}
		if n, ok := coerceComparableFloat(value, fieldTypeHint); ok {
			frag := fmt.Sprintf("%s = $%d", field, ph())
			return frag, append(args, n), true
		}
		str := fmt.Sprint(value)
		if str == "" || strings.EqualFold(str, "null") || strings.EqualFold(str, "<nil>") {
			return field + " IS NULL", args, true
		}
		frag := fmt.Sprintf("%s = $%d", field, ph())
		return frag, append(args, str), true

	case "not_equals", "!=":
		if b, ok := coerceComparableBool(value, fieldTypeHint); ok {
			return fmt.Sprintf("(%s IS DISTINCT FROM $%d)", field, ph()), append(args, b), true
		}
		if n, ok := coerceComparableFloat(value, fieldTypeHint); ok {
			return fmt.Sprintf("(%s IS DISTINCT FROM $%d)", field, ph()), append(args, n), true
		}
		str := fmt.Sprint(value)
		if str == "" || strings.EqualFold(str, "null") || strings.EqualFold(str, "<nil>") {
			return field + " IS NOT NULL", args, true
		}
		frag := fmt.Sprintf("(%s != $%d OR %s IS NULL)", field, ph(), field)
		return frag, append(args, str), true

	case "greater_than", ">":
		if n, ok := coerceComparableFloat(value, fieldTypeHint); ok {
			frag := fmt.Sprintf("%s > $%d", field, ph())
			return frag, append(args, n), true
		}
		frag := fmt.Sprintf("%s > $%d", field, ph())
		return frag, append(args, fmt.Sprint(value)), true

	case "greater_than_or_equal", ">=":
		if n, ok := coerceComparableFloat(value, fieldTypeHint); ok {
			frag := fmt.Sprintf("%s >= $%d", field, ph())
			return frag, append(args, n), true
		}
		frag := fmt.Sprintf("%s >= $%d", field, ph())
		return frag, append(args, fmt.Sprint(value)), true

	case "less_than", "<":
		if n, ok := coerceComparableFloat(value, fieldTypeHint); ok {
			frag := fmt.Sprintf("%s < $%d", field, ph())
			return frag, append(args, n), true
		}
		frag := fmt.Sprintf("%s < $%d", field, ph())
		return frag, append(args, fmt.Sprint(value)), true

	case "less_than_or_equal", "<=":
		if n, ok := coerceComparableFloat(value, fieldTypeHint); ok {
			frag := fmt.Sprintf("%s <= $%d", field, ph())
			return frag, append(args, n), true
		}
		frag := fmt.Sprintf("%s <= $%d", field, ph())
		return frag, append(args, fmt.Sprint(value)), true

	case "before":
		if n, ok := coerceComparableFloat(value, fieldTypeHint); ok {
			frag := fmt.Sprintf("%s < $%d", field, ph())
			return frag, append(args, n), true
		}
		frag := fmt.Sprintf("%s < $%d", field, ph())
		return frag, append(args, fmt.Sprint(value)), true

	case "after":
		if n, ok := coerceComparableFloat(value, fieldTypeHint); ok {
			frag := fmt.Sprintf("%s > $%d", field, ph())
			return frag, append(args, n), true
		}
		frag := fmt.Sprintf("%s > $%d", field, ph())
		return frag, append(args, fmt.Sprint(value)), true

	case "is_set":
		return fmt.Sprintf("(%s IS NOT NULL AND %s::text != '')", field, field), args, true

	case "is_not_set":
		return fmt.Sprintf("(%s IS NULL OR %s::text = '')", field, field), args, true

	case "in":
		vals := toStringSlice(value)
		if len(vals) == 0 {
			return "", args, false
		}
		list, args := valueListSQL(vals, baseIdx, args)
		return fmt.Sprintf("%s IN (%s)", field, list), args, true

	case "not_in":
		vals := toStringSlice(value)
		if len(vals) == 0 {
			return "", args, false
		}
		list, args := valueListSQL(vals, baseIdx, args)
		return fmt.Sprintf("(%s NOT IN (%s) OR %s IS NULL)", field, list, field), args, true
	}

	return "", args, false
}

// customRuleOperators are the operators buildCustomRuleFragment knows.
var customRuleOperators = map[string]bool{
	"contains": true, "not_contains": true, "starts_with": true, "ends_with": true,
	"equals": true, "=": true, "not_equals": true, "!=": true,
	"greater_than": true, ">": true, "greater_than_or_equal": true, ">=": true,
	"less_than": true, "<": true, "less_than_or_equal": true, "<=": true,
	"before": true, "after": true, "is_set": true, "is_not_set": true,
	"in": true, "not_in": true,
}

// maxRuleListValues caps the values of one in/not_in rule or facet, as $in
// filters are capped: each value is a bind parameter.
const maxRuleListValues = 500

func checkValueListSize(field string, value any) error {
	if n := len(toStringSlice(value)); n > maxRuleListValues {
		return apperr.BadRequest(fmt.Sprintf("too many values for %s: %d (max %d)", field, n, maxRuleListValues))
	}
	return nil
}

// valueListSQL appends one placeholder per value and returns them as a list
// ("$3, $4"). Each placeholder takes the type of the column it is compared
// with, so one list filters a text, numeric, date, uuid or boolean column; a
// text[] parameter would be refused on all but the first ("operator does not
// exist: numeric = text"). A value the column cannot hold is the client's
// mistake (invalid input, 400).
func valueListSQL(vals []string, baseIdx int, args []any) (string, []any) {
	placeholders := make([]string, len(vals))
	for i, v := range vals {
		placeholders[i] = fmt.Sprintf("$%d", baseIdx+len(args))
		args = append(args, v)
	}
	return strings.Join(placeholders, ", "), args
}

// ---------- facets ----------

func appendFacetsSQL(
	ctx context.Context,
	checker tableColumnChecker,
	table string,
	rawFacets any,
	baseIdx int,
	args []any,
	parts []string,
) ([]any, []string, error) {
	facets, ok := rawFacets.(map[string]any)
	if !ok || len(facets) == 0 {
		return args, parts, nil
	}
	// Sort keys for deterministic SQL (helps caching and testing).
	keys := make([]string, 0, len(facets))
	for k := range facets {
		keys = append(keys, k)
	}
	sortStrings(keys)
	for _, key := range keys {
		field := strings.TrimSpace(key)
		if !isRuleColumn(field) {
			return args, parts, apperr.BadRequest(fmt.Sprintf("invalid facet field: %q", field))
		}
		vals := toStringSlice(facets[key])
		if len(vals) == 0 {
			continue
		}
		if err := checkValueListSize(field, vals); err != nil {
			return args, parts, err
		}
		if !checker.tableHasColumn(ctx, table, field) {
			// A list may be grouped by a key kept in metadata / raw_payload
			// (validateGroupedQueryField). Picking one of those groups must
			// select its rows: the facet is the same expression the grouping
			// counted by, so the "no value" bucket matches too.
			hasMeta := checker.tableHasColumn(ctx, table, "metadata")
			hasRaw := checker.tableHasColumn(ctx, table, "raw_payload")
			if isAllowedGroupByField(field) && (hasMeta || hasRaw) {
				var list string
				list, args = valueListSQL(vals, baseIdx, args)
				parts = append(parts, fmt.Sprintf("%s IN (%s)", resolveEntityGroupExpr(false, hasMeta, hasRaw, field), list))
				continue
			}
			logDroppedFilter(ctx, table, field, "facet")
			continue
		}
		// The bucket a grouped count gives rows with no value (entityGroupExpr) is not a
		// value the column holds: selecting it asks for the rows where the column is empty.
		named := make([]string, 0, len(vals))
		wantsEmpty := false
		for _, v := range vals {
			if v == emptyGroupBucket {
				wantsEmpty = true
				continue
			}
			named = append(named, v)
		}
		conds := make([]string, 0, 2)
		if len(named) > 0 {
			var list string
			list, args = valueListSQL(named, baseIdx, args)
			conds = append(conds, fmt.Sprintf("%s IN (%s)", field, list))
		}
		if wantsEmpty {
			conds = append(conds, fmt.Sprintf("NULLIF(%s::text, '') IS NULL", field))
		}
		if len(conds) == 1 {
			parts = append(parts, conds[0])
		} else {
			parts = append(parts, "("+strings.Join(conds, " OR ")+")")
		}
	}
	return args, parts, nil
}

// ---------- autocomplete_filters ----------

func appendAutocompleteFiltersSQL(
	ctx context.Context,
	checker tableColumnChecker,
	table string,
	rawFilters any,
	baseIdx int,
	args []any,
	parts []string,
) ([]any, []string) {
	filters, ok := rawFilters.([]any)
	if !ok || len(filters) == 0 {
		return args, parts
	}
	for _, f := range filters {
		m, ok := f.(map[string]any)
		if !ok {
			continue
		}
		field, _ := m["field"].(string)
		field = strings.TrimSpace(field)
		if !isRuleColumn(field) {
			continue
		}
		if !checker.tableHasColumn(ctx, table, field) {
			logDroppedFilter(ctx, table, field, "autocomplete")
			continue
		}
		value, _ := m["value"].(string)
		ph := baseIdx + len(args)
		frag := fmt.Sprintf("%s = $%d", field, ph)
		args = append(args, value)
		parts = append(parts, frag)
	}
	return args, parts
}

// isRuleColumn reports whether a client-named field may carry a rule, facet
// or autocomplete filter: a plain column name, and not a secret one (the rows
// a rule matches would tell the caller what the column holds).
func isRuleColumn(field string) bool {
	return safeColumn.MatchString(field) && !entitypolicy.IsSecretField(field)
}
