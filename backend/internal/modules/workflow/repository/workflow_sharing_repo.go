package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ShareRow is a persisted workflow_shares record.
type ShareRow struct {
	ID            string
	WorkflowID    string
	Visibility    string
	LinkEnabled   bool
	LinkToken     string
	LinkExpiresAt *time.Time
}

// CollaboratorRow is a persisted workflow_collaborators record.
type CollaboratorRow struct {
	ID      string
	UserID  string
	Email   string
	Role    string
	AddedAt time.Time
}

// GetShare returns the share row for a workflow within the context scope, or
// pgx.ErrNoRows when none exists yet. The caller decides on a default.
func (s *WorkflowStore) GetShare(ctx context.Context, workflowID string) (*ShareRow, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	scope := tenant.FromContext(ctx)
	const q = `SELECT id, workflow_id, visibility, link_enabled, COALESCE(link_token,''), link_expires_at
		FROM workflow_shares
		WHERE workflow_id = $1 AND tenant_id = $2 AND company_id = $3`
	var sh ShareRow
	err := s.querier(ctx).QueryRow(ctx, q, workflowID, scope.TenantID, scope.CompanyID).
		Scan(&sh.ID, &sh.WorkflowID, &sh.Visibility, &sh.LinkEnabled, &sh.LinkToken, &sh.LinkExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, pgx.ErrNoRows
	}
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.sharing.get_workflow_share_failed", "workflow.repository.WorkflowStore.GetShare", "query", err)
		return nil, fmt.Errorf("get workflow share: %w", err)
	}
	return &sh, nil
}

// UpsertShare inserts or updates the share row for a workflow, scoped. ID is
// only used on insert.
func (s *WorkflowStore) UpsertShare(ctx context.Context, id, workflowID, visibility string, linkEnabled bool, linkToken string) error {
	scope := tenant.FromContext(ctx)
	const q = `INSERT INTO workflow_shares
		(id, workflow_id, tenant_id, company_id, visibility, link_enabled, link_token, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7, NOW(), NOW())
		ON CONFLICT (workflow_id, tenant_id, company_id) DO UPDATE SET
			visibility = EXCLUDED.visibility,
			link_enabled = EXCLUDED.link_enabled,
			link_token = EXCLUDED.link_token,
			updated_at = NOW()`
	_, err := s.querier(ctx).Exec(ctx, q,
		id, workflowID, scope.TenantID, scope.CompanyID, visibility, linkEnabled, nullable(linkToken))
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.sharing.upsert_workflow_share_failed", "workflow.repository.WorkflowStore.UpsertShare", "exec", err)
		return fmt.Errorf("upsert workflow share: %w", err)
	}
	return nil
}

// maxWorkflowCollaborators bounds how many collaborators of one workflow are
// read: the share dialog lists them all, and a workflow is shared with a team.
const maxWorkflowCollaborators = 500

// ListCollaborators returns collaborators for a workflow within the context scope.
func (s *WorkflowStore) ListCollaborators(ctx context.Context, workflowID string) ([]CollaboratorRow, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	scope := tenant.FromContext(ctx)
	const q = `SELECT id, user_id, COALESCE(email,''), role, added_at
		FROM workflow_collaborators
		WHERE workflow_id = $1 AND tenant_id = $2 AND company_id = $3
		ORDER BY added_at ASC, id`
	return pagination.ScanCapped(maxWorkflowCollaborators, func(limit, offset int32) ([]CollaboratorRow, error) {
		paged, args := pagination.AppendLimitOffset(q, []any{workflowID, scope.TenantID, scope.CompanyID}, limit, offset)
		rows, err := s.querier(ctx).Query(ctx, paged, args...)
		if err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.sharing.list_workflow_collaborators_failed", "workflow.repository.WorkflowStore.ListCollaborators", "query", err)
			return nil, fmt.Errorf("list workflow collaborators: %w", err)
		}
		defer rows.Close()
		var out []CollaboratorRow
		for rows.Next() {
			var c CollaboratorRow
			if err := rows.Scan(&c.ID, &c.UserID, &c.Email, &c.Role, &c.AddedAt); err != nil {
				logWorkflowRepoInfra(ctx, "workflow.repo.sharing.scan_workflow_collaborator_failed", "workflow.repository.WorkflowStore.ListCollaborators", "scan", err)
				return nil, fmt.Errorf("scan workflow collaborator: %w", err)
			}
			out = append(out, c)
		}
		if err := rows.Err(); err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.sharing.listcollaborators.rows_err", "workflow.repository.WorkflowStore.ListCollaborators", "rows_err", err)
			return out, err
		}
		return out, nil
	})
}

