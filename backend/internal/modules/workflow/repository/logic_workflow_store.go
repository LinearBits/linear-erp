package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/rulecache"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const logicWorkflowKind = "logic"

// logicGraphVersion is the SQL expression of a draft graph's version: a hash
// of the definition stored in workflows.data. The canvas view and the last
// editor are document state kept in the same column; they are left out, so
// only a change of the definition moves the version.
const logicGraphVersion = `md5((data - 'view' - 'updatedBy')::text)`

func (s *LogicStore) GetLogicWorkflow(ctx context.Context, logicKey string) (*wftypes.Workflow, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.pool)
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.CompanyID) == "" {
		return nil, NotFound()
	}
	const q = `SELECT id, COALESCE(name,''), COALESCE(description,''), trigger, COALESCE(runtime,''),
		enabled, data, COALESCE(logic_status,'draft'), created_at, updated_at,
		COALESCE(logic_key,'')
		FROM workflows
		WHERE tenant_id = $1 AND company_id = $2 AND logic_key = $3 AND kind = 'logic' AND deleted_at IS NULL
		ORDER BY created_at, id LIMIT 1`
	row := s.querier(ctx).QueryRow(ctx, q, scope.TenantID, scope.CompanyID, logicKey)
	w, err := scanLogicWorkflow(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound()
	}
	return w, err
}

// BulkGetLogicWorkflows fetches all logic workflows for the given keys in a
// single query, returning a map keyed by logic_key. Keys with no matching row
// are absent from the map. ListLogicCatalog reads the whole catalog with it.
func (s *LogicStore) BulkGetLogicWorkflows(ctx context.Context, logicKeys []string) (map[string]*wftypes.Workflow, error) {
	if len(logicKeys) == 0 {
		return map[string]*wftypes.Workflow{}, nil
	}
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.CompanyID) == "" {
		return map[string]*wftypes.Workflow{}, nil
	}
	const q = `SELECT id, COALESCE(name,''), COALESCE(description,''), trigger, COALESCE(runtime,''),
		enabled, data, COALESCE(logic_status,'draft'), created_at, updated_at,
		COALESCE(logic_key,'')
		FROM workflows
		WHERE tenant_id = $1 AND company_id = $2 AND logic_key = ANY($3::text[]) AND kind = 'logic' AND deleted_at IS NULL`
	rows, err := s.querier(ctx).Query(ctx, q, scope.TenantID, scope.CompanyID, logicKeys)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_workflow.bulk_get_logic_workflows_failed", "workflow.repository.LogicStore.BulkGetLogicWorkflows", "query", err)
		return nil, fmt.Errorf("bulk get logic workflows: %w", err)
	}
	defer rows.Close()
	out := make(map[string]*wftypes.Workflow, len(logicKeys))
	for rows.Next() {
		w, err := scanLogicWorkflow(rows)
		if err != nil {
			logWorkflowRepoInfra(ctx, "workflow.repo.logic_workflow.bulkgetlogicworkflows_failed", "workflow.repository.LogicStore.BulkGetLogicWorkflows", "scan", err)
			return nil, err
		}
		if w.LogicKey != "" {
			out[w.LogicKey] = w
		}
	}
	if err := rows.Err(); err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_workflow.bulkgetlogicworkflows.rows_err", "workflow.repository.LogicStore.BulkGetLogicWorkflows", "rows_err", err)
		return out, err
	}
	return out, nil
}

// scanLogicWorkflow scans a logic workflow row; extra receives any columns
// selected after logic_key.
func scanLogicWorkflow(row rowScanner, extra ...any) (*wftypes.Workflow, error) {
	var w wftypes.Workflow
	var data []byte
	var logicStatus, logicKey string
	dest := append([]any{
		&w.ID, &w.Name, &w.Description, &w.Trigger, &w.Runtime,
		&w.Enabled, &data, &logicStatus, &w.CreatedAt, &w.UpdatedAt,
		&logicKey,
	}, extra...)
	if err := row.Scan(dest...); err != nil {
		return nil, err
	}
	w.Kind = logicWorkflowKind
	w.LogicStatus = logicStatus
	w.LogicKey = logicKey
	if len(data) > 0 {
		var g wftypes.WorkflowGraph
		if err := json.Unmarshal(data, &g); err != nil {
			logWorkflowRepoInfra(context.Background(), "workflow.repo.logic_workflow.unmarshal_logic_graph_failed", "workflow.repository.LogicStore.scanLogicWorkflow", "marshal", err)
			return nil, fmt.Errorf("unmarshal logic graph: %w", err)
		}
		w.ApplyGraph(g)
	}
	return &w, nil
}

