package orchestration

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ProcessRunJob is one async logic-process advance request.
type ProcessRunJob struct {
	RunID string
	Scope tenant.Scope
	// Ctx is a background-rooted context detached at enqueue time so async
	// workers preserve request correlation / audit metadata without tying
	// work to the caller's cancellation. Optional; processJob synthesizes one
	// from Scope when nil (recovery / tests).
	Ctx context.Context
}

// PendingProcessRun is a minimal recovery row for at-least-once re-enqueue.
type PendingProcessRun struct {
	ID        string
	TenantID  string
	CompanyID string
	// StartedBy is the user who started the run; a resumed run acts as them.
	StartedBy string
	Status    string
	UpdatedAt time.Time
}

// ProcessRunHost is the facade surface the process-run worker needs from the
// workflow root Service. Keeping this port in orchestration avoids importing
// the root package and lets ProcessRunWorker live here.
type ProcessRunHost interface {
	AdvanceLogicProcessRun(ctx context.Context, runID string) error
	// ListActiveProcessRuns returns active runs ordered by ID after afterID.
	ListActiveProcessRuns(ctx context.Context, limit int, afterID string) ([]PendingProcessRun, error)
}
