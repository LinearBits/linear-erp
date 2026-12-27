package workflow

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
	workflowtriggers "github.com/LinearBits/linear-erp/internal/modules/workflow/service/triggers"
	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// An event-started run acts as the workflow's owner and receives the record
// the event is about. The owner must therefore hold the view permission of
// that record type: without the rule, anyone who may create a workflow could
// start one on payslip.paid (or any other event) and read, in its runs,
// records the ERP itself refuses to show them. The rule is the record type's
// own view permission, the one the entity API asks for; no record type is
// special-cased.

// hasViewPermission reports whether entityType is a record type whose view
// permission a tenant user can hold: one the entity API serves to tenants. A
// run event's record (a workflow execution) is served by this module under
// the workflow permission instead, and has none to ask for here.
func hasViewPermission(entityType string) bool {
	entityType = strings.TrimSpace(entityType)
	return entityType != "" && entityaccess.CheckSupported(entityType) == nil && !entitypolicy.IsPlatformOnly(entityType)
}

// viewRight is what lets somebody see a record: the view permission of its
// type and the scope of what they see of it. A type only workflows know of
// (recordfields.Announced) has neither and goes by the record it belongs to, or
// by a permission it names.
type viewRight struct {
	entityType, entityID string
	permission           string
}

func viewRightOf(entityType, entityID string, event map[string]any) viewRight {
	if seen, known := recordfields.SeenBy(entityType, event); known {
		return viewRight{entityType: seen.Record, entityID: seen.ID, permission: seen.Right}
	}
	return viewRight{entityType: strings.TrimSpace(entityType), entityID: entityID}
}

// none reports that there is nothing to ask for: no record type, or one
// without a permission.
func (r viewRight) none() bool { return r.permission == "" && !hasViewPermission(r.entityType) }

func (r viewRight) heldBy(ctx context.Context) bool {
	if resource, action, named := strings.Cut(r.permission, ":"); named {
		return authorizationPort().CheckPermission(ctx, resource, action) == nil
	}
	return entityaccess.CheckPermission(ctx, authorizationPort(), r.entityType, plugincaps.ActionView) == nil
}

// on names the records the right is about, for a message.
func (r viewRight) on(entityType string) string { return cmp.Or(r.entityType, entityType) }

// ownerHolds reports whether the user holds the right in the company of ctx. It
// answers true when there is nothing to check (no right to ask for, or an owner
// whose rights cannot be resolved here): the run then meets the ERP's own
// gates, which refuse an owner who is gone.
func ownerHolds(ctx context.Context, ownerID string, right viewRight) bool {
	if ownerID == "" || right.none() {
		return true
	}
	authz := authorizationPort()
	scope := tenant.FromContext(ctx)
	ownerCtx, err := plugincaps.ContextForUser(ctx, authz, plugincaps.AuthorizeRequest{
		UserID: ownerID, TenantID: scope.TenantID, CompanyID: scope.CompanyID,
	})
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "workflow.trigger.owner_view_context_failed",
			logging.ErrorAttr(err),
			slog.String("owner_id", ownerID),
			slog.String("entity_type", right.on(right.permission)),
			slog.String(logging.FieldFailureLocation, "workflow.ownerHolds"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
		return true
	}
	return right.heldBy(ownerCtx)
}

// ownerMayReadPay reports whether the user holds every pay permission
// (payPermissions) in the company of ctx. An owner whose rights cannot be
// resolved is treated as holding none.
func ownerMayReadPay(ctx context.Context, ownerID string) bool {
	if ownerID == "" {
		return false
	}
	authz := authorizationPort()
	scope := tenant.FromContext(ctx)
	ownerCtx, err := plugincaps.ContextForUser(ctx, authz, plugincaps.AuthorizeRequest{
		UserID: ownerID, TenantID: scope.TenantID, CompanyID: scope.CompanyID,
	})
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "workflow.trigger.owner_pay_context_failed",
			logging.ErrorAttr(err),
			slog.String("owner_id", ownerID),
			slog.String(logging.FieldFailureLocation, "workflow.ownerMayReadPay"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
		return false
	}
	for _, resource := range payPermissions {
		if authz.CheckPermission(ownerCtx, resource, plugincaps.ActionView) != nil {
			return false
		}
	}
	return true
}

