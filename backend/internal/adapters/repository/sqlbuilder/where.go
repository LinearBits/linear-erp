package sqlbuilder

import (
	"strconv"
	"strings"
)

// WhereAND renders "WHERE part1 AND part2 ..." for dynamic SQL fragments.
func WhereAND(parts []string) string {
	if len(parts) == 0 {
		return "WHERE TRUE"
	}
	return "WHERE " + strings.Join(parts, " AND ")
}

// InList renders a nonempty sequence of numbered binds for a validated column.
func InList(column string, first, count int, negated bool) string {
	var fragment strings.Builder
	fragment.Grow(len(column) + len(" NOT IN ()") + count*len("$500, "))
	fragment.WriteString(column)
	if negated {
		fragment.WriteString(" NOT")
	}
	fragment.WriteString(" IN (")
	var digits [20]byte
	for i := range count {
		if i > 0 {
			fragment.WriteString(", ")
		}
		fragment.WriteByte('$')
		fragment.Write(strconv.AppendInt(digits[:0], int64(first+i), 10))
	}
	fragment.WriteByte(')')
	return fragment.String()
}
