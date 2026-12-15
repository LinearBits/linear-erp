// Package demorequests keeps the demo requests visitors send from the public
// site until a platform operator follows them up. A request is platform data,
// not tenant data: no tenant owns the row (platform_demo_requests has no
// tenant_id and no RLS), and only platform operators read it.
package demorequests

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	appdb "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Request is one demo request from the public site.
type Request struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Email     string     `json:"email"`
	Company   string     `json:"company"`
	Message   string     `json:"message"`
	Source    string     `json:"source"`
	CreatedAt time.Time  `json:"created_at"`
	HandledAt *time.Time `json:"handled_at"`
	HandledBy *string    `json:"handled_by"`
}

// Store reads and writes platform_demo_requests.
type Store struct {
	db appdb.DBTX
}

// NewStore returns a store over db.
func NewStore(db appdb.DBTX) *Store {
	return &Store{db: db}
}

const columns = `id::text, name, email, company, message, source, created_at, handled_at, handled_by`

func scan(row pgx.Row) (Request, error) {
	var r Request
	err := row.Scan(&r.ID, &r.Name, &r.Email, &r.Company, &r.Message, &r.Source, &r.CreatedAt, &r.HandledAt, &r.HandledBy)
	return r, err
}

// Save records a request. The caller has validated and trimmed its fields. The
// same request sent again within a day (a double click, a retry, a script) is
// kept once.
func (s *Store) Save(ctx context.Context, r Request) error {
	if s == nil || s.db == nil {
		return errors.New("demo request store is not configured")
	}
	source := strings.TrimSpace(r.Source)
	if source == "" {
		source = "public_site"
	}
	_, err := s.db.Exec(ctx, `
		INSERT INTO platform_demo_requests (name, email, company, message, source)
		SELECT $1, $2, $3, $4, $5
		 WHERE NOT EXISTS (
		   SELECT 1 FROM platform_demo_requests d
		    WHERE lower(d.email) = lower($2) AND d.company = $3 AND d.message = $4
		      AND d.created_at > now() - interval '1 day')`,
		r.Name, r.Email, r.Company, r.Message, source)
	return err
}

// List returns the newest requests, unhandled ones first.
func (s *Store) List(ctx context.Context, limit int) ([]Request, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.db.Query(ctx, `SELECT `+columns+` FROM platform_demo_requests
		ORDER BY (handled_at IS NULL) DESC, created_at DESC, id
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Request, error) { return scan(row) })
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []Request{}
	}
	return out, nil
}

// SetHandled marks a request followed up (handled=true, by operator by) or
// open again, and returns it.
func (s *Store) SetHandled(ctx context.Context, id, by string, handled bool) (Request, error) {
	if _, err := uuid.Parse(strings.TrimSpace(id)); err != nil {
		return Request{}, apperr.NotFound("demo request", id)
	}
	var handledBy any
	if handled && strings.TrimSpace(by) != "" {
		handledBy = strings.TrimSpace(by)
	}
	r, err := scan(s.db.QueryRow(ctx, `UPDATE platform_demo_requests
		SET handled_at = CASE WHEN $2 THEN COALESCE(handled_at, now()) END,
		    handled_by = CASE WHEN $2 THEN COALESCE(handled_by, $3) END
		WHERE id = $1
		RETURNING `+columns, strings.TrimSpace(id), handled, handledBy))
	if errors.Is(err, pgx.ErrNoRows) {
		return Request{}, apperr.NotFound("demo request", id)
	}
	return r, err
}

// Delete removes a request for good (spam, a test, a duplicate).
func (s *Store) Delete(ctx context.Context, id string) error {
	if _, err := uuid.Parse(strings.TrimSpace(id)); err != nil {
		return apperr.NotFound("demo request", id)
	}
	tag, err := s.db.Exec(ctx, `DELETE FROM platform_demo_requests WHERE id = $1`, strings.TrimSpace(id))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("demo request", id)
	}
	return nil
}
