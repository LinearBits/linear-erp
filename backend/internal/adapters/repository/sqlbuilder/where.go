package sqlbuilder

import "strings"

// WhereAND renders "WHERE part1 AND part2 ..." for dynamic SQL fragments.
func WhereAND(parts []string) string {
	if len(parts) == 0 {
		return "WHERE TRUE"
	}
	return "WHERE " + strings.Join(parts, " AND ")
}
