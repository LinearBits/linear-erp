package plugincaps

import "context"

// DataScopeTypeResolver is an optional extension of AuthorizationPort: the
// caller's row data scope type ("all", "company", "own", "customer", ...),
// whether or not an entity's list enforces it (data_scope_entities).
type DataScopeTypeResolver interface {
	DataScopeType(ctx context.Context) string
}

// DataScopeType is the caller's data scope type through port, or "" when the
// port does not resolve it.
func DataScopeType(ctx context.Context, port AuthorizationPort) string {
	if resolver, ok := port.(DataScopeTypeResolver); ok && resolver != nil {
		return resolver.DataScopeType(ctx)
	}
	return ""
}
