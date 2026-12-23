package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ShareLinks stores the links that show a document to its customer, in the
// scope's tenant and company.
type ShareLinks struct{ pool db.Pool }

// NewShareLinks returns the store, or nil without a database.
func NewShareLinks(pool db.Pool) *ShareLinks {
	if pool == nil {
		return nil
	}
	return &ShareLinks{pool: pool}
}

// ShareLinkByHashSQL finds a link by its token's hash before any tenant is
// known (publicpage.Open).
const ShareLinkByHashSQL = `SELECT tenant_id::text, company_id, id FROM document_share_links
	WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > now()`

const (
	// maxSharedVisitors is how many different browsers are kept per link: a
	// link that is passed around does not fill the table.
	maxSharedVisitors = 50
	maxListedLinks    = 100
)

const shareLinkColumns = `id, document, entity_id, COALESCE(customer_id, ''), COALESCE(period_from::text, ''), COALESCE(period_to::text, ''),
	sent_to, COALESCE(created_by_id, ''), created_at, expires_at, revoked_at,
	COALESCE(decision, ''), decided_at, COALESCE(decided_name, ''), COALESCE(decided_ip, ''), COALESCE(decision_note, '')`

func scanShareLink(row pgx.Row) (*types.ShareLink, error) {
	l := &types.ShareLink{Opens: []types.ShareLinkOpen{}}
	err := row.Scan(&l.ID, &l.Document, &l.EntityID, &l.CustomerID, &l.PeriodFrom, &l.PeriodTo,
		&l.SentTo, &l.CreatedBy, &l.CreatedAt, &l.ExpiresAt, &l.RevokedAt,
		&l.Decision, &l.DecidedAt, &l.DecidedName, &l.DecidedIP, &l.DecisionNote)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read a document link: %w", err)
	}
	return l, nil
}

// Create stores a link under its token's hash. The same token again is the same
// link, as it was first made.
func (r *ShareLinks) Create(ctx context.Context, l types.ShareLink, tokenHash string) (*types.ShareLink, error) {
	scope := tenant.FromContext(ctx)
	made, err := scanShareLink(postgres.Querier(ctx, r.pool).QueryRow(ctx, `
		INSERT INTO document_share_links (tenant_id, company_id, document, entity_id, customer_id, period_from, period_to, token_hash, sent_to, expires_at, created_by_id)
		VALUES ($1::uuid, $2, $3, $4, NULLIF($5, ''), NULLIF($6, '')::date, NULLIF($7, '')::date, $8, $9, $10, NULLIF($11, ''))
		ON CONFLICT (token_hash) DO UPDATE SET updated_at = now()
			WHERE document_share_links.tenant_id = EXCLUDED.tenant_id AND document_share_links.company_id = EXCLUDED.company_id
		RETURNING `+shareLinkColumns,
		scope.TenantID, scope.CompanyID, l.Document, l.EntityID, l.CustomerID, l.PeriodFrom, l.PeriodTo, tokenHash, l.SentTo, l.ExpiresAt, l.CreatedBy))
	if err == nil && made == nil {
		err = errors.New("a document link was not stored")
	}
	return made, err
}

// Drop removes a link nobody was given.
func (r *ShareLinks) Drop(ctx context.Context, id string) error {
	scope := tenant.FromContext(ctx)
	_, err := postgres.Querier(ctx, r.pool).Exec(ctx, `DELETE FROM document_share_links
		WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3 AND decision IS NULL`, scope.TenantID, scope.CompanyID, id)
	return err
}

// Find returns a link, or nil. lock holds it for the caller's transaction.
func (r *ShareLinks) Find(ctx context.Context, id string, lock bool) (*types.ShareLink, error) {
	scope := tenant.FromContext(ctx)
	q := `SELECT ` + shareLinkColumns + ` FROM document_share_links WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3`
	if lock {
		q += ` FOR UPDATE`
	}
	return scanShareLink(postgres.Querier(ctx, r.pool).QueryRow(ctx, q, scope.TenantID, scope.CompanyID, id))
}

// Revoke ends a link at once. It reports false for one that was ended before.
func (r *ShareLinks) Revoke(ctx context.Context, id string) (bool, error) {
	scope := tenant.FromContext(ctx)
	tag, err := postgres.Querier(ctx, r.pool).Exec(ctx, `UPDATE document_share_links
		SET revoked_at = now(), revoked_by_id = NULLIF($4, ''), updated_at = now()
		WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3 AND revoked_at IS NULL`, scope.TenantID, scope.CompanyID, id, scope.UserID)
	return tag.RowsAffected() > 0, err
}

