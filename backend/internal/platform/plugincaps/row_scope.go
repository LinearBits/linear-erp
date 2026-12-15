package plugincaps

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// RowScope is a caller's row data scope beyond tenant and company, as column
// equality predicates (e.g. created_by for "own records" roles). Empty means
// every company row. Reporting ports take it so the module owning the rows
// applies it in its own SQL.
type RowScope map[string]string

// ErrUnsupportedRowScope reports a row scope that cannot be expressed as SQL
// column predicates; callers fall back to the scoped entity path.
var ErrUnsupportedRowScope = errors.New("row scope not expressible in SQL")

// Validate reports ErrUnsupportedRowScope when a column is not a plain
// lower-case SQL identifier.
func (s RowScope) Validate() error {
	for col := range s {
		if !rowScopeIdentifier(col) {
			return fmt.Errorf("%w: column %q", ErrUnsupportedRowScope, col)
		}
	}
	return nil
}

// SQLPredicates renders the scope as AND-ed equality predicates on alias
// (" AND alias.col::text = $n", columns sorted), with parameters numbered
// from next.
func (s RowScope) SQLPredicates(alias string, next int) (string, []any, error) {
	if len(s) == 0 {
		return "", nil, nil
	}
	if err := s.Validate(); err != nil {
		return "", nil, err
	}
	cols := make([]string, 0, len(s))
	for col := range s {
		cols = append(cols, col)
	}
	sort.Strings(cols)
	var b strings.Builder
	args := make([]any, 0, len(cols))
	for i, col := range cols {
		fmt.Fprintf(&b, " AND %s.%s::text = $%d", alias, col, next+i)
		args = append(args, s[col])
	}
	return b.String(), args, nil
}

func rowScopeIdentifier(s string) bool {
	if s == "" || len(s) > 63 {
		return false
	}
	for i, r := range s {
		if r == '_' || (r >= 'a' && r <= 'z') || (i > 0 && r >= '0' && r <= '9') {
			continue
		}
		return false
	}
	return true
}
