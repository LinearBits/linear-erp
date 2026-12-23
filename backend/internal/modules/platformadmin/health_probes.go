package platformadmin

import (
	"context"
	"sync/atomic"

	"github.com/LinearBits/linear-bits/shared/erpcontract"
)

// HealthProbes are the parts of getSystemHealth only the running application
// can answer. A nil probe leaves its part out.
type HealthProbes struct {
	// Operations reports what waits for an operator in every workspace.
	Operations func(ctx context.Context) erpcontract.OperationsSnapshot
	// Redis reports "connected", "disconnected" or "not used".
	Redis func(ctx context.Context) string
}

var healthProbes atomic.Pointer[HealthProbes]

// SetHealthProbes publishes the application's probes. The app calls this once
// it has started.
func SetHealthProbes(probes HealthProbes) { healthProbes.Store(&probes) }

// addProbes completes health with the overall status, the names the console's
// tiles read, and what waits for an operator.
func addProbes(ctx context.Context, health map[string]any) {
	status := "healthy"
	health["database"] = health["dbStatus"]
	if health["dbStatus"] != "healthy" {
		status = "degraded"
	}
	if probes := healthProbes.Load(); probes != nil {
		if probes.Redis != nil {
			redis := probes.Redis(ctx)
			health["redis"] = redis
			if redis == "disconnected" {
				status = "degraded"
			}
		}
		if probes.Operations != nil {
			ops := probes.Operations(ctx)
			health["operations"] = ops
			if operationsNeedAttention(ops) {
				status = "degraded"
			}
		}
	}
	health["status"] = status
}

// lateEventSeconds is when an event still waiting means delivery has stopped:
// events normally go out within seconds.
const lateEventSeconds = 5 * 60

func operationsNeedAttention(ops erpcontract.OperationsSnapshot) bool {
	return ops.DeadLetters.Count > 0 || ops.JournalRequests.Count > 0 || ops.FailedJobs.Count > 0 ||
		ops.OldestEventSeconds > lateEventSeconds || ops.AuditRowsLost > 0 || ops.Backup.Late || len(ops.Unavailable) > 0
}