func ownerCannotViewReason(entityType string) string {
	return fmt.Sprintf("Skipped: the owner of this workflow is not allowed to view %s records, so the event was not handed to it. Give the owner that permission, or have someone who holds it duplicate the workflow and turn this one off.", entityType)
}

// eventForOwner decides what of an event the workflow's owner receives. It
// returns the refusal when the owner may not view the event's record ("" when
// the event may start the workflow), and the event as the owner may read it:
// without the fields the owner may not read (ownerSeesEventRecord) and, for an
// owner without the pay permissions, without pay figures, wherever in the
// payload they sit (redact.EventPayloadWithoutPay).
func (s *Service) eventForOwner(ctx context.Context, workflowID string, trigger nodes.ERPTriggerData) (nodes.ERPTriggerData, string) {
	if s.repo == nil {
		return trigger, ""
	}
	wf, err := s.repo.GetWorkflow(ctx, workflowID)
	if err != nil || wf == nil {
		// The queue reports a workflow it cannot read.
		return trigger, ""
	}
	return s.eventAsReadBy(ctx, wf.CreatedBy, trigger)
}

func (s *Service) eventAsReadBy(ctx context.Context, owner string, trigger nodes.ERPTriggerData) (nodes.ERPTriggerData, string) {
	entityType, entityID := workflowsvc.EventRecord(trigger)
	right := viewRightOf(entityType, entityID, trigger.Payload)
	if !ownerHolds(ctx, owner, right) {
		return trigger, ownerCannotViewReason(right.on(entityType))
	}
	if reason := s.ownerSeesEventRecord(ctx, owner, right.entityType, right.entityID, &trigger); reason != "" {
		return trigger, reason
	}
	if !ownerMayReadPay(ctx, owner) {
		trigger.Payload = redact.EventPayloadWithoutPay(trigger.EventType, trigger.Payload)
	}
	return trigger, ""
}

// withoutEventRecord is the event as a skipped run stores it when its record
// may not be shown: what happened and to which record, without the record.
func withoutEventRecord(trigger nodes.ERPTriggerData) nodes.ERPTriggerData {
	trigger.Payload = map[string]any{
		workflowtriggers.PayloadEntityID:   trigger.EntityID,
		workflowtriggers.PayloadEntityType: trigger.Payload[workflowtriggers.PayloadEntityType],
	}
	trigger.ActorEmail, trigger.ActorName = "", ""
	return trigger
}

// triggerOwnerWarning is the save-time form of the rule: a workflow whose
// event trigger is about a record type its owner may not view will never
// start. owner is who the workflow runs as (its creator).
func triggerOwnerWarning(ctx context.Context, wf *wftypes.Workflow, owner string) []wftypes.GraphIssue {
	for _, node := range wf.Nodes {
		if node.Type != workflowtriggers.ERPEventNodeType {
			continue
		}
		event := workflowtriggers.NodeInputValue(node, workflowtriggers.InputEventName)
		entityType := wftypes.EventEntityType(event)
		if entityType == "" {
			entityType = strings.TrimSpace(workflowtriggers.NodeInputValue(node, workflowtriggers.InputEntityType))
		}
		right := viewRightOf(entityType, "", nil)
		if ownerHolds(ctx, owner, right) {
			continue
		}
		return []wftypes.GraphIssue{{
			NodeID: node.ID, Field: workflowtriggers.InputEventName,
			Code: wftypes.IssueTriggerOwnerCannotView, Severity: wftypes.IssueSeverityWarning,
			Message: fmt.Sprintf("this workflow will not start: its owner is not allowed to view %s records, and a run acts with its owner's permissions", right.on(entityType)),
			Params:  map[string]any{"entityType": right.on(entityType)},
		}}
	}
	return nil
}
