package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type SessionDirectoryFilter struct {
	TenantID        string
	CompanyID       string
	ActiveSince     time.Time
	Status          string
	Search          string
	Pagination      pagination.Result
	SessionFields   []string
	EmployeeFields  []string
	UserFields      []string
	EmployeeID      string
	EmployeeCreator string
}

// EmployeeIdentitySource resolves HR's employee identities (hr.accounts) for
// one call.
type EmployeeIdentitySource func(ctx context.Context) (plugincaps.HRAccountsPort, error)

type SessionDirectory struct {
	pool      db.Pool
	employees EmployeeIdentitySource
}

// NewSessionDirectory lists sessions from pool; employees names the sessions
// of employee records (nil, or HR unavailable: sessions are named by their
// account only).
func NewSessionDirectory(pool db.Pool, employees EmployeeIdentitySource) *SessionDirectory {
	return &SessionDirectory{pool: pool, employees: employees}
}

// List returns scoped counts and one page from the same database snapshot.
// With no search term, identity lookups only run for the page being returned.
// The employee names come from HR beforehand, for the employees the company's
// sessions can belong to.
func (r *SessionDirectory) List(ctx context.Context, filter SessionDirectoryFilter) (types.SessionDirectoryResponse, error) {
	ctx = postgres.ReadQueryCtx(ctx, r.pool)
	result := types.SessionDirectoryResponse{Page: filter.Pagination.Page, Size: filter.Pagination.Size}
	employees, err := r.employeeIdentities(ctx, filter)
	if err != nil {
		return types.SessionDirectoryResponse{}, err
	}
	var raw []byte
	err = postgres.Querier(ctx, r.pool).QueryRow(ctx,
		sessionDirectoryQuery,
		filter.TenantID, filter.CompanyID, filter.ActiveSince, filter.Status, filter.Search,
		filter.Pagination.Size, filter.Pagination.Offset, filter.SessionFields, filter.EmployeeFields, filter.UserFields,
		employees,
	).Scan(&raw, &result.Total, &result.Active, &result.Matched, &result.Page)
	if err != nil {
		return types.SessionDirectoryResponse{}, fmt.Errorf("query session directory: %w", err)
	}
	if err := json.Unmarshal(raw, &result.Items); err != nil {
		return types.SessionDirectoryResponse{}, fmt.Errorf("decode session directory: %w", err)
	}
	return result, nil
}

// sessionOwnerIDsQuery lists every id a session of the company may be owned
// by (its employee id or its account id), whatever fields the caller may read:
// the directory query decides which of them it matches on.
const sessionOwnerIDsQuery = `
SELECT COALESCE(array_agg(DISTINCT owner.id), '{}')
FROM user_sessions s
CROSS JOIN LATERAL (VALUES (NULLIF(s.user_id, '')), (NULLIF(s.raw_payload->>'auth_user_id', ''))) AS owner(id)
WHERE s.tenant_id = $1::uuid AND s.company_id = $2 AND s.deleted_at IS NULL AND owner.id IS NOT NULL
`

// employeeIdentities returns, as the JSON array the directory query reads,
// the employees in the caller's scope that the company's sessions may belong
// to: none when the caller may read no employee field or HR is unavailable.
func (r *SessionDirectory) employeeIdentities(ctx context.Context, filter SessionDirectoryFilter) ([]byte, error) {
	empty := []byte("[]")
	if len(filter.EmployeeFields) == 0 || r.employees == nil {
		return empty, nil
	}
	hr, err := r.employees(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return empty, nil
	}
	if err != nil {
		return nil, fmt.Errorf("resolve employee identities: %w", err)
	}
	var ownerIDs []string
	if err := postgres.Querier(ctx, r.pool).QueryRow(ctx, sessionOwnerIDsQuery, filter.TenantID, filter.CompanyID).Scan(&ownerIDs); err != nil {
		return nil, fmt.Errorf("query session owners: %w", err)
	}
	if len(ownerIDs) == 0 {
		return empty, nil
	}
	identities, err := hr.EmployeeIdentities(ctx, plugincaps.EmployeeIdentityQuery{
		TenantID: filter.TenantID, CompanyID: filter.CompanyID, OwnerIDs: ownerIDs,
		EmployeeID: filter.EmployeeID, CreatedBy: filter.EmployeeCreator,
	})
	if err != nil {
		return nil, fmt.Errorf("query session employees: %w", err)
	}
	if len(identities) == 0 {
		return empty, nil
	}
	return json.Marshal(identities)
}

