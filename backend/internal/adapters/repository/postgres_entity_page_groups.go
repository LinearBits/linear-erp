package repository

import (
	"fmt"
	"strconv"

	"github.com/LinearBits/linear-bits/shared/pgkit"
)

// emptyGroupBucket names the group of rows whose grouped column is NULL or ”.
// A facet filter on this value selects those rows (appendFacetsSQL).
const emptyGroupBucket = "Ungrouped"

func entityGroupExpr(column string) string {
	return fmt.Sprintf("COALESCE(NULLIF(%s::text, ''), '%s')", column, emptyGroupBucket)
}

func resolveEntityGroupExpr(hasCol, hasMeta, hasRawPayload bool, column string) string {
	if !hasCol {
		if hasMeta {
			return fmt.Sprintf("COALESCE(NULLIF((metadata->>'%s'), ''), '%s')", column, emptyGroupBucket)
		}
		if hasRawPayload {
			return fmt.Sprintf("COALESCE(NULLIF((raw_payload->>'%s'), ''), '%s')", column, emptyGroupBucket)
		}
	}
	return entityGroupExpr(column)
}

func capGroupPageLimit(limit int32) int32 {
	if limit > maxGroupCardinality {
		return maxGroupCardinality
	}
	return limit
}

func groupedCountSQL(groupExpr, table, whereSQL string) string {
	return pgkit.FormatSQL(
		"SELECT count(*) FROM (SELECT %s AS grp FROM %s %s GROUP BY grp) grouped",
		pgkit.LiteralSQL(groupExpr),
		pgkit.LiteralSQL(table),
		pgkit.LiteralSQL(whereSQL),
	).SQL()
}

func groupedKeysSQL(groupExpr, table, whereSQL string, hasGroupValue bool, argCount int) string {
	if hasGroupValue {
		return pgkit.FormatSQL(
			"SELECT grp, grp_count FROM (SELECT %s AS grp, count(*) AS grp_count FROM %s %s GROUP BY grp) grouped WHERE grp = $%s ORDER BY grp ASC",
			pgkit.LiteralSQL(groupExpr),
			pgkit.LiteralSQL(table),
			pgkit.LiteralSQL(whereSQL),
			pgkit.LiteralSQL(strconv.Itoa(argCount)),
		).SQL()
	}
	return pgkit.FormatSQL(
		"SELECT grp, grp_count FROM (SELECT %s AS grp, count(*) AS grp_count FROM %s %s GROUP BY grp ORDER BY grp ASC LIMIT $%s OFFSET $%s) grouped",
		pgkit.LiteralSQL(groupExpr),
		pgkit.LiteralSQL(table),
		pgkit.LiteralSQL(whereSQL),
		pgkit.LiteralSQL(strconv.Itoa(argCount-1)),
		pgkit.LiteralSQL(strconv.Itoa(argCount)),
	).SQL()
}

// maxGroupedItemRows caps the rows one grouped page returns across all of its
// groups; each group is also capped at the page size. Without the caps a
// grouped list returned every matching row of the table.
const maxGroupedItemRows = 5000

// groupedItemsSQL selects the rows of the listed groups, at most perGroupArg
// rows per group (ranked by innerSortClause) and maxGroupedItemRows in all.
// Each row carries _group_key and _group_rank; callers drop _group_rank.
func groupedItemsSQL(cols, groupExpr, table, whereSQL string, groupKeysArg int, sortClause, innerSortClause string) string {
	return pgkit.FormatSQL(
		`SELECT row_to_json(s), s._group_key
			 FROM (
				SELECT %s, %s AS _group_key,
				       row_number() OVER (PARTITION BY %s ORDER BY %s) AS _group_rank
				FROM %s %s
			 ) s
			 WHERE s._group_key = ANY($%s) AND s._group_rank <= $%s
			 ORDER BY s._group_key ASC, %s
			 LIMIT %s`,
		pgkit.LiteralSQL(cols),
		pgkit.LiteralSQL(groupExpr),
		pgkit.LiteralSQL(groupExpr),
		pgkit.LiteralSQL(innerSortClause),
		pgkit.LiteralSQL(table),
		pgkit.LiteralSQL(whereSQL),
		pgkit.LiteralSQL(strconv.Itoa(groupKeysArg)),
		pgkit.LiteralSQL(strconv.Itoa(groupKeysArg+1)),
		pgkit.LiteralSQL(sortClause),
		pgkit.LiteralSQL(strconv.Itoa(maxGroupedItemRows)),
	).SQL()
}
