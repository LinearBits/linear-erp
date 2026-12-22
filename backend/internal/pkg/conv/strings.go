package conv

import "strings"

// AsStringList reads a list of strings from a decoded value (a text[] column,
// a JSON array), trimmed and without blanks or repeats. Anything else is nil.
func AsStringList(v any) []string {
	var in []string
	switch list := v.(type) {
	case []string:
		in = list
	case []any:
		for _, item := range list {
			in = append(in, AsString(item))
		}
	}
	var out []string
	seen := map[string]bool{}
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