const sessionDirectoryQuery = `
WITH visible AS (
  SELECT
    s.id AS row_key,
    CASE WHEN 'id' = ANY($8::text[]) THEN s.id END AS id,
    CASE WHEN 'user_id' = ANY($8::text[]) THEN NULLIF(s.user_id, '') END AS employee_id,
    CASE WHEN 'raw_payload' = ANY($8::text[]) AND 'auth_user_id' = ANY($8::text[])
      THEN NULLIF(s.raw_payload->>'auth_user_id', '') END AS auth_user_id,
    COALESCE(
      CASE WHEN 'last_activity' = ANY($8::text[]) THEN s.last_activity END,
      CASE WHEN 'started_at' = ANY($8::text[]) THEN s.started_at END
    ) AS last_activity,
    CASE WHEN 'is_active' = ANY($8::text[]) THEN s.is_active END AS is_active,
    CASE WHEN 'status' = ANY($8::text[]) THEN s.status END AS status,
    CASE WHEN 'ip_address' = ANY($8::text[]) THEN s.ip_address END AS ip_address,
    CASE WHEN 'device_type' = ANY($8::text[]) THEN s.device_type END AS device_type,
    CASE WHEN 'browser' = ANY($8::text[]) THEN s.browser END AS browser,
    CASE WHEN 'os' = ANY($8::text[]) THEN s.os END AS os,
    CASE WHEN 'user_agent' = ANY($8::text[]) THEN s.user_agent END AS user_agent
  FROM user_sessions s
  WHERE s.tenant_id = $1::uuid AND s.company_id = $2 AND s.deleted_at IS NULL
), classified AS (
  SELECT visible.*, COALESCE(employee_id, auth_user_id) AS owner_id,
    COALESCE(is_active, true) AND lower(COALESCE(status, 'active')) = 'active'
      AND (last_activity IS NULL OR last_activity > $3::timestamptz) AS active
  FROM visible
), filtered AS (
  SELECT * FROM classified
  WHERE $4 = 'all' OR active = ($4 = 'active')
), filter_count AS (
  SELECT count(*) AS matched FROM filtered
), lookup_rows AS (
  SELECT * FROM filtered
  ORDER BY active DESC, last_activity DESC NULLS LAST, row_key DESC
  LIMIT CASE WHEN $5 = '' THEN $6::integer END
  OFFSET CASE WHEN $5 = '' THEN (
    SELECT LEAST($7::integer, GREATEST(matched - 1, 0) / $6::integer * $6::integer)
    FROM filter_count
  ) ELSE 0 END
), enriched AS (
  SELECT s.*,
    CASE WHEN account.id IS NOT NULL THEN COALESCE(account.full_name, account.email)
      ELSE COALESCE(employee.full_name, employee.email) END AS owner_name,
    CASE WHEN account.id IS NOT NULL THEN account.email ELSE employee.email END AS owner_email
  FROM lookup_rows s
  LEFT JOIN LATERAL (
    SELECT
      CASE WHEN 'full_name' = ANY($9::text[]) THEN NULLIF(BTRIM(e.full_name), '') END AS full_name,
      CASE WHEN 'email' = ANY($9::text[]) THEN NULLIF(BTRIM(e.email), '') END AS email
    FROM jsonb_to_recordset($11::jsonb) AS e(id text, user_id text, full_name text, email text)
    WHERE cardinality($9::text[]) > 0
      AND (e.id = s.owner_id OR e.user_id = s.owner_id)
    ORDER BY (e.id = s.owner_id) DESC, e.id
    LIMIT 1
  ) employee ON true
  LEFT JOIN workspace_members u ON cardinality($10::text[]) > 0
    AND u.id::text = s.owner_id AND u.tenant_id = $1::uuid AND u.deleted_at IS NULL
    AND EXISTS (
      SELECT 1 FROM user_roles ur
      WHERE ur.member_id = u.id AND ur.tenant_id = u.tenant_id
        AND (ur.company_id = $2 OR ur.company_id IS NULL OR ur.company_id = '')
        AND ` + effectiveUserRolePredicate + `
    )
  CROSS JOIN LATERAL (
    SELECT u.id,
      CASE WHEN 'full_name' = ANY($10::text[]) THEN NULLIF(BTRIM(u.full_name), '') END AS full_name,
      CASE WHEN 'email' = ANY($10::text[]) THEN NULLIF(BTRIM(u.email), '') END AS email
  ) account
), matching AS (
  SELECT * FROM enriched
  WHERE $5 = '' OR EXISTS (
    SELECT 1
    FROM unnest(ARRAY[
      owner_id, owner_name, owner_email, ip_address, device_type, browser, os, user_agent,
      concat_ws(' · ', NULLIF(BTRIM(device_type), ''), NULLIF(BTRIM(browser), ''), NULLIF(BTRIM(os), '')),
      CASE WHEN user_agent ~* 'ipad|tablet' THEN 'Tablet'
           WHEN user_agent ~* 'mobi|android' THEN 'Mobile'
           WHEN NULLIF(BTRIM(user_agent), '') IS NOT NULL THEN 'Desktop' END,
      CASE WHEN user_agent ~* 'edg/' THEN 'Edge' END,
      CASE WHEN user_agent ~* 'iphone|ipad|ipod' THEN 'iOS' END,
      CASE WHEN user_agent ~* 'mac os x' THEN 'macOS' END
    ]) AS searchable(value)
    WHERE strpos(lower(searchable.value), lower($5)) > 0
  )
), match_count AS (
  SELECT CASE WHEN $5 = '' THEN (SELECT matched FROM filter_count)
    ELSE (SELECT count(*) FROM matching) END AS matched
), bounds AS (
  SELECT matched, LEAST($7::integer, GREATEST(matched - 1, 0) / $6::integer * $6::integer) AS page_offset
  FROM match_count
), page AS (
  SELECT * FROM matching
  ORDER BY active DESC, last_activity DESC NULLS LAST, row_key DESC
  LIMIT $6::integer
  OFFSET CASE WHEN $5 <> '' THEN (SELECT page_offset FROM bounds) ELSE 0 END
)
SELECT
  COALESCE((SELECT jsonb_agg(
    to_jsonb(page) - 'row_key' - 'auth_user_id' - 'employee_id' - 'is_active' - 'status'
    ORDER BY active DESC, last_activity DESC NULLS LAST, row_key DESC
  ) FROM page), '[]'::jsonb),
  count(*),
  count(*) FILTER (WHERE active),
  (SELECT matched FROM bounds),
  (SELECT (page_offset / $6::integer + 1)::integer FROM bounds)
FROM classified
`

