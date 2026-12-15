package workflow

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/expressions"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// DescribeForCaller fills what only the server knows about a workflow for the
// person reading it, on the answer of a read, a save or an install:
//
//   - CanChange / CanShare: whether this caller may change the workflow and
//     its sharing (the rule of mayChangeWorkflow and ensureCanManageSharing),
//     so the pages need not rebuild the rule from owner, permission and
//     collaborator list;
//   - a warning for every step that notifies a role nobody in the company
//     holds. Such a step fails the first time it runs; said here, the studio
//     lists it as a problem before the workflow is switched on;
//   - a warning when the workflow starts on an event about records its owner
//     may not view: it would never start (trigger_owner_view.go).
//
// A rule's draft row and a decision table belong to their company, not to a
// person, and run no notify steps: they are left as they are.
func (s *Service) DescribeForCaller(ctx context.Context, wf *wftypes.Workflow) {
	if wf == nil || wf.IsTableOnly() || !isWorkflowKind(wf.Kind) {
		return
	}
	canShare := ownsOrAdministers(ctx, wf)
	canChange := canShare || s.mayChangeWorkflow(ctx, wf) == nil
	wf.CanChange, wf.CanShare = &canChange, &canShare
	wf.Issues = append(wf.Issues, s.unstaffedRoleWarnings(ctx, wf)...)
	owner := wf.CreatedBy
	if owner == "" {
		owner = tenant.FromContext(ctx).UserID
	}
	wf.Issues = append(wf.Issues, triggerOwnerWarning(ctx, wf, owner)...)
}

func isWorkflowKind(kind string) bool {
	switch kind {
	case "", "workflow", "automation":
		return true
	}
	return false
}

const (
	notifyStepType  = "erp-send-notification"
	notifyRoleInput = "role"
)

// notifiedRoles lists, per step, the role a notify step addresses when it is
// written out in the step. A role computed at run time ({{ }}) cannot be
// checked beforehand, and a step that names a user ignores its role.
func notifiedRoles(wf *wftypes.Workflow) map[string]string {
	steps, _ := wftypes.ExecutableGraph(wf.Nodes, wf.Edges)
	out := map[string]string{}
	for _, step := range steps {
		if step.Type != notifyStepType {
			continue
		}
		var role, user string
		for _, input := range step.Inputs {
			value, _ := input.Value.(string)
			switch input.Name {
			case notifyRoleInput:
				role = strings.TrimSpace(value)
			case "userId":
				user = strings.TrimSpace(value)
			}
		}
		if role == "" || user != "" || expressions.HasTemplate(role) {
			continue
		}
		out[step.ID] = role
	}
	return out
}

// heldRolesQuery lists what the active role assignments of the caller's
// company (and the tenant-wide ones) can be addressed by: the role type, the
// base role of a custom role, and the custom role's id, the three ways a
// notify step finds its recipients (nodes/erp roleUsers).
const heldRolesQuery = `
SELECT DISTINCT lower(coalesce(ur.role_type, '')), lower(coalesce(ur.base_role_type, '')), lower(coalesce(ur.role_id, ''))
FROM user_roles ur
WHERE ur.tenant_id = $1::uuid
  AND (ur.company_id = $2 OR ur.company_id IS NULL OR ur.company_id = '')
  AND ur.is_active IS TRUE
  AND ur.deleted_at IS NULL`

// heldRoles returns every token a role held in the caller's company answers to.
func (s *Service) heldRoles(ctx context.Context) (map[string]bool, error) {
	scope := tenant.FromContext(ctx)
	if s.repo == nil || scope.TenantID == "" {
		return nil, fmt.Errorf("no company in scope")
	}
	rows, err := postgres.Querier(ctx, s.repo.Pool()).Query(ctx, heldRolesQuery, scope.TenantID, scope.CompanyID)
	if err != nil {
		return nil, fmt.Errorf("list held roles: %w", err)
	}
	defer rows.Close()
	held := map[string]bool{}
	for rows.Next() {
		var roleType, base, id string
		if err := rows.Scan(&roleType, &base, &id); err != nil {
			return nil, fmt.Errorf("list held roles: %w", err)
		}
		held[roleType], held[base], held[id] = true, true, true
	}
	return held, rows.Err()
}

// unstaffedRoleWarnings is one warning per notify step whose role nobody in
// the company holds. It never fails a read or a save: when the roles cannot
// be read the workflow is answered without the warnings.
func (s *Service) unstaffedRoleWarnings(ctx context.Context, wf *wftypes.Workflow) []wftypes.GraphIssue {
	roles := notifiedRoles(wf)
	if len(roles) == 0 {
		return nil
	}
	held, err := s.heldRoles(ctx)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "workflow.caller_view.held_roles_failed",
			slog.String("workflow_id", wf.ID), logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "workflow.Service.unstaffedRoleWarnings"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)))
		return nil
	}
	var out []wftypes.GraphIssue
	// Steps are reported in graph order so the list reads like the canvas.
	for _, step := range wf.Nodes {
		role, ok := roles[step.ID]
		if !ok || held[strings.ToLower(role)] {
			continue
		}
		out = append(out, wftypes.GraphIssue{
			NodeID: step.ID, Field: notifyRoleInput,
			Code: wftypes.IssueRoleWithoutMembers, Severity: wftypes.IssueSeverityWarning,
			Message: fmt.Sprintf("nobody in this company holds the role %s, so this step would fail: give someone the role, or choose another role or a person in the step", role),
			Params:  map[string]any{"role": role, "step": step.Name},
		})
	}
	return out
}
