package jobs

import (
	"context"
	"time"
)

func jobHealthLabel(status JobStatus) string {
	if status == StatusFailed {
		return "failed"
	}
	return "ok"
}

func waitForRestartBackoff(ctx context.Context, backoff time.Duration) bool {
	timer := time.NewTimer(backoff)
	select {
	case <-ctx.Done():
		if !timer.Stop() {
			<-timer.C
		}
		return false
	case <-timer.C:
		return true
	}
}

func nextRestartBackoff(current, min time.Duration, stable bool) time.Duration {
	if stable {
		return min
	}
	return current
}

func cappedDoubleBackoff(current, max time.Duration) time.Duration {
	if max <= 0 || current < 0 {
		return 0
	}
	if current >= max {
		return max
	}
	if current > max/2 {
		return max
	}
	return current * 2
}

func truncateDebugStack(stack string) string {
	if len(stack) > 8*1024 {
		return stack[:8*1024] + "...[truncated]"
	}
	return stack
}

func panicEventMarker(critical bool) string {
	if critical {
		return "jobs.panic.critical"
	}
	return "jobs.panic"
}