// HasPool reports whether this session directory is backed by a database pool.
func (d *SessionDirectory) HasPool() bool {
	return d != nil && d.pool != nil
}

// FindSessionCompany returns the company_id that owns a user_sessions row in
// tenantID, bypassing company-level filtering when a sign-out or session sync
// runs after the caller switched companies or before a company was chosen.
func (d *SessionDirectory) FindSessionCompany(ctx context.Context, tenantID, sessionRowID string) (string, error) {
	if d == nil || d.pool == nil || tenantID == "" || sessionRowID == "" {
		return "", nil
	}
	bctx := postgres.ReadQueryCtx(tenant.BypassContext(ctx), d.pool)
	var companyID string
	err := postgres.Querier(bctx, d.pool).QueryRow(
		bctx,
		`SELECT COALESCE(company_id, '') FROM user_sessions WHERE id = $1 AND tenant_id = $2::uuid AND deleted_at IS NULL LIMIT 1`,
		sessionRowID,
		tenantID,
	).Scan(&companyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return companyID, nil
}

// MoveTrackedSession atomically updates a live user_sessions row in tenantID
// across company boundaries (updating company_id and employee link together so
// composite FK constraints remain valid), returning pgx.ErrNoRows when no
// live row exists for (sessionRowID, tenantID).
func (d *SessionDirectory) MoveTrackedSession(
	ctx context.Context,
	tenantID, sessionRowID, companyID, employeeID string,
	now time.Time,
	rawPayloadJSON []byte,
	userAgent, clientIP string,
) error {
	if !d.HasPool() || tenantID == "" || sessionRowID == "" {
		return pgx.ErrNoRows
	}
	bctx := tenant.BypassContext(ctx)
	tag, err := postgres.Querier(bctx, d.pool).Exec(bctx, `
		UPDATE user_sessions
		   SET company_id = COALESCE(NULLIF($3, ''), company_id),
		       user_id = CASE WHEN $3 <> '' THEN NULLIF($4::text, '') ELSE user_id END,
		       status = 'active',
		       is_active = true,
		       last_activity = $5,
		       raw_payload = $6,
		       user_agent = CASE WHEN $7 <> '' THEN $7 ELSE user_agent END,
		       ip_address = CASE WHEN $8 <> '' THEN $8 ELSE ip_address END,
		       updated_at = $5
		 WHERE id = $1 AND tenant_id = $2::uuid AND deleted_at IS NULL`,
		sessionRowID, tenantID, companyID, employeeID, now, rawPayloadJSON, userAgent, clientIP,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}
