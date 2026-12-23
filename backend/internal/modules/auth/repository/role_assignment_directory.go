package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
)

type RoleAssignmentDirectoryFilter struct {
	TenantID         string
	CompanyID        string
	VisibleCompanyID string
	Status           string
	Search           string
	RoleTypes        []string
	Pagination       pagination.Result
	AssignmentFields []string
	UserFields       []string
	RoleFields       []string
	CompanyFields    []string
}

type RoleAssignmentDirectory struct {
	pool db.Pool
}

func NewRoleAssignmentDirectory(pool db.Pool) *RoleAssignmentDirectory {
	return &RoleAssignmentDirectory{pool: pool}
}

// List groups effective duplicate grants before counting or picking a page.
func (r *RoleAssignmentDirectory) List(ctx context.Context, filter RoleAssignmentDirectoryFilter) (types.RoleAssignmentDirectoryResponse, error) {
	ctx = postgres.ReadQueryCtx(ctx, r.pool)
	result := types.RoleAssignmentDirectoryResponse{Size: filter.Pagination.Size}
	var contents []byte
	err := postgres.Querier(ctx, r.pool).QueryRow(ctx, roleAssignmentDirectoryQuery,
		filter.TenantID, filter.CompanyID, filter.Status, filter.Search,
		filter.Pagination.Size, filter.Pagination.Offset,
		filter.AssignmentFields, filter.UserFields, filter.RoleFields, filter.CompanyFields,
		filter.VisibleCompanyID, filter.RoleTypes,
	).Scan(&contents, &result.Total, &result.SourceRecords, &result.Active, &result.Pending, &result.Matched, &result.Page)
	if err != nil {
		return types.RoleAssignmentDirectoryResponse{}, fmt.Errorf("query role assignment directory: %w", err)
	}
	if err := json.Unmarshal(contents, &result.Items); err != nil {
		return types.RoleAssignmentDirectoryResponse{}, fmt.Errorf("decode role assignment directory: %w", err)
	}
	return result, nil
}

