package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ---- parked runs ------------------------------------------------------------

// InsertRunWait records what a run that just parked waits for. It joins the
// caller's transaction, the one that stores the run as waiting.
func (s *WorkflowStore) InsertRunWait(ctx context.Context, w *wftypes.RunWait) error {
	const q = `INSERT INTO workflow_run_waits (execution_id, tenant_id, company_id, node_id, approval_id, resume_at, sealed_outputs)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`
	if _, err := s.querier(ctx).Exec(ctx, q,
		w.ExecutionID, w.TenantID, w.CompanyID, w.NodeID, nullable(w.ApprovalID), w.ResumeAt, nullable(w.SealedOutputs),
	); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.run_wait.insert_failed", "workflow.repository.WorkflowStore.InsertRunWait", "exec", err)
		return fmt.Errorf("record run wait: %w", err)
	}
	return nil
}

// DecideRunWait makes the run executionID, waiting for an approval request,
// due with result as its waiting step's outputs. found is false when the run
// waits for no request any more (it was cancelled, or already decided). It
// joins the caller's transaction, the one that records the decision.
func (s *WorkflowStore) DecideRunWait(ctx context.Context, executionID string, result map[string]any) (found bool, err error) {
	encoded, err := json.Marshal(result)
	if err != nil {
		return false, fmt.Errorf("encode run wait result: %w", err)
	}
	scope := tenant.FromContext(ctx)
	const q = `UPDATE workflow_run_waits SET result = $1, resume_at = NOW()
		WHERE execution_id = $2 AND tenant_id = $3 AND company_id = $4
		  AND approval_id IS NOT NULL AND result IS NULL`
	ct, err := s.querier(ctx).Exec(ctx, q, encoded, executionID, scope.TenantID, scope.CompanyID)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.run_wait.decide_failed", "workflow.repository.WorkflowStore.DecideRunWait", "exec", err)
		return false, fmt.Errorf("decide run wait: %w", err)
	}
	return ct.RowsAffected() > 0, nil
}

// resumedAtInputKey is the input_params key under which ClaimDueRunWaits
// stamps when a parked run went back to executing. started_at keeps the run's
// first start, so the stale-run reaper (FailStaleExecutions) measures a
// resumed run's overrun from this instead: the resumed part has a run timeout
// of its own, and a run that waited longer than that is not dead.
const resumedAtInputKey = "_resumed_at"

// ClaimDueRunWaits takes up to limit parked runs whose wait is over, across
// tenants: the due ones (a timer that elapsed, a request that was decided),
// and the ones waiting for an approval request since before abandonBefore
// that nobody decided, returned with a nil Result. Each wait row is removed
// and its run moved from waiting back to executing in one statement, so of
// two sweepers only one resumes a run. A row whose run is no longer waiting
// (cancelled meanwhile) is removed and not returned.
func (s *WorkflowStore) ClaimDueRunWaits(ctx context.Context, limit int, abandonBefore time.Time) ([]wftypes.RunWait, error) {
	const q = `WITH due AS (
			SELECT execution_id FROM workflow_run_waits
			WHERE (resume_at IS NOT NULL AND resume_at <= NOW())
			   OR (approval_id IS NOT NULL AND result IS NULL AND created_at <= $4)
			ORDER BY COALESCE(resume_at, created_at)
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		), claimed AS (
			DELETE FROM workflow_run_waits w USING due
			WHERE w.execution_id = due.execution_id
			RETURNING w.execution_id, w.tenant_id::text AS tenant_id, w.company_id, w.node_id,
			          COALESCE(w.approval_id, '') AS approval_id, w.result, w.created_at,
			          COALESCE(w.sealed_outputs, '') AS sealed_outputs
		), resumed AS (
			UPDATE workflow_executions e
			SET status = $2, ended_at = NULL, updated_at = NOW(),
			    input_params = jsonb_set(COALESCE(e.input_params, '{}'::jsonb), '{` + resumedAtInputKey + `}', to_jsonb(NOW()))
			FROM claimed c
			WHERE e.id = c.execution_id AND e.status = $3 AND e.deleted_at IS NULL
			RETURNING e.id
		)
		SELECT c.execution_id, c.tenant_id, c.company_id, c.node_id, c.approval_id, c.result, c.created_at, c.sealed_outputs
		FROM claimed c JOIN resumed r ON r.id = c.execution_id`
	var out []wftypes.RunWait
	err := postgres.RunInTx(ctx, s.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, q, limit, wftypes.StatusExecuting, wftypes.StatusWaiting, abandonBefore)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var w wftypes.RunWait
			var result []byte
			if err := rows.Scan(&w.ExecutionID, &w.TenantID, &w.CompanyID, &w.NodeID, &w.ApprovalID, &result, &w.ParkedAt, &w.SealedOutputs); err != nil {
				return err
			}
			if len(result) > 0 {
				if err := json.Unmarshal(result, &w.Result); err != nil {
					return fmt.Errorf("decode run wait result of %s: %w", w.ExecutionID, err)
				}
			}
			out = append(out, w)
		}
		return rows.Err()
	})
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.run_wait.claim_failed", "workflow.repository.WorkflowStore.ClaimDueRunWaits", "query", err)
		return nil, fmt.Errorf("claim due run waits: %w", err)
	}
	return out, nil
}

// CancelWaitingExecution cancels a parked run and drops what it waited for.
// It returns the approval request the run waited for ("" for a timer), and
// cancelled false when the run was not waiting.
func (s *WorkflowStore) CancelWaitingExecution(ctx context.Context, execID string) (approvalID string, cancelled bool, err error) {
	scope := tenant.FromContext(ctx)
	err = postgres.RunInTx(ctx, s.pool, func(tx pgx.Tx) error {
		// The wait row first, then the run: the order the sweeper's claim
		// takes them in (ClaimDueRunWaits). Taking the run first would let a
		// cancellation and a claim of the same run each hold what the other
		// needs, and the database would abort one of them as a deadlock. A
		// claim that got there first has removed the row and moved the run on;
		// the run is then no longer waiting and nothing is cancelled here.
		const dropQ = `DELETE FROM workflow_run_waits
			WHERE execution_id = $1 AND tenant_id = $2 AND company_id = $3
			RETURNING COALESCE(approval_id, '')`
		err := tx.QueryRow(ctx, dropQ, execID, scope.TenantID, scope.CompanyID).Scan(&approvalID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		const cancelQ = `UPDATE workflow_executions
			SET status = $1, ended_at = $2, updated_at = NOW()
			WHERE id = $3 AND tenant_id = $4 AND company_id = $5 AND deleted_at IS NULL AND status = $6`
		ct, err := tx.Exec(ctx, cancelQ, wftypes.StatusCancelled, time.Now(), execID, scope.TenantID, scope.CompanyID, wftypes.StatusWaiting)
		if err != nil {
			return err
		}
		cancelled = ct.RowsAffected() > 0
		if !cancelled {
			approvalID = ""
		}
		return nil
	})
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.run_wait.cancel_failed", "workflow.repository.WorkflowStore.CancelWaitingExecution", "exec", err)
		return "", false, fmt.Errorf("cancel waiting execution: %w", err)
	}
	return approvalID, cancelled, nil
}