// Of lists the links of a document, newest first, with who opened them.
func (r *ShareLinks) Of(ctx context.Context, document, entityID string) ([]*types.ShareLink, error) {
	scope := tenant.FromContext(ctx)
	q := postgres.Querier(ctx, r.pool)
	rows, err := q.Query(ctx, `SELECT `+shareLinkColumns+` FROM document_share_links
		WHERE tenant_id = $1::uuid AND company_id = $2 AND document = $3 AND entity_id = $4
		ORDER BY decision IS NULL, created_at DESC, id LIMIT $5`, scope.TenantID, scope.CompanyID, document, entityID, maxListedLinks)
	if err != nil {
		return nil, fmt.Errorf("list document links: %w", err)
	}
	links, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*types.ShareLink, error) { return scanShareLink(row) })
	if err != nil {
		return nil, fmt.Errorf("list document links: %w", err)
	}
	byID := make(map[string]*types.ShareLink, len(links))
	ids := make([]string, 0, len(links))
	for _, l := range links {
		byID[l.ID] = l
		ids = append(ids, l.ID)
	}
	rows, err = q.Query(ctx, `SELECT link_id, COALESCE(device, ''), COALESCE(ip_address, ''), times, first_opened_at, last_opened_at
		FROM document_share_opens WHERE tenant_id = $1::uuid AND company_id = $2 AND link_id = ANY($3)
		ORDER BY last_opened_at DESC, id`, scope.TenantID, scope.CompanyID, ids)
	if err != nil {
		return nil, fmt.Errorf("list who opened a document: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var linkID string
		var o types.ShareLinkOpen
		if err := rows.Scan(&linkID, &o.Device, &o.IPAddress, &o.Times, &o.FirstOpenedAt, &o.LastOpenedAt); err != nil {
			return nil, err
		}
		byID[linkID].Opens = append(byID[linkID].Opens, o)
	}
	return links, rows.Err()
}

// Opened notes that a browser opened the link.
func (r *ShareLinks) Opened(ctx context.Context, linkID, ip, device string) error {
	scope := tenant.FromContext(ctx)
	_, err := postgres.Querier(ctx, r.pool).Exec(ctx, `
		WITH again AS (
			UPDATE document_share_opens SET times = times + 1, last_opened_at = now()
			WHERE tenant_id = $1::uuid AND company_id = $2 AND link_id = $3 AND ip_address = $4 AND device = $5
			RETURNING id)
		INSERT INTO document_share_opens (tenant_id, company_id, link_id, ip_address, device)
		SELECT $1::uuid, $2, $3, $4, $5
		WHERE NOT EXISTS (SELECT 1 FROM again)
		  AND (SELECT count(*) FROM document_share_opens WHERE tenant_id = $1::uuid AND company_id = $2 AND link_id = $3) < $6`,
		scope.TenantID, scope.CompanyID, linkID, ip, device, maxSharedVisitors)
	if err != nil {
		return fmt.Errorf("note who opened a document: %w", err)
	}
	return nil
}

// Answered returns the link a quotation was answered through, or nil.
func (r *ShareLinks) Answered(ctx context.Context, quotationID string) (*types.ShareLink, error) {
	scope := tenant.FromContext(ctx)
	return scanShareLink(postgres.Querier(ctx, r.pool).QueryRow(ctx, `SELECT `+shareLinkColumns+` FROM document_share_links
		WHERE tenant_id = $1::uuid AND company_id = $2 AND document = 'quotation' AND entity_id = $3 AND decision IS NOT NULL`,
		scope.TenantID, scope.CompanyID, quotationID))
}

// Answer stores the customer's answer on the link it was given through.
func (r *ShareLinks) Answer(ctx context.Context, l *types.ShareLink) error {
	scope := tenant.FromContext(ctx)
	tag, err := postgres.Querier(ctx, r.pool).Exec(ctx, `UPDATE document_share_links
		SET decision = $4, decided_at = $5, decided_name = $6, decided_ip = NULLIF($7, ''), decision_note = NULLIF($8, ''), updated_at = now()
		WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3 AND decision IS NULL`,
		scope.TenantID, scope.CompanyID, l.ID, l.Decision, l.DecidedAt, l.DecidedName, l.DecidedIP, l.DecisionNote)
	if err != nil {
		return fmt.Errorf("store the answer to a quotation: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("the answer to quotation %s was not stored", l.EntityID)
	}
	return nil
}
