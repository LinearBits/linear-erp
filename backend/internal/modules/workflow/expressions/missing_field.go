package expressions

import (
	"strings"

	celast "github.com/google/cel-go/common/ast"
	"github.com/google/cel-go/common/operators"
)

// MissingField reports a field an expression read from a value that does not
// have it: a record without that key, or a value that is not a record at all.
// Such an expression resolves to blank instead of failing, because ERP records
// routinely leave empty fields out; the caller records the warning so the
// author can tell a blank from a typo.
type MissingField struct {
	// Expression is the text between the {{ }}.
	Expression string
	// Path is the field as the expression wrote it, up to the key that is
	// missing: entity.customer.phone.
	Path string
}

// missingKeyPrefix starts the evaluation error CEL raises for a key a map
// does not have, and for a field read from a value that has no fields.
const missingKeyPrefix = "no such key: "

// missingKey returns the key a failed evaluation could not find.
func missingKey(err error) (string, bool) {
	return strings.CutPrefix(ConciseError(err), missingKeyPrefix)
}

// fieldPaths lists the field reads an expression spells out, in source order:
// chains of names and quoted keys rooted at a variable (entity.customer.phone,
// node["n1"].outputs.total). A presence test (has(entity.phone)) and an
// optional read (entity.?phone) never fail on a missing key, so neither is one.
func fieldPaths(root celast.Expr) [][]string {
	var paths [][]string
	celast.PreOrderVisit(root, celast.NewExprVisitor(func(e celast.Expr) {
		if path, ok := fieldPath(e); ok && len(path) > 1 {
			paths = append(paths, path)
		}
	}))
	return paths
}

// fieldPath returns the chain e reads when e is nothing but such a chain.
func fieldPath(e celast.Expr) ([]string, bool) {
	switch e.Kind() {
	case celast.IdentKind:
		return []string{e.AsIdent()}, true
	case celast.SelectKind:
		sel := e.AsSelect()
		if sel.IsTestOnly() {
			return nil, false
		}
		parent, ok := fieldPath(sel.Operand())
		if !ok {
			return nil, false
		}
		return append(parent[:len(parent):len(parent)], sel.FieldName()), true
	case celast.CallKind:
		call := e.AsCall()
		if call.FunctionName() != operators.Index || len(call.Args()) != 2 {
			return nil, false
		}
		key := call.Args()[1]
		if key.Kind() != celast.LiteralKind {
			return nil, false
		}
		name, isString := key.AsLiteral().Value().(string)
		if !isString {
			return nil, false
		}
		parent, ok := fieldPath(call.Args()[0])
		if !ok {
			return nil, false
		}
		return append(parent[:len(parent):len(parent)], name), true
	default:
		return nil, false
	}
}

// missingFieldPath names the read that failed on key: the first path of the
// expression that, followed through vars, stops at that key. An expression
// that reaches the key some other way (a computed index, a loop variable) is
// reported by the path that ends in it, or by the key alone.
func missingFieldPath(paths [][]string, key string, vars map[string]any) string {
	for _, path := range paths {
		if at, stops := stopsAt(path, key, vars); stops {
			return strings.Join(path[:at+1], ".")
		}
	}
	for _, path := range paths {
		if path[len(path)-1] == key {
			return strings.Join(path, ".")
		}
	}
	return key
}

// stopsAt follows path through vars and reports the index of the segment
// where it runs out, when that segment is key.
func stopsAt(path []string, key string, vars map[string]any) (int, bool) {
	current, bound := vars[path[0]]
	if !bound {
		return 0, false
	}
	for i := 1; i < len(path); i++ {
		record, isRecord := current.(map[string]any)
		if isRecord {
			if next, has := record[path[i]]; has {
				current = next
				continue
			}
		}
		return i, path[i] == key
	}
	return 0, false
}
