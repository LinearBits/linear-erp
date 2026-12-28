// Package interviewcanvas backs the recruitment Interview Canvas — a live
// collaborative whiteboard for candidate interviews. It provides the session
// store, REST handlers (authed CRUD + anonymous guest-token lookup) and the
// in-memory WebSocket room relay. The protocol contract lives in
// frontend/apps/tenants/src/domains/recruitment/canvas/types.ts.
package interviewcanvas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// SessionRow is a persisted interview_canvas_sessions record.
type SessionRow struct {
	ID               string
	TenantID         string
	CompanyID        string
	Title            string
	JobApplicationID string
	Status           string
	GuestToken       string
	GuestLinkEnabled bool
	CanvasLocked     bool
	Canvas           json.RawMessage
	Questions        json.RawMessage
	Notes            string
	Rubric           json.RawMessage
	Recommendation   string
	CreatedByID      string
	CreatedAt        time.Time
	UpdatedAt        time.Time
	EndedAt          *time.Time
	// GuestTokenExpiresAt bounds the guest link; rotating issues a fresh one.
	GuestTokenExpiresAt time.Time
}

// UpdatePatch carries the validated partial-update fields for a session.
// nil pointers / nil RawMessages mean "leave unchanged".
type UpdatePatch struct {
	Title            *string
	Canvas           json.RawMessage
	Questions        json.RawMessage
	Notes            *string
	Rubric           json.RawMessage
	Recommendation   *string
	CanvasLocked     *bool
	GuestLinkEnabled *bool
}

// IsEmpty reports whether the patch carries no updatable fields.
func (p UpdatePatch) IsEmpty() bool {
	return p.Title == nil && p.Canvas == nil && p.Questions == nil && p.Notes == nil &&
		p.Rubric == nil && p.Recommendation == nil && p.CanvasLocked == nil && p.GuestLinkEnabled == nil
}

// Repository persists interview canvas sessions.
type Repository struct {
	pool db.Pool
}

// NewRepository creates an interview canvas repository from a database pool.
func NewRepository(pool db.Pool) *Repository { return &Repository{pool: pool} }

func (r *Repository) querier(ctx context.Context) db.DBTX {
	return postgres.Querier(ctx, r.pool)
}

const sessionColumns = `id, tenant_id::text, COALESCE(company_id,''), title, COALESCE(job_application_id,''),
	status, guest_token, guest_link_enabled, canvas_locked, canvas, questions, notes, rubric,
	recommendation, COALESCE(created_by_id,''), created_at, updated_at, ended_at, guest_token_expires_at`

func scanSession(row pgx.Row) (*SessionRow, error) {
	var s SessionRow
	err := row.Scan(
		&s.ID, &s.TenantID, &s.CompanyID, &s.Title, &s.JobApplicationID,
		&s.Status, &s.GuestToken, &s.GuestLinkEnabled, &s.CanvasLocked, &s.Canvas, &s.Questions,
		&s.Notes, &s.Rubric, &s.Recommendation, &s.CreatedByID, &s.CreatedAt, &s.UpdatedAt, &s.EndedAt,
		&s.GuestTokenExpiresAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, pgx.ErrNoRows
	}
	if err != nil {
		return nil, fmt.Errorf("scan interview canvas session: %w", err)
	}
	return &s, nil
}

// Create inserts a new session and returns the stored row.
func (r *Repository) Create(ctx context.Context, s *SessionRow) (*SessionRow, error) {
	const q = `INSERT INTO interview_canvas_sessions
		(id, tenant_id, company_id, title, job_application_id, guest_token, created_by_id, created_at, updated_at)
		VALUES ($1, $2, NULLIF($3,''), $4, NULLIF($5,''), $6, NULLIF($7,''), now(), now())
		RETURNING ` + sessionColumns
	return scanSession(r.querier(ctx).QueryRow(ctx, q,
		s.ID, s.TenantID, s.CompanyID, s.Title, s.JobApplicationID, s.GuestToken, s.CreatedByID))
}

// ApplicationInScope reports whether a job application exists in the
// context tenant and company.
func (r *Repository) ApplicationInScope(ctx context.Context, id string) (bool, error) {
	scope := tenant.FromContext(ctx)
	const q = `SELECT EXISTS (SELECT 1 FROM job_applications
		WHERE id = $1 AND tenant_id = $2 AND COALESCE(company_id, '') = $3)`
	var ok bool
	if err := r.querier(ctx).QueryRow(ctx, q, id, scope.TenantID, scope.CompanyID).Scan(&ok); err != nil {
		return false, fmt.Errorf("check interview job application: %w", err)
	}
	return ok, nil
}

