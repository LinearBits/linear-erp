package crud

import "context"

type searchFieldsCtxKey struct{}

// WithSearchFields attaches client-requested search field names for SearchPage.
func WithSearchFields(ctx context.Context, fields []string) context.Context {
	if len(fields) == 0 {
		return ctx
	}
	copied := make([]string, 0, len(fields))
	for _, f := range fields {
		if f == "" {
			continue
		}
		copied = append(copied, f)
	}
	if len(copied) == 0 {
		return ctx
	}
	return context.WithValue(ctx, searchFieldsCtxKey{}, copied)
}

// SearchFieldsFromContext returns override search fields, or nil when unset.
func SearchFieldsFromContext(ctx context.Context) []string {
	v, _ := ctx.Value(searchFieldsCtxKey{}).([]string)
	return v
}
