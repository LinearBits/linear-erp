package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

type UserAccessSummaryFilter struct {
	TenantID         string
	CompanyID        string
	AllCompanies     bool
	UserIDs          []string
	AssignmentFields []string
	RoleFields       []string
}

type UserAccessSummary struct {
	pool db.Pool
}

func NewUserAccessSummary(pool db.Pool) *UserAccessSummary {
	return &UserAccessSummary{pool: pool}
}

func (r *UserAccessSummary) List(ctx context.Context, filter UserAccessSummaryFilter) ([]types.UserAccessSummary, error) {
	ctx = postgres.ReadQueryCtx(ctx, r.pool)
	var payload []byte
	err := postgres.Querier(ctx, r.pool).QueryRow(ctx, userAccessSummaryQuery,
		filter.TenantID, filter.CompanyID, filter.AllCompanies, filter.UserIDs,
		filter.AssignmentFields, filter.RoleFields,
	).Scan(&payload)
	if err != nil {
		return nil, fmt.Errorf("query user access summaries: %w", err)
	}
	var items []types.UserAccessSummary
	if err := json.Unmarshal(payload, &items); err != nil {
		return nil, fmt.Errorf("decode user access summaries: %w", err)
	}
	return items, nil
}

const userAccessSummaryQuery = `
WITH effective AS (
  SELECT ur.member_id::text AS user_id, NULLIF(BTRIM(ur.company_id), '') AS company_id,
    CASE WHEN 'role_type' = ANY($5::text[]) THEN NULLIF(LOWER(BTRIM(ur.role_type)), '') END AS role_type,
    COALESCE(NULLIF(BTRIM(r.name), ''),
      CASE WHEN 'role_name' = ANY($5::text[]) THEN NULLIF(BTRIM(ur.role_name), '') END) AS role_name,
    CASE WHEN 'warehouse_ids' = ANY($5::text[]) THEN NULLIF(cardinality(ur.warehouse_ids), 0) END AS branches
  FROM user_roles ur
  JOIN workspace_members u ON u.id = ur.member_id AND u.tenant_id = ur.tenant_id AND u.deleted_at IS NULL
  LEFT JOIN roles r ON 'role_id' = ANY($5::text[]) AND 'name' = ANY($6::text[])
    AND r.id = ur.role_id AND r.deleted_at IS NULL AND NOT r.archived
    AND (r.tenant_id = ur.tenant_id OR (r.tenant_id IS NULL AND r.is_system_role))
    AND (r.company_id IS NULL OR r.company_id = '' OR r.company_id = ur.company_id)
  WHERE ur.tenant_id = $1::uuid AND ur.member_id::text = ANY($4::text[])
    AND ($3::boolean OR ur.company_id = $2 OR ur.company_id IS NULL OR ur.company_id = '')
    AND ` + effectiveUserRolePredicate + `
), summaries AS (
  SELECT user_id,
    COALESCE(jsonb_agg(DISTINCT jsonb_strip_nulls(jsonb_build_object('type', role_type, 'name', role_name, 'branches', branches)))
      FILTER (WHERE (role_type IS NOT NULL OR role_name IS NOT NULL)
        AND ($2 = '' OR company_id = $2 OR company_id IS NULL)), '[]'::jsonb) AS roles,
    CASE WHEN 'company_id' = ANY($5::text[]) THEN count(DISTINCT company_id) END AS company_count,
    CASE WHEN 'company_id' = ANY($5::text[]) THEN bool_or(company_id IS NULL) END AS tenant_wide
  FROM effective
  GROUP BY user_id
)
SELECT COALESCE(jsonb_agg(jsonb_strip_nulls(to_jsonb(summaries)) ORDER BY user_id), '[]'::jsonb)
FROM summaries
`
