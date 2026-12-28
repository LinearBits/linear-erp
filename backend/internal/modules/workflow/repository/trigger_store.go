package repository

import (
	"context"
	"errors"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *TriggerStore) GetEndpointTrigger(ctx context.Context, workflowID string) (*TriggerRow, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	scope := tenant.FromContext(ctx)
	const q = `SELECT workflow_id, endpoint_id, active, created_at, updated_at FROM workflow_endpoint_triggers
		WHERE workflow_id = $1 AND tenant_id = $2 AND company_id = $3`
	var row TriggerRow
	err := s.querier(ctx).QueryRow(ctx, q, workflowID, scope.TenantID, scope.CompanyID).
		Scan(&row.WorkflowID, &row.EndpointID, &row.Active, &row.CreatedAt, &row.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound()
	}
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.trigger.getendpointtrigger_failed", "workflow.repository.TriggerStore.GetEndpointTrigger", "scan", err)
		return nil, err
	}
	row.ResourceID = row.EndpointID
	return &row, nil
}

func (s *TriggerStore) UpsertEndpointTrigger(ctx context.Context, workflowID, endpointID string, active bool) (*TriggerRow, error) {
	scope := tenant.FromContext(ctx)
	now := time.Now()
	// workflow_id is the only primary key on the trigger table, so ON
	// CONFLICT (workflow_id) alone would let a caller in company B retarget
	// company A's endpoint trigger by knowing the workflow id. The WHERE
	// guard on the conflict action makes the update a no-op (no RETURNING
	// row) unless the existing row already belongs to the caller's tenant
	// and company.
	const q = `INSERT INTO workflow_endpoint_triggers (workflow_id, tenant_id, company_id, endpoint_id, active, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (workflow_id) DO UPDATE SET endpoint_id = EXCLUDED.endpoint_id, active = EXCLUDED.active, updated_at = EXCLUDED.updated_at
		WHERE workflow_endpoint_triggers.tenant_id = EXCLUDED.tenant_id AND workflow_endpoint_triggers.company_id = EXCLUDED.company_id
		RETURNING workflow_id, endpoint_id, active, created_at, updated_at`
	var row TriggerRow
	err := s.querier(ctx).QueryRow(ctx, q, workflowID, scope.TenantID, scope.CompanyID, endpointID, active, now, now).
		Scan(&row.WorkflowID, &row.EndpointID, &row.Active, &row.CreatedAt, &row.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound()
	}
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.trigger.upsertendpointtrigger_failed", "workflow.repository.TriggerStore.UpsertEndpointTrigger", "scan", err)
		return nil, err
	}
	row.ResourceID = row.EndpointID
	return &row, nil
}

func (s *TriggerStore) DeleteEndpointTrigger(ctx context.Context, workflowID string) error {
	scope := tenant.FromContext(ctx)
	const q = `DELETE FROM workflow_endpoint_triggers WHERE workflow_id = $1 AND tenant_id = $2 AND company_id = $3`
	ct, err := s.querier(ctx).Exec(ctx, q, workflowID, scope.TenantID, scope.CompanyID)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.trigger.deleteendpointtrigger_failed", "workflow.repository.TriggerStore.DeleteEndpointTrigger", "exec", err)
		return err
	}
	if ct.RowsAffected() == 0 {
		return NotFound()
	}
	return nil
}
