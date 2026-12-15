package workflow

import (
	"context"
	"slices"

	workflowplatform "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/platform"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A logic rule's draft row lives in the workflows table next to the
// automations, but it is the company's rule, read and changed under the logic
// permissions. The workflow permissions alone reach automations only.

var errLogicRuleEdit = apperr.Forbidden("changing a logic rule requires the logic edit permission")

// mayChangeLogicRule is the rule of mayChangeWorkflow for a logic rule's row.
// A context without a user is the server itself.
func mayChangeLogicRule(ctx context.Context) error {
	if tenant.FromContext(ctx).UserID == "" {
		return nil
	}
	if authorizationPort().CheckPermission(ctx, workflowplatform.LogicResource, plugincaps.ActionEdit) != nil {
		return errLogicRuleEdit
	}
	return nil
}

// mayReadDocument reports whether the caller of the automation routes may
// read wf: any automation, a logic rule only with the logic view permission.
func mayReadDocument(ctx context.Context, wf *wftypes.Workflow) bool {
	return wf == nil || isWorkflowKind(wf.Kind) || mayReadLogicRules(ctx)
}

func mayReadLogicRules(ctx context.Context) bool {
	return authorizationPort().CheckPermission(ctx, workflowplatform.LogicResource, plugincaps.ActionView) == nil
}

// readableDocuments drops the logic rules the caller may not read.
func readableDocuments(ctx context.Context, wfs []wftypes.Workflow) []wftypes.Workflow {
	isRule := func(wf wftypes.Workflow) bool { return !isWorkflowKind(wf.Kind) }
	if !slices.ContainsFunc(wfs, isRule) || mayReadLogicRules(ctx) {
		return wfs
	}
	return slices.DeleteFunc(wfs, isRule)
}
