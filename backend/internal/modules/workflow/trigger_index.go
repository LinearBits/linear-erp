package workflow

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	workflowtriggers "github.com/LinearBits/linear-erp/internal/modules/workflow/service/triggers"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The event listener's reads: narrow queries that never load a graph.

// eventTriggerNodesSQL lists the ERP-event trigger nodes of the scope's
// enabled workflows, with their inputs and company. A scope without a company
// (a tenant-wide event) reads every company of the tenant.
const eventTriggerNodesSQL = `SELECT w.id, w.company_id, n.node->'inputs'
	FROM workflows w
	CROSS JOIN LATERAL jsonb_array_elements(
		CASE WHEN jsonb_typeof(w.data->'nodes') = 'array' THEN w.data->'nodes' ELSE '[]'::jsonb END
	) AS n(node)
	WHERE w.tenant_id = $1 AND ($2 = '' OR w.company_id = $2) AND w.deleted_at IS NULL AND w.enabled
		AND n.node->>'type' = 'receive-erp-event'`

// workflowsVersionSQL changes with every create, save, switch on or off and
// delete of the scope's workflows: each write sets updated_at (an enable or
// disable strictly increases it) and a delete drops the row from the count.
// A scope without a company covers every company of the tenant.
const workflowsVersionSQL = `SELECT COUNT(*), COALESCE(MAX(updated_at), 'epoch'::timestamptz)
	FROM workflows WHERE tenant_id = $1 AND ($2 = '' OR company_id = $2) AND deleted_at IS NULL`

// ListEventTriggers implements workflowtriggers.EventTriggerService.
func (s *Service) ListEventTriggers(ctx context.Context) ([]workflowtriggers.EventTrigger, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.repo.pool)
	scope := tenant.FromContext(ctx)
	rows, err := s.repo.querier(ctx).Query(ctx, eventTriggerNodesSQL, scope.TenantID, scope.CompanyID)
	if err != nil {
		return nil, fmt.Errorf("list event triggers: %w", err)
	}
	defer rows.Close()
	var out []workflowtriggers.EventTrigger
	for rows.Next() {
		var id, companyID string
		var raw []byte
		if err := rows.Scan(&id, &companyID, &raw); err != nil {
			return nil, fmt.Errorf("read event trigger: %w", err)
		}
		inputs := triggerInputs(raw)
		if t, ok := workflowtriggers.NewEventTrigger(id, inputs[workflowtriggers.InputEventName],
			inputs[workflowtriggers.InputEntityType], inputs[workflowtriggers.InputToStatus]); ok {
			t.CompanyID = companyID
			out = append(out, t)
		}
	}
	return out, rows.Err()
}

// triggerInputs maps a node's string inputs by name; a malformed list reads
// as no inputs (the trigger then names no event and never fires).
func triggerInputs(raw []byte) map[string]string {
	var params []struct {
		Name  string `json:"name"`
		Value any    `json:"value"`
	}
	_ = json.Unmarshal(raw, &params)
	out := make(map[string]string, len(params))
	for _, p := range params {
		if v, ok := p.Value.(string); ok {
			out[p.Name] = v
		}
	}
	return out
}

// WorkflowsVersion implements workflowtriggers.EventTriggerService.
func (s *Service) WorkflowsVersion(ctx context.Context) (string, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.repo.pool)
	scope := tenant.FromContext(ctx)
	var count int64
	var latest any
	if err := s.repo.querier(ctx).QueryRow(ctx, workflowsVersionSQL, scope.TenantID, scope.CompanyID).Scan(&count, &latest); err != nil {
		return "", fmt.Errorf("read workflows version: %w", err)
	}
	return fmt.Sprintf("%d|%v", count, latest), nil
}

// triggerNamesSQL reads the workspace name and the acting user's email and
// name; a blank or unknown user, or one of another workspace (the actor id
// comes with the event), reads as blanks.
const triggerNamesSQL = `SELECT
	COALESCE((SELECT name FROM tenants WHERE id::text = $1), ''),
	COALESCE((SELECT email FROM workspace_members WHERE id::text = $2 AND $2 <> '' AND tenant_id::text = $1), ''),
	COALESCE((SELECT full_name FROM workspace_members WHERE id::text = $2 AND $2 <> '' AND tenant_id::text = $1), '')`

// TriggerNames implements workflowtriggers.EventTriggerService.
func (s *Service) TriggerNames(ctx context.Context, actorID string) (workflowtriggers.TriggerNames, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.repo.pool)
	var names workflowtriggers.TriggerNames
	err := s.repo.querier(ctx).QueryRow(ctx, triggerNamesSQL, tenant.FromContext(ctx).TenantID, actorID).
		Scan(&names.TenantName, &names.ActorEmail, &names.ActorName)
	if err != nil {
		return workflowtriggers.TriggerNames{}, fmt.Errorf("read trigger names: %w", err)
	}
	return names, nil
}

// triggerKeyWorkflowsSQL lists the scope's enabled workflows bound to a
// trigger key: the trigger column (an ERP-event workflow stores its event
// there) or, for a graph saved before the column was derived, its ERP-event
// node.
const triggerKeyWorkflowsSQL = `SELECT w.id FROM workflows w
	WHERE w.tenant_id = $1 AND w.company_id = $2 AND w.deleted_at IS NULL AND w.enabled
		AND (LOWER(COALESCE(w.trigger, '')) = LOWER($3)
			OR w.data->'nodes' @> jsonb_build_array(jsonb_build_object(
				'type', 'receive-erp-event',
				'inputs', jsonb_build_array(jsonb_build_object('name', 'eventName', 'value', $3::text)))))
	ORDER BY w.id`

func (s *Service) enabledWorkflowIDsForTrigger(ctx context.Context, triggerKey string) ([]string, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.repo.pool)
	scope := tenant.FromContext(ctx)
	rows, err := s.repo.querier(ctx).Query(ctx, triggerKeyWorkflowsSQL, scope.TenantID, scope.CompanyID, triggerKey)
	if err != nil {
		return nil, fmt.Errorf("resolve trigger %q: %w", triggerKey, err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

var _ workflowtriggers.EventTriggerService = (*Service)(nil)
