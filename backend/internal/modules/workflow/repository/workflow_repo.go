package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// WorkflowStore handles company-scoped workflow, execution, and canvas template persistence.
type WorkflowStore struct {
	pool db.Pool
}

// ErrVersionConflict is returned by a versioned write when the row no longer
// carries the updated_at the caller based its change on (or is gone).
var ErrVersionConflict error = apperr.Conflict("workflow was updated by another session")

// workflowTriggerTables hold one row per workflow, keyed by workflow_id.
var workflowTriggerTables = []string{
	"workflow_scheduled_triggers",
	"workflow_email_triggers",
	"workflow_endpoint_triggers",
	"workflow_bot_triggers",
}

// NewWorkflowStore creates a workflow persistence store.
func NewWorkflowStore(pool db.Pool) *WorkflowStore {
	return &WorkflowStore{pool: pool}
}

func (s *WorkflowStore) querier(ctx context.Context) db.DBTX {
	return postgres.Querier(ctx, s.pool)
}

// Pool exposes the backing pool for transaction helpers in the root repository.
func (s *WorkflowStore) Pool() db.Pool { return s.pool }

// ---- workflows ----------------------------------------------------------

const workflowSelectCols = `id, COALESCE(name,''), COALESCE(description,''), trigger, COALESCE(runtime,''),
	enabled, data, created_at, updated_at,
	COALESCE(kind,'automation'), COALESCE(logic_key,''), COALESCE(logic_status,'draft'),
	COALESCE(published_revision_id,''), created_by`

func applyWorkflowGraphFields(ctx context.Context, w *wftypes.Workflow, data []byte) error {
	var graph wftypes.WorkflowGraph
	if len(data) > 0 {
		if err := json.Unmarshal(data, &graph); err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.unmarshal_graph_failed", "workflow.repository.WorkflowStore.applyWorkflowGraphFields", "unmarshal", err)
			return fmt.Errorf("unmarshal workflow graph: %w", err)
		}
	}
	w.ApplyGraph(graph)
	return nil
}

// GetWorkflow fetches a single workflow by id, scoped.
func (s *WorkflowStore) GetWorkflow(ctx context.Context, id string) (*wftypes.Workflow, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	scope := tenant.FromContext(ctx)
	vis, visArgs := privateVisibilityClause(ctx, 4)
	q := `SELECT ` + workflowSelectCols + `
		FROM workflows
		WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL` + vis
	row := s.querier(ctx).QueryRow(ctx, q, append([]any{id, scope.TenantID, scope.CompanyID}, visArgs...)...)
	w, err := scanWorkflow(ctx, row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound()
	}
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.get.query_failed", "workflow.repository.WorkflowStore.GetWorkflow", "query", err)
		return nil, fmt.Errorf("get workflow: %w", err)
	}
	return w, nil
}

// GetWorkflowCompanyID resolves the company_id owning a workflow from just
// (id, tenantID), for public trigger entry points (bot/email/HTTP webhooks)
// that only have the workflow id and tenant id from the URL and do not yet
// know the workflow's company.
//
// GetWorkflow requires company_id as an input filter, so it cannot be used to discover a company that is not
// yet known. This lookup is scoped to tenantID (never cross-tenant) but omits
// company_id from the WHERE clause by design, so it needs an RLS bypass:
// workflows is FORCE ROW LEVEL SECURITY, and the caller's context carries no
// company (and often no tenant GUC bypass) at this point. tenantID must come
// from a trusted source (the URL segment already validated by
// ScopeTriggerRequest), not from a caller-controlled scope, since this bypass
// only re-adds the tenant_id filter, not a full RLS bypass of tenant
// isolation.
func (s *WorkflowStore) GetWorkflowCompanyID(ctx context.Context, id, tenantID string) (string, error) {
	ctx = tenant.BypassContext(postgres.ReadQueryCtx(ctx, s.pool))
	const q = `SELECT company_id FROM workflows WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL`
	var companyID string
	err := s.querier(ctx).QueryRow(ctx, q, id, tenantID).Scan(&companyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", NotFound()
	}
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.get_company_id.query_failed", "workflow.repository.WorkflowStore.GetWorkflowCompanyID", "query", err)
		return "", fmt.Errorf("get workflow company id: %w", err)
	}
	return companyID, nil
}

