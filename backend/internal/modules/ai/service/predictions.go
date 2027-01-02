package service

import (
	"context"
	"strings"

	aitypes "github.com/LinearBits/linear-erp/internal/modules/ai/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// PredictionReader exposes read-only access to erp.ml_predictions under RLS
// and per-task/per-entity RBAC enforcement.
type PredictionReader struct {
	pool  db.Pool
	authz plugincaps.AuthorizationPort
}

// NewPredictionReader constructs a PredictionReader backed by pool.
func NewPredictionReader(pool db.Pool) *PredictionReader {
	if pool == nil {
		return nil
	}
	return &PredictionReader{pool: pool}
}

// WithAuthz attaches the authorization port used to enforce per-task and
// per-entity RBAC checks on prediction reads.
func (r *PredictionReader) WithAuthz(authz plugincaps.AuthorizationPort) *PredictionReader {
	if r != nil {
		r.authz = authz
	}
	return r
}

func isTenantWidePredictionScope(scope tenant.Scope) bool {
	return scope.IsSuperAdmin() || tenant.IsPlatformAdminRole(scope.Role) || tenant.IsTenantAdminRole(scope.Role)
}

func (r *PredictionReader) authorizeTask(ctx context.Context, task string) error {
	if r.authz == nil {
		return apperr.Forbidden("predictions authorization is not configured")
	}
	res, ok := aitypes.PredictionTaskResource(task)
	if !ok {
		return apperr.Forbidden("unknown or disallowed prediction task")
	}
	return r.authz.CheckPermission(ctx, res, plugincaps.ActionView)
}

func (r *PredictionReader) authorizeEntity(ctx context.Context, entityType string) error {
	if r.authz == nil {
		return apperr.Forbidden("predictions authorization is not configured")
	}
	res, ok := aitypes.PredictionEntityResource(entityType)
	if !ok {
		return apperr.Forbidden("unknown or disallowed prediction entity type")
	}
	return r.authz.CheckPermission(ctx, res, plugincaps.ActionView)
}

func (r *PredictionReader) allowedTasks(ctx context.Context) ([]string, error) {
	if r.authz == nil {
		return nil, apperr.Forbidden("predictions authorization is not configured")
	}
	probe := plugincaps.WithSilentPermissionCheck(ctx)
	var allowed []string
	for _, task := range aitypes.KnownPredictionTasks() {
		res, ok := aitypes.PredictionTaskResource(task)
		if !ok {
			continue
		}
		if r.authz.CheckPermission(probe, res, plugincaps.ActionView) == nil {
			allowed = append(allowed, task)
		}
	}
	return allowed, nil
}

// CanViewAny reports whether the caller has company scope and permission to
// view at least one known ML prediction task.
func (r *PredictionReader) CanViewAny(ctx context.Context) bool {
	if r == nil {
		return false
	}
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.CompanyID) == "" {
		return false
	}
	tasks, err := r.allowedTasks(ctx)
	return err == nil && len(tasks) > 0
}

// List returns recent predictions filtered by optional task, entity_type, and entity_id.
func (r *PredictionReader) List(ctx context.Context, task, entityType, entityID string, limit int) ([]aitypes.PredictionRecord, error) {
	if r == nil || r.pool == nil {
		return []aitypes.PredictionRecord{}, nil
	}
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.CompanyID) == "" {
		return nil, apperr.Forbidden("predictions require a company scope")
	}
	task = strings.TrimSpace(task)
	entityType = strings.TrimSpace(entityType)
	entityID = strings.TrimSpace(entityID)

	var tasks []string
	if task != "" {
		if err := r.authorizeTask(ctx, task); err != nil {
			return nil, err
		}
		tasks = []string{strings.ToLower(task)}
	} else {
		var err error
		tasks, err = r.allowedTasks(ctx)
		if err != nil {
			return nil, err
		}
	}
	if entityType != "" {
		if err := r.authorizeEntity(ctx, entityType); err != nil {
			return nil, err
		}
	}
	if len(tasks) == 0 {
		return []aitypes.PredictionRecord{}, nil
	}

	if limit <= 0 || limit > 200 {
		limit = 50
	}
	tenantWide := isTenantWidePredictionScope(scope)
	rows, err := r.pool.Query(ctx, `
		SELECT id, task, COALESCE(entity_type, ''), COALESCE(entity_id, ''), value, score, payload, created_at
		FROM ml_predictions
		WHERE tenant_id = $1::uuid
		  AND (company_id = $2 OR ($6::boolean AND (company_id IS NULL OR company_id = '')))
		  AND lower(task) = ANY($3::text[])
		  AND ($4 = '' OR entity_type = $4)
		  AND ($5 = '' OR entity_id = $5)
		ORDER BY created_at DESC, id DESC
		LIMIT $7`,
		scope.TenantID, scope.CompanyID,
		tasks, entityType, entityID,
		tenantWide, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []aitypes.PredictionRecord{}
	for rows.Next() {
		var rec aitypes.PredictionRecord
		if err := rows.Scan(&rec.ID, &rec.Task, &rec.EntityType, &rec.EntityID, &rec.Value, &rec.Score, &rec.Payload, &rec.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// Summary groups predictions by task for dashboards, reports, and the AI assistant.
func (r *PredictionReader) Summary(ctx context.Context) ([]aitypes.PredictionTaskSummary, error) {
	if r == nil || r.pool == nil {
		return []aitypes.PredictionTaskSummary{}, nil
	}
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.CompanyID) == "" {
		return nil, apperr.Forbidden("prediction summary requires a company scope")
	}
	tasks, err := r.allowedTasks(ctx)
	if err != nil {
		return nil, err
	}
	if len(tasks) == 0 {
		return []aitypes.PredictionTaskSummary{}, nil
	}
	tenantWide := isTenantWidePredictionScope(scope)
	rows, err := r.pool.Query(ctx, `
		SELECT task,
		       count(*)::bigint AS row_count,
		       avg(score) AS avg_score,
		       max(score) AS max_score,
		       (array_agg(value ORDER BY created_at DESC, id DESC))[1] AS latest_value,
		       max(created_at) AS latest_at
		FROM ml_predictions
		WHERE tenant_id = $1::uuid
		  AND (company_id = $2 OR ($4::boolean AND (company_id IS NULL OR company_id = '')))
		  AND lower(task) = ANY($3::text[])
		GROUP BY task
		ORDER BY max(created_at) DESC, task ASC
		LIMIT 50`,
		scope.TenantID, scope.CompanyID, tasks, tenantWide,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []aitypes.PredictionTaskSummary{}
	for rows.Next() {
		var item aitypes.PredictionTaskSummary
		if err := rows.Scan(&item.Task, &item.RowCount, &item.AvgScore, &item.MaxScore, &item.LatestValue, &item.LatestAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