const roleAssignmentDirectoryQuery = `
WITH classified AS (
  SELECT ur.id, ur.created_at, ur.is_default,
    COALESCE(BTRIM(ur.auth_user_id), '') AS subject,
    COALESCE(BTRIM(ur.company_id), '') AS company,
    COALESCE(NULLIF(BTRIM(ur.role_id), ''), LOWER(BTRIM(ur.role_type)), '') AS role_key,
    COALESCE(NULLIF(LOWER(BTRIM(ur.status)), ''), 'active') AS status,
    ur.valid_from, ur.expires_at, ur.warehouse_ids,
    (` + effectiveUserRolePredicate + `) AS effective
  FROM user_roles ur
  WHERE ur.tenant_id = $1::uuid AND ur.deleted_at IS NULL AND ($2 = '' OR ur.company_id = $2)
), assignments AS (
  SELECT (array_agg(id ORDER BY is_default DESC NULLS LAST, id))[1] AS row_key,
    array_agg(id ORDER BY id) AS assignment_ids, count(*) AS record_count,
    MAX(created_at) AS newest, effective, status
  FROM classified
  GROUP BY CASE WHEN NOT effective THEN id END, subject, company, role_key,
    status, valid_from, expires_at, warehouse_ids, effective
), filtered AS (
  SELECT * FROM assignments
  WHERE $3 = 'all' OR ($3 = 'active' AND effective) OR ($3 = 'pending' AND status = 'pending')
    OR ($3 = 'inactive' AND NOT effective AND status <> 'pending')
), filtered_count AS (
  SELECT count(*) AS count FROM filtered
), candidates AS (
  SELECT * FROM filtered ORDER BY newest DESC, row_key DESC
  LIMIT CASE WHEN $4 = '' THEN $5::integer END
  OFFSET CASE WHEN $4 = '' THEN (
    SELECT LEAST($6::integer, GREATEST(count - 1, 0) / $5::integer * $5::integer) FROM filtered_count
  ) ELSE 0 END
), enriched AS (
  SELECT g.*, labels.*,
    CASE WHEN 'auth_user_id' = ANY($7::text[]) THEN NULLIF(BTRIM(a.auth_user_id), '') END AS subject,
    CASE WHEN 'role_type' = ANY($7::text[]) THEN NULLIF(LOWER(BTRIM(a.role_type)), '') END AS role_type,
    CASE WHEN 'role_id' = ANY($7::text[]) THEN NULLIF(BTRIM(a.role_id), '') END AS role_id,
    CASE WHEN 'company_id' = ANY($7::text[]) THEN COALESCE(NULLIF(BTRIM(a.company_id), ''), 'Tenant-wide') END AS company
  FROM candidates g
  JOIN user_roles a ON a.id = g.row_key
  LEFT JOIN users u ON 'auth_user_id' = ANY($7::text[]) AND cardinality($8::text[]) > 0
    AND u.id = a.auth_user_id AND u.tenant_id = $1::uuid AND u.deleted_at IS NULL
    AND ($2 = '' OR EXISTS (
      SELECT 1 FROM user_roles ur
      WHERE ur.auth_user_id = u.id AND ur.tenant_id = u.tenant_id
        AND (ur.company_id = $2 OR ur.company_id IS NULL OR ur.company_id = '')
        AND ` + effectiveUserRolePredicate + `
    ))
  LEFT JOIN roles r ON 'role_id' = ANY($7::text[]) AND 'name' = ANY($9::text[])
    AND r.id = a.role_id AND (r.tenant_id = $1::uuid OR r.tenant_id IS NULL) AND r.deleted_at IS NULL
    AND (r.company_id IS NULL OR r.company_id = '' OR r.company_id = a.company_id)
  LEFT JOIN companies c ON 'company_id' = ANY($7::text[]) AND 'name' = ANY($10::text[])
    AND c.id = a.company_id AND c.tenant_id = $1::uuid AND c.deleted_at IS NULL AND NOT c.archived
    AND ($11 = '' OR c.id = $11)
  CROSS JOIN LATERAL (
    SELECT
      CASE WHEN 'full_name' = ANY($8::text[]) THEN NULLIF(BTRIM(u.full_name), '') END AS display_name,
      CASE WHEN 'email' = ANY($8::text[]) THEN NULLIF(BTRIM(u.email), '') END AS email,
      NULLIF(BTRIM(r.name), '') AS role_name,
      NULLIF(BTRIM(c.name), '') AS company_name
  ) labels
), matching AS (
  SELECT * FROM enriched
  WHERE $4 = '' OR (role_name IS NULL AND role_type = ANY($12::text[]))
    OR strpos(lower(concat_ws(' ', COALESCE(display_name, email, subject), email, subject,
      COALESCE(role_name, INITCAP(REPLACE(role_type, '_', ' ')), role_id), role_type, role_id,
      COALESCE(company_name, company))), lower($4)) > 0
), totals AS (
  SELECT CASE WHEN $4 = '' THEN (SELECT count FROM filtered_count)
    ELSE (SELECT count(*) FROM matching) END AS matched
), bounds AS (
  SELECT matched, LEAST($6::integer, GREATEST(matched - 1, 0) / $5::integer * $5::integer) AS page_offset
  FROM totals
), page AS (
  SELECT * FROM matching ORDER BY newest DESC, row_key DESC
  LIMIT $5::integer
  OFFSET CASE WHEN $4 <> '' THEN (SELECT page_offset FROM bounds) ELSE 0 END
)
SELECT
  COALESCE((
    SELECT jsonb_agg(jsonb_build_object(
      'assignment', jsonb_strip_nulls(jsonb_build_object(
        'id', CASE WHEN 'id' = ANY($7::text[]) THEN a.id END,
        'auth_user_id', p.subject,
        'tenant_id', CASE WHEN 'tenant_id' = ANY($7::text[]) THEN a.tenant_id END,
        'company_id', CASE WHEN 'company_id' = ANY($7::text[]) THEN COALESCE(a.company_id, '') END,
        'role_id', p.role_id,
        'role_type', p.role_type,
        'status', CASE WHEN 'status' = ANY($7::text[]) THEN a.status END,
        'is_active', CASE WHEN 'is_active' = ANY($7::text[]) THEN a.is_active END,
        'approval_note', CASE WHEN 'approval_note' = ANY($7::text[]) THEN a.approval_note END,
        'valid_from', CASE WHEN 'valid_from' = ANY($7::text[]) THEN a.valid_from END,
        'expires_at', CASE WHEN 'expires_at' = ANY($7::text[]) THEN a.expires_at END,
        'warehouse_ids', CASE WHEN 'warehouse_ids' = ANY($7::text[]) AND cardinality(a.warehouse_ids) > 0 THEN to_jsonb(a.warehouse_ids) END
      )),
      'assignment_ids', CASE WHEN 'id' = ANY($7::text[]) THEN to_jsonb(p.assignment_ids) ELSE '[]'::jsonb END,
      'record_count', p.record_count,
      'effective', p.effective,
      'display_name', p.display_name,
      'email', p.email,
      'role_name', p.role_name,
      'company_name', p.company_name
    ) ORDER BY p.newest DESC, p.row_key DESC)
    FROM page p JOIN user_roles a ON a.id = p.row_key
  ), '[]'::jsonb),
  count(*),
  COALESCE(sum(record_count), 0),
  count(*) FILTER (WHERE effective),
  count(*) FILTER (WHERE status = 'pending'),
  (SELECT matched FROM bounds),
  (SELECT (page_offset / $5::integer + 1)::integer FROM bounds)
FROM assignments
`
