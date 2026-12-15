package execution

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// ScheduledJob is an active cron-bound workflow trigger.
type ScheduledJob struct {
	WorkflowID         string
	ScheduleExpression string
	TenantID           string
	CompanyID          string
	// Timezone is the IANA zone the cron expression is evaluated in ("" = UTC).
	Timezone string
	// LastFiredAt is the last tick a replica claimed (zero: none yet) and
	// ChangedAt when the workflow was last saved or switched on. The scheduler
	// reads them once, when it starts, to find a tick that fell due while no
	// server was running.
	LastFiredAt time.Time
	ChangedAt   time.Time
}

// SchedulerHost is the workflow service surface used by the background scheduler.
type SchedulerHost interface {
	SyncAllWorkflowsTriggers(ctx context.Context) error
	ListActiveScheduledTriggers(ctx context.Context) ([]ScheduledJob, error)
	GetWorkflow(ctx context.Context, workflowID string) (*wftypes.Workflow, error)
	EnvForContext(ctx context.Context) nodes.Env
	ExecuteTrigger(ctx context.Context, workflowID string, env nodes.Env) (*wftypes.WorkflowExecution, error)
	// ScheduleTimezone returns the IANA timezone a workflow's schedule is
	// evaluated in: its trigger node's, else the company's ("" = UTC).
	ScheduleTimezone(ctx context.Context, workflowID, tenantID, companyID string) (string, error)
	// ScheduledRunInFlight reports whether a scheduled run of the workflow is
	// still submitted or executing, on any replica.
	ScheduledRunInFlight(ctx context.Context, workflowID string) (bool, error)
	// ClaimScheduledRun reserves one cron tick so that exactly one replica runs it.
	ClaimScheduledRun(ctx context.Context, workflowID, tenantID, companyID string, fireAt time.Time) (bool, error)
	// RecordSkippedScheduledRun stores a skipped run for a claimed tick that
	// did not start, with the reason, so the runs page shows it.
	RecordSkippedScheduledRun(ctx context.Context, workflowID string, fireAt time.Time, reason string) error
	// RecordUnstartedScheduledRun stores a skipped run for a claimed tick
	// whose start failed (cause), unless a run of the workflow was recorded
	// since the start was attempted (since): a run that started and then
	// failed has its own record. The tick is claimed either way, so without
	// this row a start that failed would leave no trace on the runs page.
	RecordUnstartedScheduledRun(ctx context.Context, workflowID string, fireAt, since time.Time, cause error) error
}
