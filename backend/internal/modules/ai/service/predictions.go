package service

import (
	"context"
	"strings"

	aitypes "github.com/LinearBits/linear-erp/internal/modules/ai/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// PredictionReader exposes read-only access to erp.ml_predictions under RLS.
type PredictionReader struct {
	pool db.Pool
}

// NewPredictionReader constructs a PredictionReader backed by pool.
func NewPredictionReader(pool db.Pool) *PredictionReader {
	if pool == nil {
		return nil
	}
	return &PredictionReader{pool: pool}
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
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, task, COALESCE(entity_type, ''), COALESCE(entity_id, ''), value, score, payload, created_at
		FROM ml_predictions
		WHERE tenant_id = $1::uuid
		  AND (company_id IS NULL OR company_id = '' OR company_id = $2)
		  AND ($3 = '' OR task = $3)
		  AND ($4 = '' OR entity_type = $4)
		  AND ($5 = '' OR entity_id = $5)
		ORDER BY created_at DESC, id DESC
		LIMIT $6`,
		scope.TenantID, scope.CompanyID,
		strings.TrimSpace(task), strings.TrimSpace(entityType), strings.TrimSpace(entityID),
		limit,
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
	rows, err := r.pool.Query(ctx, `
		SELECT task,
		       count(*)::bigint AS row_count,
		       avg(score) AS avg_score,
		       max(score) AS max_score,
		       (array_agg(value ORDER BY created_at DESC, id DESC))[1] AS latest_value,
		       max(created_at) AS latest_at
		FROM ml_predictions
		WHERE tenant_id = $1::uuid
		  AND (company_id IS NULL OR company_id = '' OR company_id = $2)
		GROUP BY task
		ORDER BY max(created_at) DESC, task ASC
		LIMIT 50`,
		scope.TenantID, scope.CompanyID,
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