// CreateWorkflow inserts a workflow. ID, timestamps and scope must be set.
// The INSERT and tag-mapping sync run inside a single transaction so they are atomic.
func (s *WorkflowStore) CreateWorkflow(ctx context.Context, w *wftypes.Workflow) error {
	graph, err := json.Marshal(w.Document())
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.marshal_graph_failed", "workflow.repository.WorkflowStore.CreateWorkflow", "marshal", err)
		return fmt.Errorf("marshal workflow graph: %w", err)
	}
	kind := w.Kind
	if kind == "" {
		kind = "automation"
	}
	if w.CreatedBy == "" {
		return errors.New("create workflow: owner (created_by) is required")
	}
	var sourceVersion any
	if w.TemplateKey != "" {
		sourceVersion = w.SourceTemplateVersion
	}

	// RunInTx joins an ambient RLS tx when present; a raw pool.Begin nested on
	// the RLS pool errors non-retryably.
	return postgres.RunInTx(ctx, s.pool, func(tx pgx.Tx) error {
		const q = `INSERT INTO workflows
		(id, tenant_id, company_id, name, description, trigger, runtime, enabled, data, created_at, updated_at,
		 kind, created_by, source_platform_template_id, source_tenant_template_id, source_template_version, template_key)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`
		if _, err := tx.Exec(ctx, q,
			w.ID, w.TenantID, w.CompanyID, w.Name, nullable(w.Description), w.Trigger,
			nullable(w.Runtime), w.Enabled, graph, w.CreatedAt, w.UpdatedAt,
			kind, w.CreatedBy, nullable(w.SourcePlatformTemplateID), nullable(w.SourceTenantTemplateID),
			sourceVersion, nullable(w.TemplateKey),
		); err != nil {
			return fmt.Errorf("create workflow: %w", err)
		}
		// A new automation starts private to its owner (plus collaborators
		// and admins).
		if kind == "automation" {
			if _, err := tx.Exec(ctx, `INSERT INTO workflow_shares
				(id, workflow_id, tenant_id, company_id, visibility, link_enabled, created_at, updated_at)
				VALUES ($1, $2, $3, $4, 'private', false, NOW(), NOW())
				ON CONFLICT (workflow_id, tenant_id, company_id) DO NOTHING`,
				uuid.NewString(), w.ID, w.TenantID, w.CompanyID); err != nil {
				return fmt.Errorf("create workflow share: %w", err)
			}
		}
		if err := s.syncTagMappingsTx(ctx, tx, w.ID, w.TenantID, w.CompanyID, wftypes.NormalizeTags(w.Tags)); err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.sync_tags_failed", "workflow.repository.WorkflowStore.CreateWorkflow", "exec", err)
			return fmt.Errorf("sync workflow tags: %w", err)
		}
		return nil
	})
}

// UpdateWorkflow updates an existing workflow's fields and graph, scoped.
// The UPDATE and tag-mapping sync run inside a single transaction so they are atomic.
func (s *WorkflowStore) UpdateWorkflow(ctx context.Context, w *wftypes.Workflow) error {
	scope := tenant.FromContext(ctx)
	graph, err := json.Marshal(w.Document())
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.marshal_graph_failed", "workflow.repository.WorkflowStore.UpdateWorkflow", "marshal", err)
		return fmt.Errorf("marshal workflow graph: %w", err)
	}
	kind := w.Kind
	if kind == "" {
		kind = "automation"
	}

	// RunInTx joins an ambient RLS tx when present; a raw pool.Begin nested on
	// the RLS pool errors non-retryably.
	return postgres.RunInTx(ctx, s.pool, func(tx pgx.Tx) error {
		const q = `UPDATE workflows
		SET name = $1, description = $2, trigger = $3, runtime = $4, enabled = $5,
			data = $6, updated_at = $7, kind = $8
		WHERE id = $9 AND tenant_id = $10 AND company_id = $11 AND deleted_at IS NULL
			AND ($12::timestamptz IS NULL OR updated_at = $12)`
		ct, err := tx.Exec(ctx, q,
			w.Name, nullable(w.Description), w.Trigger, nullable(w.Runtime), w.Enabled,
			graph, w.UpdatedAt, kind, w.ID, scope.TenantID, scope.CompanyID, w.ExpectedUpdatedAt,
		)
		if err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.update.exec_failed", "workflow.repository.WorkflowStore.UpdateWorkflow", "exec", err)
			return fmt.Errorf("update workflow: %w", err)
		}
		if ct.RowsAffected() == 0 {
			if w.ExpectedUpdatedAt != nil {
				return ErrVersionConflict
			}
			return NotFound()
		}
		if err := s.syncTagMappingsTx(ctx, tx, w.ID, scope.TenantID, scope.CompanyID, wftypes.NormalizeTags(w.Tags)); err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.sync_tags_failed", "workflow.repository.WorkflowStore.UpdateWorkflow", "exec", err)
			return fmt.Errorf("sync workflow tags: %w", err)
		}
		return nil
	})
}

