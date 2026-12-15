package plugincaps

import "context"

// silentPermissionKey marks a CheckPermission call as a capability probe.
// Denials must not be written to the audit log: the caller is branching on
// allow/deny rather than refusing a user-facing request.
type silentPermissionKey struct{}

// WithSilentPermissionCheck returns a context that suppresses permission_denied
// audit rows for CheckPermission. Use only for expected allow/deny probes,
// never as the sole gate on an HTTP handler that should record a real refusal.
func WithSilentPermissionCheck(ctx context.Context) context.Context {
	return context.WithValue(ctx, silentPermissionKey{}, true)
}

// IsSilentPermissionCheck reports whether ctx was created with
// WithSilentPermissionCheck. The authcore engine uses this to skip audit rows.
func IsSilentPermissionCheck(ctx context.Context) bool {
	v, _ := ctx.Value(silentPermissionKey{}).(bool)
	return v
}
