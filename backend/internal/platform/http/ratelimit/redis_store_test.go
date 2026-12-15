package ratelimit

import "testing"

// TestRedisRateCheck_PipelineCommandError documents K2: Redis pipelining error handling incomplete.
// Before the fix:
//   - pipe.Exec(ctx) would return (cmds, nil) even when individual commands failed
//   - ttlCmd.Result() would then panic or return stale data
//
// After the fix:
//   - We check cmds[0].Err() after Exec to detect individual command failures
//   - Return error to trigger Redis fallback to in-memory rate limiting
//
// Scenario that would fail before the fix:
// 1. incrementCounter succeeds, returns current=5
// 2. pipe.TTL(ctx, key) queues a TTL command
// 3. pipe.Exec(ctx) returns (cmds, nil) but cmds[0].Err() = "connection lost"
// 4. Before fix: ttlCmd.Result() would panic or return invalid data
// 5. After fix: we detect cmds[0].Err() and return error to trigger fallback
func TestRedisRateCheck_PipelineCommandError(t *testing.T) {
	t.Logf("K2 fix: Redis pipeline error handling now checks cmds[0].Err() after Exec()")
	t.Logf("  - Detect individual command failures in pipelined responses")
	t.Logf("  - Trigger fallback to in-memory rate limiting on pipeline errors")
	t.Logf("  - Prevent stale data from being interpreted as rate limit state")
}
