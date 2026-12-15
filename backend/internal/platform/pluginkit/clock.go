package pluginkit

import (
	"context"
	"time"
)

// Clock is the injectable time source. Business logic that needs the current
// time should resolve it through ServiceDeps.Now(ctx) rather than calling
// time.Now() directly, so that time-dependent rules (expiry windows, TTLs,
// token lifetimes, financial periods) are deterministic under test and
// replayable in production diagnostics.
type Clock interface {
	Now(ctx context.Context) time.Time
}

// SystemClock is the production Clock: it returns the real wall-clock time.
// It is stateless; the zero value is ready to use.
type SystemClock struct{}

// Now returns the current wall-clock time.
func (SystemClock) Now(context.Context) time.Time { return time.Now() }

// FixedClock is a deterministic Clock for tests. It always returns Fixed.
type FixedClock struct{ Fixed time.Time }

// Now returns the fixed instant.
func (c FixedClock) Now(context.Context) time.Time { return c.Fixed }

// Now returns the current time from the injected Clock.
func (d ServiceDeps) Now(ctx context.Context) time.Time {
	return d.Clock.Now(ctx)
}