// Errors of draft graph writes.
var (
	// ErrLogicGraphConflict reports a graph save based on a version that is no
	// longer the stored one.
	ErrLogicGraphConflict = apperr.Conflict("logic graph was changed by another session")
	// ErrLogicCompanyRequired reports a draft write outside a company: such a
	// row could never be read back.
	ErrLogicCompanyRequired = apperr.BadRequest("a company is required to edit logic rules")
)

// LogicGraphVersion returns the version of the company's draft graph for
// logicKey, or "" when the company has none. The version changes whenever the
// stored definition does and with nothing else: a write that only moves the
// canvas view or the last editor keeps it.
func (s *LogicStore) LogicGraphVersion(ctx context.Context, logicKey string) (string, error) {
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.CompanyID) == "" {
		return "", nil
	}
	const q = `SELECT ` + logicGraphVersion + ` FROM workflows
		WHERE tenant_id = $1 AND company_id = $2 AND logic_key = $3 AND kind = 'logic' AND deleted_at IS NULL
		ORDER BY created_at, id LIMIT 1`
	var version string
	err := s.querier(ctx).QueryRow(ctx, q, scope.TenantID, scope.CompanyID, logicKey).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_workflow.graph_version_failed", "workflow.repository.LogicStore.LogicGraphVersion", "query", err)
		return "", fmt.Errorf("read logic graph version: %w", err)
	}
	return version, nil
}

// UpsertLogicWorkflow writes the company's draft graph for logicKey whatever
// version is stored.
func (s *LogicStore) UpsertLogicWorkflow(ctx context.Context, logicKey string, graph wftypes.WorkflowGraph, name string) (*wftypes.Workflow, error) {
	// What this writes changes what a rule runs: an evaluation later in the
	// same operation must read it again.
	defer rulecache.Forget(ctx)
	w, _, err := s.SaveLogicGraph(ctx, logicKey, graph, name, nil)
	return w, err
}

// SaveLogicGraph writes the company's draft graph for logicKey and returns it
// with its new version. When baseVersion is set the write only happens if it
// is the stored version ("" meaning no stored graph); otherwise
// ErrLogicGraphConflict is returned.
//
// The row is a document: beside the definition it holds the canvas view and
// the last editor. A save keeps the stored view unless graph carries one, and
// records the caller as the last editor whatever graph says.
//
// workflows has no unique key on (tenant, company, logic_key), so the
// read-then-write runs on the primary under the rule's resource lock: two
// first saves of one rule cannot both insert.
func (s *LogicStore) SaveLogicGraph(
	ctx context.Context,
	logicKey string,
	graph wftypes.WorkflowGraph,
	name string,
	baseVersion *string,
) (*wftypes.Workflow, string, error) {
	// What this writes changes what a rule runs: an evaluation later in the
	// same operation must read it again.
	defer rulecache.Forget(ctx)
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.CompanyID) == "" {
		return nil, "", ErrLogicCompanyRequired
	}
	var (
		saved   *wftypes.Workflow
		version string
	)
	err := postgres.RunInTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := coderevision.AcquireResourceLock(ctx, tx, scope.TenantID, scope.CompanyID, coderevision.ResourceLogic, logicKey); err != nil {
			return err
		}
		existing, current, err := currentLogicWorkflow(ctx, tx, scope, logicKey)
		if err != nil {
			return err
		}
		if baseVersion != nil && *baseVersion != current {
			return ErrLogicGraphConflict.WithDetails(map[string]any{"currentVersion": current})
		}
		now := time.Now()
		if existing == nil {
			saved = &wftypes.Workflow{
				ID:          uuid.New().String(),
				Name:        name,
				Trigger:     "logic",
				Runtime:     "logic",
				Enabled:     true,
				TenantID:    scope.TenantID,
				CompanyID:   scope.CompanyID,
				LogicKey:    logicKey,
				Kind:        logicWorkflowKind,
				LogicStatus: "draft",
				CreatedBy:   scope.UserID,
				CreatedAt:   now,
				UpdatedAt:   now,
			}
			saved.ApplyGraph(graph)
			saved.UpdatedBy = scope.UserID
			version, err = insertLogicWorkflow(ctx, tx, saved)
			return err
		}
		existing.ApplyGraph(graph)
		existing.UpdatedBy = scope.UserID
		existing.UpdatedAt = now
		existing.LogicStatus = "draft"
		saved = existing
		version, err = updateLogicWorkflowGraph(ctx, tx, scope, existing)
		return err
	})
	if err != nil {
		if !apperr.IsClientStatus(err) {
			logWorkflowRepoInfra(ctx, "workflow.repo.logic_workflow.save_logic_graph_failed", "workflow.repository.LogicStore.SaveLogicGraph", "exec", err)
		}
		return nil, "", err
	}
	return saved, version, nil
}

