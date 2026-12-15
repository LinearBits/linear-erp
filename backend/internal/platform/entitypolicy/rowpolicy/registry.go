// Package rowpolicy marks entity writes a domain service has already
// authorized, so the repository's row policy lets them through.
package rowpolicy

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

type governedMutationContextKey struct{}

// WithGovernedMutation marks a write that has already passed a domain service's
// stronger authorization and invariant checks. The marker is process-local and
// cannot be supplied by an HTTP client.
func WithGovernedMutation(ctx context.Context, entityKey string) context.Context {
	return context.WithValue(ctx, governedMutationContextKey{}, normalize(entityKey))
}

// IsGovernedMutation reports whether the domain service authorized this entity write.
func IsGovernedMutation(ctx context.Context, entityKey string) bool {
	governed, _ := ctx.Value(governedMutationContextKey{}).(string)
	return governed != "" && strings.EqualFold(governed, normalize(entityKey))
}

func normalize(entityKey string) string {
	return entitypolicy.NormalizeEntity(entityKey)
}
