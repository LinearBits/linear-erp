package workflowsvc

import (
	"fmt"
	"time"

	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// workflowVersion is the version of wf a run records: the updatedAt every
// write of the workflow is based on.
func workflowVersion(wf *wftypes.Workflow) string {
	if wf.UpdatedAt.IsZero() {
		return ""
	}
	return wf.UpdatedAt.UTC().Format(time.RFC3339Nano)
}

func defaultTrigger(t string) string {
	if t == "" {
		return wftypes.TriggerManual
	}
	return t
}

// OrEmptyNodes returns an empty slice when nodes is nil.
func OrEmptyNodes(n []wftypes.Node) []wftypes.Node {
	if n == nil {
		return []wftypes.Node{}
	}
	return n
}

// OrEmptyEdges returns an empty slice when edges is nil.
func OrEmptyEdges(e []wftypes.Edge) []wftypes.Edge {
	if e == nil {
		return []wftypes.Edge{}
	}
	return e
}

func orEmptyNodes(n []wftypes.Node) []wftypes.Node { return OrEmptyNodes(n) }

func orEmptyEdges(e []wftypes.Edge) []wftypes.Edge { return OrEmptyEdges(e) }

// validateScheduleExpression checks a cron expression with the parser the
// scheduler runs, so a workflow is never saved with a schedule that would be
// accepted here and then silently never fire. The error names the expression
// and the offending field. An empty expression is a draft without a schedule.
func validateScheduleExpression(expr string) error {
	if expr == "" {
		return nil
	}
	if err := wfexec.ValidateCron(expr); err != nil {
		return fmt.Errorf("invalid schedule %q: %w", expr, err)
	}
	return nil
}

// validateScheduleTimezone checks the trigger node's timezone the way the
// scheduler resolves it. Empty means the company timezone.
func validateScheduleTimezone(zone string) error {
	_, err := wfexec.ScheduleLocation(zone)
	return err
}