// currentLogicWorkflow reads the draft row and its graph version on tx; a
// missing row is (nil, "", nil).
func currentLogicWorkflow(ctx context.Context, tx pgx.Tx, scope tenant.Scope, logicKey string) (*wftypes.Workflow, string, error) {
	const q = `SELECT id, COALESCE(name,''), COALESCE(description,''), trigger, COALESCE(runtime,''),
		enabled, data, COALESCE(logic_status,'draft'), created_at, updated_at,
		COALESCE(logic_key,''), ` + logicGraphVersion + `
		FROM workflows
		WHERE tenant_id = $1 AND company_id = $2 AND logic_key = $3 AND kind = 'logic' AND deleted_at IS NULL
		ORDER BY created_at, id LIMIT 1`
	var version string
	w, err := scanLogicWorkflow(tx.QueryRow(ctx, q, scope.TenantID, scope.CompanyID, logicKey), &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	return w, version, nil
}

func insertLogicWorkflow(ctx context.Context, tx pgx.Tx, w *wftypes.Workflow) (string, error) {
	if w.CreatedBy == "" {
		return "", errors.New("create logic workflow: owner (created_by) is required")
	}
	document, err := json.Marshal(w.Document())
	if err != nil {
		return "", fmt.Errorf("marshal logic graph: %w", err)
	}
	const q = `INSERT INTO workflows
		(id, tenant_id, company_id, name, description, trigger, runtime, enabled, data,
		 kind, logic_key, logic_status, created_by, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		RETURNING ` + logicGraphVersion
	var version string
	err = tx.QueryRow(ctx, q,
		w.ID, w.TenantID, w.CompanyID, w.Name, nullable(w.Description), w.Trigger,
		nullable(w.Runtime), w.Enabled, document, w.Kind, w.LogicKey, w.LogicStatus,
		w.CreatedBy, w.CreatedAt, w.UpdatedAt,
	).Scan(&version)
	return version, err
}

// updateLogicWorkflowGraph stores an edited draft graph in the document of its
// row. The row is a draft again until the next publish.
func updateLogicWorkflowGraph(ctx context.Context, tx pgx.Tx, scope tenant.Scope, w *wftypes.Workflow) (string, error) {
	document, err := json.Marshal(w.Document())
	if err != nil {
		return "", fmt.Errorf("marshal logic graph: %w", err)
	}
	const q = `UPDATE workflows SET data = $1, logic_status = 'draft', updated_at = $2
		WHERE id = $3 AND tenant_id = $4 AND company_id = $5 AND kind = 'logic' AND deleted_at IS NULL
		RETURNING ` + logicGraphVersion
	var version string
	err = tx.QueryRow(ctx, q, document, w.UpdatedAt, w.ID, scope.TenantID, scope.CompanyID).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", NotFound()
	}
	return version, err
}

func (s *LogicStore) SetLogicWorkflowStatus(ctx context.Context, logicKey, status string) error {
	// What this writes changes what a rule runs: an evaluation later in the
	// same operation must read it again.
	defer rulecache.Forget(ctx)
	scope := tenant.FromContext(ctx)
	const q = `UPDATE workflows SET logic_status = $1, updated_at = $2
		WHERE tenant_id = $3 AND company_id = $4 AND logic_key = $5 AND kind = 'logic' AND deleted_at IS NULL`
	tag, err := s.querier(ctx).Exec(ctx, q, status, time.Now(), scope.TenantID, scope.CompanyID, logicKey)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_workflow.setlogicworkflowstatus_failed", "workflow.repository.LogicStore.SetLogicWorkflowStatus", "exec", err)
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFound()
	}
	return nil
}

func (s *LogicStore) DeleteLogicWorkflow(ctx context.Context, logicKey string) error {
	// What this writes changes what a rule runs: an evaluation later in the
	// same operation must read it again.
	defer rulecache.Forget(ctx)
	scope := tenant.FromContext(ctx)
	const q = `UPDATE workflows SET deleted_at = NOW(), updated_at = $1
		WHERE tenant_id = $2 AND company_id = $3 AND logic_key = $4 AND kind = 'logic' AND deleted_at IS NULL`
	tag, err := s.querier(ctx).Exec(ctx, q, time.Now(), scope.TenantID, scope.CompanyID, logicKey)
	if err != nil {
		logWorkflowRepoInfra(ctx, "workflow.repo.logic_workflow.deletelogicworkflow_failed", "workflow.repository.LogicStore.DeleteLogicWorkflow", "exec", err)
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFound()
	}
	return nil
}
