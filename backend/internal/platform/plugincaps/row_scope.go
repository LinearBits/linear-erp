package plugincaps

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

// RowScope is a caller's row data scope beyond tenant and company, as the
// entity filters ApplyDataScopeToFilters writes: column equality (created_by
// for "own records" roles) and, for a scope of more than one condition,
// entitypolicy.RowAlternatives under their key. Empty means every company
// row. Reporting ports take it so the module owning the rows applies it in its
// own SQL.
type RowScope map[string]any

// ErrUnsupportedRowScope reports a row scope that cannot be expressed as SQL
// column predicates; callers fall back to the scoped entity path.
var ErrUnsupportedRowScope = errors.New("row scope not expressible in SQL")

// Validate reports ErrUnsupportedRowScope when a column is not a plain
// lower-case SQL identifier or a value is not one the scope can hold.
func (s RowScope) Validate() error {
	_, _, err := s.SQLPredicates("t", 1)
	return err
}

// SQLPredicates renders the scope as AND-ed predicates on alias
// (" AND alias.col::text = $n", columns sorted), with parameters numbered
// from next.
func (s RowScope) SQLPredicates(alias string, next int) (string, []any, error) {
	if len(s) == 0 {
		return "", nil, nil
	}
	cols := make([]string, 0, len(s))
	for col := range s {
		cols = append(cols, col)
	}
	sort.Strings(cols)
	args := make([]any, 0, len(cols))
	column := func(col string) (string, error) {
		if !rowScopeIdentifier(col) {
			return "", fmt.Errorf("%w: column %q", ErrUnsupportedRowScope, col)
		}
		return alias + "." + col + "::text", nil
	}
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", next+len(args)-1)
	}
	var b strings.Builder
	for _, col := range cols {
		if alternatives, ok := s[col].(entitypolicy.RowAlternatives); ok && col == entitypolicy.RowAlternativesKey {
			cond, err := alternatives.SQL(column, arg)
			if err != nil {
				return "", nil, fmt.Errorf("%w: %w", ErrUnsupportedRowScope, err)
			}
			b.WriteString(" AND " + cond)
			continue
		}
		name, err := column(col)
		if err != nil {
			return "", nil, err
		}
		value, ok := s[col].(string)
		if !ok {
			return "", nil, fmt.Errorf("%w: value of %q", ErrUnsupportedRowScope, col)
		}
		b.WriteString(" AND " + name + " = " + arg(value))
	}
	return b.String(), args, nil
}

func rowScopeIdentifier(s string) bool {
	if s == "" || len(s) > 63 || s == entitypolicy.RowAlternativesKey {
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