// ListPage returns a stable page plus one extra row to detect the next page.
func (r *Repository) ListPage(ctx context.Context, limit, offset int) ([]*SessionRow, error) {
	ctx = postgres.ReadQueryCtx(ctx, r.pool)
	scope := tenant.FromContext(ctx)
	const q = `SELECT ` + sessionColumns + `
		FROM interview_canvas_sessions
		WHERE tenant_id = $1 AND COALESCE(company_id, '') = $2
		ORDER BY created_at DESC, id DESC
		LIMIT $3 OFFSET $4`
	rows, err := r.querier(ctx).Query(ctx, q, scope.TenantID, scope.CompanyID, limit+1, offset)
	if err != nil {
		return nil, fmt.Errorf("list interview canvas sessions: %w", err)
	}
	defer rows.Close()

	var out []*SessionRow
	for rows.Next() {
		s, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Get returns a session by id within the context tenant and company scope.
func (r *Repository) Get(ctx context.Context, id string) (*SessionRow, error) {
	ctx = postgres.ReadQueryCtx(ctx, r.pool)
	scope := tenant.FromContext(ctx)
	const q = `SELECT ` + sessionColumns + `
		FROM interview_canvas_sessions
		WHERE id = $1 AND tenant_id = $2 AND COALESCE(company_id, '') = $3`
	return scanSession(r.querier(ctx).QueryRow(ctx, q, id, scope.TenantID, scope.CompanyID))
}

// GetByGuestToken resolves a guest token to its session. This is a public,
// unauthenticated entry point (anonymous candidate links and the guest WS
// upgrade) -- the incoming ctx carries no tenant scope, and the tenant is
// not known until this very query returns it. interview_canvas_sessions is
// FORCE ROW LEVEL SECURITY, so without a bypass this lookup silently matches
// zero rows and every valid guest link looks "not found" (repair 168).
//
// The guest token itself is the credential (cryptographically random,
// unguessable), so bypassing RLS for this single discovery query does not
// widen access: callers must still re-scope ctx to the returned row's
// TenantID/CompanyID (see recruitmentEnabledFor call sites in handlers.go
// and handlers_ws.go) before making any further tenant-sensitive reads, and
// link enablement is checked by the caller afterward.
func (r *Repository) GetByGuestToken(ctx context.Context, token string) (*SessionRow, error) {
	ctx = tenant.BypassContext(postgres.ReadQueryCtx(ctx, r.pool))
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, pgx.ErrNoRows
	}
	const q = `SELECT ` + sessionColumns + `
		FROM interview_canvas_sessions
		WHERE guest_token = $1
		LIMIT 1`
	return scanSession(r.pool.QueryRow(ctx, q, token))
}

// Update applies a partial update and returns the stored row.
func (r *Repository) Update(ctx context.Context, id string, p UpdatePatch) (*SessionRow, error) {
	scope := tenant.FromContext(ctx)
	sets := make([]string, 0, 9)
	args := make([]any, 0, 10)
	add := func(col string, v any) {
		args = append(args, v)
		sets = append(sets, fmt.Sprintf("%s = $%d", col, len(args)))
	}
	if p.Title != nil {
		add("title", *p.Title)
	}
	if p.Canvas != nil {
		add("canvas", p.Canvas)
	}
	if p.Questions != nil {
		add("questions", p.Questions)
	}
	if p.Notes != nil {
		add("notes", *p.Notes)
	}
	if p.Rubric != nil {
		add("rubric", p.Rubric)
	}
	if p.Recommendation != nil {
		add("recommendation", *p.Recommendation)
	}
	if p.CanvasLocked != nil {
		add("canvas_locked", *p.CanvasLocked)
	}
	if p.GuestLinkEnabled != nil {
		add("guest_link_enabled", *p.GuestLinkEnabled)
	}
	sets = append(sets, "updated_at = now()")
	args = append(args, id, scope.TenantID, scope.CompanyID)
	q := pgkit.FormatSQL(`UPDATE interview_canvas_sessions SET %s WHERE id = $%s AND tenant_id = $%s AND COALESCE(company_id, '') = $%s RETURNING %s`,
		pgkit.LiteralSQL(strings.Join(sets, ", ")),
		pgkit.LiteralSQL(strconv.Itoa(len(args)-2)),
		pgkit.LiteralSQL(strconv.Itoa(len(args)-1)),
		pgkit.LiteralSQL(strconv.Itoa(len(args))),
		pgkit.LiteralSQL(sessionColumns)).SQL()
	return scanSession(r.querier(ctx).QueryRow(ctx, q, args...))
}

// End marks a session ended and returns the stored row.
func (r *Repository) End(ctx context.Context, id string) (*SessionRow, error) {
	scope := tenant.FromContext(ctx)
	const q = `UPDATE interview_canvas_sessions
		SET status = 'ended', ended_at = now(), updated_at = now()
		WHERE id = $1 AND tenant_id = $2 AND COALESCE(company_id, '') = $3
		RETURNING ` + sessionColumns
	return scanSession(r.querier(ctx).QueryRow(ctx, q, id, scope.TenantID, scope.CompanyID))
}

// Reopen reactivates an ended session and returns the stored row.
func (r *Repository) Reopen(ctx context.Context, id string) (*SessionRow, error) {
	scope := tenant.FromContext(ctx)
	const q = `UPDATE interview_canvas_sessions
		SET status = 'active', ended_at = NULL, updated_at = now()
		WHERE id = $1 AND tenant_id = $2 AND COALESCE(company_id, '') = $3
		RETURNING ` + sessionColumns
	return scanSession(r.querier(ctx).QueryRow(ctx, q, id, scope.TenantID, scope.CompanyID))
}

// RotateToken replaces the guest token and returns the stored row.
func (r *Repository) RotateToken(ctx context.Context, id, token string) (*SessionRow, error) {
	scope := tenant.FromContext(ctx)
	const q = `UPDATE interview_canvas_sessions
		SET guest_token = $1, guest_token_expires_at = now() + interval '7 days', updated_at = now()
		WHERE id = $2 AND tenant_id = $3 AND COALESCE(company_id, '') = $4
		RETURNING ` + sessionColumns
	return scanSession(r.querier(ctx).QueryRow(ctx, q, token, id, scope.TenantID, scope.CompanyID))
}