// SetEnabled toggles a workflow's enabled flag, scoped, and records the caller
// as the last editor.
func (s *WorkflowStore) SetEnabled(ctx context.Context, id string, enabled bool, expected *time.Time) (time.Time, error) {
	scope := tenant.FromContext(ctx)
	const q = `UPDATE workflows SET enabled = $1, updated_at = GREATEST(NOW(), updated_at + interval '1 microsecond'),
			data = CASE WHEN $6::text = '' THEN data ELSE jsonb_set(data, '{updatedBy}', to_jsonb($6::text)) END
		WHERE id = $2 AND tenant_id = $3 AND company_id = $4 AND deleted_at IS NULL
			AND ($5::timestamptz IS NULL OR updated_at = $5)
		RETURNING updated_at`
	var updatedAt time.Time
	err := s.querier(ctx).QueryRow(ctx, q, enabled, id, scope.TenantID, scope.CompanyID, expected, scope.UserID).Scan(&updatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if expected != nil {
				return time.Time{}, ErrVersionConflict
			}
			return time.Time{}, NotFound()
		}
		logWorkflowRepoInfra(ctx, "workflow.repo.set_enabled.exec_failed", "workflow.repository.WorkflowStore.SetEnabled", "exec", err)
		return time.Time{}, fmt.Errorf("set workflow enabled: %w", err)
	}
	return updatedAt, nil
}

// SetFirstPublished names the published revision of a workflow that has none.
// updated_at stays: the workflow is what its editors opened.
func (s *WorkflowStore) SetFirstPublished(ctx context.Context, id, revisionID string) error {
	scope := tenant.FromContext(ctx)
	const q = `UPDATE workflows SET published_revision_id = $1
		WHERE id = $2 AND tenant_id = $3 AND company_id = $4 AND deleted_at IS NULL
			AND COALESCE(published_revision_id, '') = ''`
	tag, err := s.querier(ctx).Exec(ctx, q, revisionID, id, scope.TenantID, scope.CompanyID)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.first_published.exec_failed", "workflow.repository.WorkflowStore.SetFirstPublished", "exec", err)
		return fmt.Errorf("set the first published revision: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrVersionConflict
	}
	return nil
}

// DeleteWorkflow soft-deletes a workflow, scoped, and removes its trigger rows
// in the same transaction so no schedule, queue, endpoint, email or bot binding
// outlives it.
func (s *WorkflowStore) DeleteWorkflow(ctx context.Context, id string) error {
	scope := tenant.FromContext(ctx)
	return postgres.RunInTx(ctx, s.pool, func(tx pgx.Tx) error {
		const q = `UPDATE workflows SET deleted_at = NOW(), updated_at = NOW()
			WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL`
		tag, err := tx.Exec(ctx, q, id, scope.TenantID, scope.CompanyID)
		if err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.delete.exec_failed", "workflow.repository.WorkflowStore.DeleteWorkflow", "exec", err)
			return fmt.Errorf("delete workflow: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return NotFound()
		}
		for _, table := range workflowTriggerTables {
			if _, err := tx.Exec(ctx,
				`DELETE FROM `+table+` WHERE workflow_id = $1 AND tenant_id = $2 AND company_id = $3`,
				id, scope.TenantID, scope.CompanyID,
			); err != nil {
				logWorkflowRepoInfra(ctx, "workflow.repo.delete.triggers_failed", "workflow.repository.WorkflowStore.DeleteWorkflow", "exec", err)
				return fmt.Errorf("delete workflow triggers (%s): %w", table, err)
			}
		}
		return nil
	})
}
