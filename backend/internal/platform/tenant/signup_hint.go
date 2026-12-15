package tenant

import (
	"context"
	"strings"
)

const signupHintKey contextKey = "signup_tenant_hint"

// WithSignupHint stores the store host a signup page names (X-Tenant-Hint)
// when the request host names no tenant: the page is on a store host but calls
// the API on another one. Only public signup reads it; it is never the
// request's tenant.
func WithSignupHint(ctx context.Context, hint string) context.Context {
	hint = strings.ToLower(strings.TrimSpace(hint))
	if hint == "" {
		return ctx
	}
	return context.WithValue(ctx, signupHintKey, hint)
}

// SignupHintFromContext returns the signup store hint, or "".
func SignupHintFromContext(ctx context.Context) string {
	hint, _ := ctx.Value(signupHintKey).(string)
	return hint
}
