package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// resolveWorkflowTagID returns the id of the company's tag of that name,
// creating the tag when it is new. Two saves that introduce the same tag at
// once both get it: the one that loses the insert waits for the winner's
// transaction and then reads the winner's row.
func (s *WorkflowStore) resolveWorkflowTagID(
	ctx context.Context,
	q db.DBTX,
	tenantID, companyID, name string,
) (string, error) {
	const sel = `SELECT id FROM workflow_tags
		WHERE tenant_id = $1 AND company_id = $2 AND name = $3 AND deleted_at IS NULL`
	var id string
	err := q.QueryRow(ctx, sel, tenantID, companyID, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		logWorkflowRepoInfra(ctx, "workflow.repo.tags.lookup_workflow_tag_failed", "workflow.repository.WorkflowStore.resolveWorkflowTagID", "query", err)
		return "", fmt.Errorf("lookup workflow tag %q: %w", name, err)
	}
	id = uuid.New().String()
	const ins = `INSERT INTO workflow_tags (id, tenant_id, company_id, name, created_at, updated_at)
		VALUES ($1, $2, $3, $4, NOW(), NOW())
		ON CONFLICT (tenant_id, company_id, name) WHERE deleted_at IS NULL DO NOTHING`
	inserted, err := q.Exec(ctx, ins, id, tenantID, companyID, name)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.tags.insert_workflow_tag_q_failed", "workflow.repository.WorkflowStore.resolveWorkflowTagID", "exec", err)
		return "", fmt.Errorf("insert workflow tag %q: %w", name, err)
	}
	if inserted.RowsAffected() == 1 {
		return id, nil
	}
	if err := q.QueryRow(ctx, sel, tenantID, companyID, name).Scan(&id); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.tags.lookup_workflow_tag_failed", "workflow.repository.WorkflowStore.resolveWorkflowTagID", "query", err)
		return "", fmt.Errorf("lookup workflow tag %q: %w", name, err)
	}
	return id, nil
}

// syncTagMappingsTx executes the tag sync within an already-open querier (tx or pool).
// The caller is responsible for committing or rolling back the surrounding transaction.
func (s *WorkflowStore) syncTagMappingsTx(
	ctx context.Context,
	q db.DBTX,
	workflowID, tenantID, companyID string,
	tagNames []string,
) error {
	const del = `DELETE FROM workflows_tags_mapping WHERE workflow_id = $1`
	if _, err := q.Exec(ctx, del, workflowID); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.tags.clear_workflow_tag_mappings_failed", "workflow.repository.WorkflowStore.syncTagMappingsTx", "exec", err)
		return fmt.Errorf("clear workflow tag mappings: %w", err)
	}

	for _, name := range tagNames {
		tagID, err := s.resolveWorkflowTagID(ctx, q, tenantID, companyID, name)
		if err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.tags.synctagmappingstx_failed", "workflow.repository.WorkflowStore.syncTagMappingsTx", "exec", err)
			return err
		}
		const ins = `INSERT INTO workflows_tags_mapping (workflow_id, tag_id, created_at)
			VALUES ($1, $2, NOW())
			ON CONFLICT (workflow_id, tag_id) DO NOTHING`
		if _, err := q.Exec(ctx, ins, workflowID, tagID); err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.tags.map_workflow_tag_q_failed", "workflow.repository.WorkflowStore.syncTagMappingsTx", "exec", err)
			return fmt.Errorf("map workflow tag %q: %w", name, err)
		}
	}
	return nil
}

// SyncWorkflowTagMappings upserts workflow_tags rows and replaces workflows_tags_mapping
// for a workflow. JSONB tags on workflows.data remain the source of truth for runtime;
// junction tables support SQL analytics and seed alignment.
func (s *WorkflowStore) SyncWorkflowTagMappings(
	ctx context.Context,
	workflowID, tenantID, companyID string,
	tagNames []string,
) error {
	tagNames = wftypes.NormalizeTags(tagNames)

	// RunInTx joins an ambient RLS tx when present; a raw pool.Begin nested on
	// the RLS pool errors non-retryably.
	return postgres.RunInTx(ctx, s.pool, func(tx pgx.Tx) error {
		return s.syncTagMappingsTx(ctx, tx, workflowID, tenantID, companyID, tagNames)
	})
}
