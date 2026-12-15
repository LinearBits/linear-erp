package workflow

import (
	"context"
	"errors"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// endpointTriggerNodeType starts an HTTP-triggered workflow; it carries endpointId.
const endpointTriggerNodeType = "http-webhook"

// triggerEndpointID is the webhook endpoint an HTTP-triggered workflow is bound to.
func triggerEndpointID(nodes []wftypes.Node) string {
	return wftypes.FirstInputString(nodes, endpointTriggerNodeType, "endpointId")
}

// ignoreTriggerNotFound treats missing trigger rows as already reconciled during sync.
func ignoreTriggerNotFound(err error) error {
	if err != nil && errors.Is(err, errNotFound) {
		return nil
	}
	return err
}

// triggerBindings is what a workflow's trigger rows should hold: the resource
// each kind is bound to, empty when the workflow has no trigger of that kind.
type triggerBindings struct {
	schedule, endpointID string
}

// desiredTriggerBindings derives the bindings from the trigger type and the
// graph. Only the workflow's own trigger type binds; a workflow switched from a
// schedule to a webhook must lose its schedule row, or the schedule keeps firing.
func desiredTriggerBindings(wf *wftypes.Workflow) triggerBindings {
	var b triggerBindings
	switch wf.Trigger {
	case wftypes.TriggerScheduled:
		b.schedule = wftypes.ScheduleExpression(wf.Nodes)
	case wftypes.TriggerHTTPHook:
		b.endpointID = triggerEndpointID(wf.Nodes)
	}
	return b
}

// SyncTriggersFromWorkflow makes the workflow's trigger rows match its trigger
// type, graph and enabled flag: the bound kind is upserted with active set to
// wf.Enabled and every other kind is removed. Save, enable and disable all go
// through it.
func (s *Service) SyncTriggersFromWorkflow(ctx context.Context, wf *wftypes.Workflow) error {
	// Trigger rows are attributed to the workflow's own scope: the ambient
	// scope is blank during startup reconciliation.
	syncCtx := ctx
	if wf.TenantID != "" {
		sc := tenant.FromContext(ctx)
		sc.TenantID = wf.TenantID
		sc.CompanyID = wf.CompanyID
		syncCtx = tenant.WithScope(ctx, sc)
	}
	want := desiredTriggerBindings(wf)

	if want.schedule != "" {
		now := time.Now()
		if err := s.repo.UpsertScheduledTrigger(syncCtx, &ScheduledTrigger{
			WorkflowID: wf.ID, ScheduleExpression: want.schedule, Active: wf.Enabled,
			TenantID: wf.TenantID, CompanyID: wf.CompanyID, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			return err
		}
	} else if err := s.repo.DeleteScheduledTrigger(syncCtx, wf.ID); err != nil {
		return err
	}

	if want.endpointID != "" {
		_, err := s.repo.UpsertEndpointTrigger(syncCtx, wf.ID, want.endpointID, wf.Enabled)
		return err
	}
	return ignoreTriggerNotFound(s.repo.DeleteEndpointTrigger(syncCtx, wf.ID))
}
