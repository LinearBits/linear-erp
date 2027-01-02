package repository

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/sqlbuilder"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// buildRelationFilter appends an SQL IN clause for op map {"$in": [...]} on column k.
func buildRelationFilter(k string, inVal any, baseIdx int, args []any) (sqlFragment string, newArgs []any, err error) {
	sl, err := toSlice(inVal)
	if err != nil || len(sl) == 0 {
		return "", args, apperr.BadRequest(fmt.Sprintf("invalid $in value for %s: must be non-empty array", k))
	}
	if len(sl) > 500 {
		return "", args, apperr.BadRequest(fmt.Sprintf("invalid $in value for %s: exceeds 500 values", k))
	}
	var fragment strings.Builder
	fragment.Grow(len(k) + len(" IN ()") + len(sl)*len("$500, "))
	fragment.WriteString(k)
	fragment.WriteString(" IN (")
	newArgs = slices.Grow(args, len(sl))
	var digits [20]byte
	for _, one := range sl {
		if s, ok := one.(string); ok && s == noOwnerColumnID {
			continue
		}
		if len(newArgs) > len(args) {
			fragment.WriteString(", ")
		}
		fragment.WriteByte('$')
		fragment.Write(strconv.AppendInt(digits[:0], int64(baseIdx+len(newArgs)), 10))
		newArgs = append(newArgs, one)
	}
	if len(newArgs) == len(args) {
		return "FALSE", args, nil
	}
	fragment.WriteByte(')')
	return fragment.String(), newArgs, nil
}

// buildNumericFilter appends comparison fragments for $eq, $ne, $gte, $lte, $gt, $lt (and the
// text matches $ieq and $ine) on column k.
// Works for numeric and date/timestamp columns in Postgres when values are comparable.
func buildNumericFilter(k string, opMap map[string]any, baseIdx int, args []any) (fragments []string, newArgs []any, err error) {
	for key := range opMap {
		switch key {
		case "$eq", "$ne", "$gte", "$lte", "$gt", "$lt", "$ieq", "$ine":
		default:
			return nil, args, apperr.BadRequest(fmt.Sprintf("unsupported filter operator %q for %s", key, k))
		}
	}
	out := make([]string, 0, 6)
	a := args
	for _, op := range []struct {
		sym string
		key string
	}{
		{"=", "$eq"},
		{"!=", "$ne"},
		{">=", "$gte"},
		{"<=", "$lte"},
		{">", "$gt"},
		{"<", "$lt"},
	} {
		if opVal, hasOp := opMap[op.key]; hasOp && opVal != nil {
			out = append(out, fmt.Sprintf("%s %s $%d", k, op.sym, baseIdx+len(a)))
			a = append(a, opVal)
		}
	}
	// $ieq: the same text ignoring case and surrounding spaces (a SKU typed
	// "mug-1" is the stored "MUG-1").
	if opVal, hasOp := opMap["$ieq"]; hasOp && opVal != nil {
		out = append(out, fmt.Sprintf("upper(btrim(%s::text)) = upper(btrim($%d::text))", k, baseIdx+len(a)))
		a = append(a, opVal)
	}
	// $ine: not that text, ignoring case and surrounding spaces. A row with
	// no value is not that text either, so it is kept (a plain != drops it).
	// A list: none of those texts.
	if texts, isList := opMap["$ine"].([]string); isList {
		col := pgkit.LiteralSQL(k)
		idx := pgkit.LiteralSQL(strconv.Itoa(baseIdx + len(a)))
		out = append(out, pgkit.FormatSQL("(%[1]s IS NULL OR upper(btrim(%[1]s::text)) <> ALL (SELECT upper(btrim(t)) FROM unnest($%[2]s::text[]) t))", col, idx).SQL())
		a = append(a, texts)
	} else if opVal, hasOp := opMap["$ine"]; hasOp && opVal != nil {
		out = append(out, fmt.Sprintf("(%s IS NULL OR upper(btrim(%s::text)) <> upper(btrim($%d::text)))", k, k, baseIdx+len(a)))
		a = append(a, opVal)
	}
	return out, a, nil
}

// Date/timestamp range filters use the same $gte/$lte/$gt/$lt shape as [buildNumericFilter].

// tableColumnChecker is satisfied by [*PostgresEntityRepository] for ILIKE search paths.
type tableColumnChecker interface {
	tableHasColumn(ctx context.Context, table, column string) bool
}

// buildTextSearch appends the free-text condition of a query over searchFields:
// any one of them matches it (see [sqlbuilder.TextMatch]). The search term is
// bound once; all field conditions share the same parameter.
func buildTextSearch(
	ctx context.Context,
	r tableColumnChecker,
	table, trimmedQuery string,
	searchFields []string,
	baseIdx int,
	args []any,
) (extraSQL string, newArgs []any, err error) {
	q := strings.TrimSpace(trimmedQuery)
	if q == "" {
		return "", args, nil
	}
	fields := normalizeSearchFields(searchFields)
	validFields := make([]string, 0, len(fields))
	for _, field := range fields {
		// A match on a secret column would tell the caller what it holds.
		if !safeColumn.MatchString(field) || entitypolicy.IsSecretField(field) {
			continue
		}
		if !r.tableHasColumn(ctx, table, field) {
			continue
		}
		validFields = append(validFields, field)
	}
	if len(validFields) == 0 {
		return "", args, nil
	}

	// Bind the search term once; all conditions share the same placeholder index.
	args = append(args, q)
	paramIdx := baseIdx + len(args) - 1

	parts := make([]string, 0, len(validFields))
	for _, field := range validFields {
		parts = append(parts, sqlbuilder.TextMatch(field, paramIdx))
	}
	return " AND (" + strings.Join(parts, " OR ") + ")", args, nil
}