// UpsertCollaborator inserts or updates a collaborator's role, scoped. ID is
// only used on insert.
func (s *WorkflowStore) UpsertCollaborator(ctx context.Context, id, workflowID, userID, email, role string) error {
	scope := tenant.FromContext(ctx)
	const q = `INSERT INTO workflow_collaborators
		(id, workflow_id, tenant_id, company_id, user_id, email, role, added_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7, NOW())
		ON CONFLICT (workflow_id, user_id, tenant_id, company_id) DO UPDATE SET
			role = EXCLUDED.role,
			email = COALESCE(NULLIF(EXCLUDED.email, ''), workflow_collaborators.email)`
	_, err := s.querier(ctx).Exec(ctx, q,
		id, workflowID, scope.TenantID, scope.CompanyID, userID, nullable(email), role)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.sharing.upsert_workflow_collaborator_failed", "workflow.repository.WorkflowStore.UpsertCollaborator", "exec", err)
		return fmt.Errorf("upsert workflow collaborator: %w", err)
	}
	return nil
}

// UpdateCollaboratorRole updates an existing collaborator's role, scoped.
func (s *WorkflowStore) UpdateCollaboratorRole(ctx context.Context, workflowID, userID, role string) error {
	scope := tenant.FromContext(ctx)
	const q = `UPDATE workflow_collaborators SET role = $1
		WHERE workflow_id = $2 AND user_id = $3 AND tenant_id = $4 AND company_id = $5`
	tag, err := s.querier(ctx).Exec(ctx, q, role, workflowID, userID, scope.TenantID, scope.CompanyID)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.sharing.update_workflow_collaborator_role_failed", "workflow.repository.WorkflowStore.UpdateCollaboratorRole", "exec", err)
		return fmt.Errorf("update workflow collaborator role: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return NotFound()
	}
	return nil
}

// PublicSharedWorkflow is a read-only workflow payload resolved from a share
// link token. It carries only the canvas shape (node ids, types, positions,
// titles and edges) — never node inputs, which can hold credentials.
type PublicSharedWorkflow struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Description string           `json:"description,omitempty"`
	Visibility  string           `json:"visibility"`
	Nodes       []map[string]any `json:"nodes"`
	Edges       []map[string]any `json:"edges"`
	ReadOnly    bool             `json:"readOnly"`
}

// SetShareLinkExpiry sets (or clears, with nil) the public link deadline, scoped.
func (s *WorkflowStore) SetShareLinkExpiry(ctx context.Context, workflowID string, expiresAt *time.Time) error {
	scope := tenant.FromContext(ctx)
	const q = `UPDATE workflow_shares SET link_expires_at = $1, updated_at = NOW()
		WHERE workflow_id = $2 AND tenant_id = $3 AND company_id = $4`
	if _, err := s.querier(ctx).Exec(ctx, q, expiresAt, workflowID, scope.TenantID, scope.CompanyID); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.sharing.set_share_link_expiry_failed", "workflow.repository.WorkflowStore.SetShareLinkExpiry", "exec", err)
		return fmt.Errorf("set workflow share link expiry: %w", err)
	}
	return nil
}

// ErrShareLinkExpired is returned by GetPublicWorkflowByShareToken when the
// share link exists but its expiry timestamp is in the past. Handlers should
// map this to HTTP 410 Gone.
var ErrShareLinkExpired = errors.New("share link has expired")

// GetPublicWorkflowByShareToken resolves an enabled public share link to workflow canvas data.
//
// This backs an unauthenticated route (GET /workflow/share/{token}), so ctx
// carries no tenant scope: the unguessable link_token is itself the
// credential. workflow_shares and workflows are FORCE ROW LEVEL SECURITY, so
// the lookup runs with an RLS bypass. The share row must belong to the
// workflow's own tenant and company, and a link of a company or workspace
// that was deactivated or deleted opens nothing.
func (s *WorkflowStore) GetPublicWorkflowByShareToken(ctx context.Context, token string) (*PublicSharedWorkflow, error) {
	ctx = tenant.BypassContext(postgres.ReadQueryCtx(ctx, s.pool))
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, pgx.ErrNoRows
	}
	const q = `SELECT w.id, COALESCE(w.name,''), COALESCE(w.description,''), ws.visibility, w.data, ws.link_expires_at
		FROM workflow_shares ws
		INNER JOIN workflows w ON w.id = ws.workflow_id
			AND w.tenant_id = ws.tenant_id AND w.company_id = ws.company_id
		INNER JOIN companies c ON c.id = w.company_id AND c.tenant_id = w.tenant_id
			AND c.deleted_at IS NULL AND c.is_active IS TRUE
		INNER JOIN tenants t ON t.id = w.tenant_id AND t.deleted_at IS NULL AND t.is_active IS TRUE
		WHERE ws.link_enabled = true
		  AND ws.link_token = $1
		  AND ws.visibility = 'public'
		  AND w.deleted_at IS NULL
		LIMIT 1`
	var id, name, description, visibility string
	var data []byte
	var expiresAt *time.Time
	err := s.pool.QueryRow(ctx, q, token).Scan(&id, &name, &description, &visibility, &data, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, pgx.ErrNoRows
	}
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.sharing.get_public_workflow_by_share_token_failed", "workflow.repository.WorkflowStore.GetPublicWorkflowByShareToken", "query", err)
		return nil, fmt.Errorf("get public workflow by share token: %w", err)
	}
	// Enforce expiry: return 410-mappable error if the link has a deadline that has passed.
	if expiresAt != nil && time.Now().After(*expiresAt) {
		return nil, ErrShareLinkExpired
	}
	graph := map[string]any{}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &graph); err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.sharing.unmarshal_public_workflow_graph_failed", "workflow.repository.WorkflowStore.GetPublicWorkflowByShareToken", "marshal", err)
			return nil, fmt.Errorf("unmarshal public workflow graph: %w", err)
		}
	}
	nodes, edges := publicGraph(graph)
	return &PublicSharedWorkflow{
		ID:          id,
		Name:        name,
		Description: description,
		Visibility:  visibility,
		Nodes:       nodes,
		Edges:       edges,
		ReadOnly:    true,
	}, nil
}

