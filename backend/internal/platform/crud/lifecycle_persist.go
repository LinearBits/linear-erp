package crud

import "context"

type lifecyclePersistKey struct{}

// WithLifecyclePersist marks a write made by a named lifecycle action.
// The entity service then allows a status that a generic save cannot set.
func WithLifecyclePersist(ctx context.Context) context.Context {
	return context.WithValue(ctx, lifecyclePersistKey{}, true)
}

// IsLifecyclePersist reports whether ctx carries a named lifecycle action.
func IsLifecyclePersist(ctx context.Context) bool {
	set, _ := ctx.Value(lifecyclePersistKey{}).(bool)
	return set
}