// publicGraph allow-lists what an anonymous share-link viewer may see: node
// id/type/position/size and display title, and edge endpoints. Everything
// else (node inputs such as fetch headers, API keys, passwords, connection
// strings, credential references) is dropped.
func publicGraph(g map[string]any) ([]map[string]any, []map[string]any) {
	rawNodes, _ := g["nodes"].([]any)
	nodes := make([]map[string]any, 0, len(rawNodes))
	for _, n := range rawNodes {
		node, ok := n.(map[string]any)
		if !ok {
			continue
		}
		out := map[string]any{}
		for _, k := range []string{"id", "type", "position", "width", "height"} {
			if v, ok := node[k]; ok {
				out[k] = v
			}
		}
		data := map[string]any{}
		if name, ok := node["name"].(string); ok && name != "" {
			data["title"] = name
		}
		if nodeData, ok := node["data"].(map[string]any); ok {
			for _, k := range []string{"title", "label"} {
				if v, ok := nodeData[k].(string); ok {
					data[k] = v
				}
			}
		}
		out["data"] = data
		if _, ok := out["position"]; !ok {
			out["position"] = map[string]any{"x": 0, "y": 0}
		}
		nodes = append(nodes, out)
	}
	rawEdges, _ := g["edges"].([]any)
	edges := make([]map[string]any, 0, len(rawEdges))
	for _, e := range rawEdges {
		edge, ok := e.(map[string]any)
		if !ok {
			continue
		}
		out := map[string]any{}
		for _, k := range []string{"id", "source", "target", "sourceHandle", "targetHandle"} {
			if v, ok := edge[k].(string); ok {
				out[k] = v
			}
		}
		// Persisted edges name their ports sourceOutput/targetInput.
		if v, ok := edge["sourceOutput"].(string); ok && out["sourceHandle"] == nil {
			out["sourceHandle"] = v
		}
		if v, ok := edge["targetInput"].(string); ok && out["targetHandle"] == nil {
			out["targetHandle"] = v
		}
		edges = append(edges, out)
	}
	return nodes, edges
}

// DeleteCollaborator removes a collaborator, scoped.
func (s *WorkflowStore) DeleteCollaborator(ctx context.Context, workflowID, userID string) error {
	scope := tenant.FromContext(ctx)
	const q = `DELETE FROM workflow_collaborators
		WHERE workflow_id = $1 AND user_id = $2 AND tenant_id = $3 AND company_id = $4`
	tag, err := s.querier(ctx).Exec(ctx, q, workflowID, userID, scope.TenantID, scope.CompanyID)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.sharing.delete_workflow_collaborator_failed", "workflow.repository.WorkflowStore.DeleteCollaborator", "exec", err)
		return fmt.Errorf("delete workflow collaborator: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return NotFound()
	}
	return nil
}

// GetShareForUpdate returns the share row with a row-level lock (FOR UPDATE).
// Must be called inside an active transaction.
func (s *WorkflowStore) GetShareForUpdate(ctx context.Context, workflowID string) (*ShareRow, error) {
	scope := tenant.FromContext(ctx)
	const q = `SELECT id, workflow_id, visibility, link_enabled, COALESCE(link_token,''), link_expires_at
		FROM workflow_shares
		WHERE workflow_id = $1 AND tenant_id = $2 AND company_id = $3
		FOR UPDATE`
	var sh ShareRow
	err := s.querier(ctx).QueryRow(ctx, q, workflowID, scope.TenantID, scope.CompanyID).
		Scan(&sh.ID, &sh.WorkflowID, &sh.Visibility, &sh.LinkEnabled, &sh.LinkToken, &sh.LinkExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, pgx.ErrNoRows
	}
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.sharing.get_workflow_share_for_update_failed", "workflow.repository.WorkflowStore.GetShareForUpdate", "exec", err)
		return nil, fmt.Errorf("get workflow share for update: %w", err)
	}
	return &sh, nil
}
