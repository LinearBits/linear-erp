package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// AddCampaignLinks keeps the addresses the campaign's mail links to, in the
// order they come. Each has its Key, URL and Label.
func (r *PostgresRepository) AddCampaignLinks(ctx context.Context, campaignID string, links []CampaignLink) error {
	scope := tenant.FromContext(ctx)
	q := db.Querier(ctx, r.Pool)
	for i, link := range links {
		if _, err := q.Exec(ctx, `
			INSERT INTO customer_campaign_links (tenant_id, company_id, campaign_id, sort_order, link_key, url, label)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`, scope.TenantID, scope.CompanyID, campaignID, i, link.Key, link.URL, link.Label); err != nil {
			return err
		}
	}
	return nil
}

const linkColumns = `l.id, l.campaign_id, l.link_key, l.url, l.label, l.people_count, l.click_count FROM customer_campaign_links l`

// CampaignLinks are the addresses the campaign's mail links to.
func (r *PostgresRepository) CampaignLinks(ctx context.Context, campaignID string) ([]CampaignLink, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, r.Pool).Query(ctx, `SELECT `+linkColumns+`
		 WHERE l.tenant_id = $1 AND l.company_id = $2 AND l.campaign_id = $3 ORDER BY l.sort_order`, scope.TenantID, scope.CompanyID, campaignID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[CampaignLink])
}

// CampaignLink is one link of a campaign that was not deleted. pgx.ErrNoRows
// without one.
func (r *PostgresRepository) CampaignLink(ctx context.Context, id string) (CampaignLink, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, r.Pool).Query(ctx, `SELECT `+linkColumns+`
		JOIN customer_campaigns a ON a.tenant_id = l.tenant_id AND a.company_id = l.company_id AND a.id = l.campaign_id AND a.deleted_at IS NULL
		 WHERE l.tenant_id = $1 AND l.company_id = $2 AND l.id = $3`, scope.TenantID, scope.CompanyID, id)
	if err != nil {
		return CampaignLink{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[CampaignLink])
}

// PersonByTrackingSQL finds whose mail the hash of a reading secret belongs
// to, for publicpage.Open.
const PersonByTrackingSQL = `SELECT tenant_id::text, company_id, id FROM customer_campaign_people WHERE tracking_hash = $1`

// LinkByKeySQL finds the link a key in a mail names, for publicpage.Open.
const LinkByKeySQL = `SELECT tenant_id::text, company_id, id FROM customer_campaign_links WHERE link_key = $1`

// readerCounts holds for a person whose reading is counted: their mail left,
// the campaign counts, and they still want marketing mail and did not stop it
// through this one.
const readerCounts = personFrom + `
	JOIN customer_campaigns a ON a.tenant_id = p.tenant_id AND a.company_id = p.company_id AND a.id = p.campaign_id
	 WHERE p.tenant_id = $1 AND p.company_id = $2 AND p.status IN ('queued', 'sent') AND p.unsubscribed_at IS NULL
	   AND a.track_engagement AND a.deleted_at IS NULL AND ` + agreedNow

// CountOpen notes that the person's mail was opened. The campaign counts each
// reader once.
func (r *PostgresRepository) CountOpen(ctx context.Context, personID string) error {
	scope := tenant.FromContext(ctx)
	_, err := db.Querier(ctx, r.Pool).Exec(ctx, `
		WITH opened AS (
			UPDATE customer_campaign_people x SET open_count = x.open_count + 1, first_opened_at = COALESCE(x.first_opened_at, now()), last_opened_at = now()
			 WHERE x.tenant_id = $1 AND x.company_id = $2 AND x.id = $3 AND EXISTS (SELECT 1`+readerCounts+` AND p.id = x.id)
			RETURNING x.campaign_id, x.open_count
		)
		UPDATE customer_campaigns a SET opened_count = a.opened_count + 1 FROM opened
		 WHERE a.tenant_id = $1 AND a.company_id = $2 AND a.id = opened.campaign_id AND opened.open_count = 1`,
		scope.TenantID, scope.CompanyID, personID)
	return err
}

// CountClick notes that the reader of the campaign's mail whose secret hashes
// to trackingHash followed the link. Somebody who followed a link also opened
// the mail, though their mail program showed no images. It runs in a
// transaction, which holds the person until every count is written.
func (r *PostgresRepository) CountClick(ctx context.Context, link CampaignLink, trackingHash string) error {
	scope := tenant.FromContext(ctx)
	q := db.Querier(ctx, r.Pool)
	var (
		personID                  string
		opened, clicked, followed bool
	)
	err := q.QueryRow(ctx, `SELECT p.id, p.open_count > 0, p.click_count > 0, $5 = ANY (p.clicked_link_ids)`+readerCounts+`
		   AND p.campaign_id = $3 AND p.tracking_hash = $4 FOR UPDATE OF p`,
		scope.TenantID, scope.CompanyID, link.CampaignID, trackingHash, link.ID).Scan(&personID, &opened, &clicked, &followed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `
		UPDATE customer_campaign_people SET click_count = click_count + 1, first_clicked_at = COALESCE(first_clicked_at, now()), last_clicked_at = now(),
		       clicked_link_ids = CASE WHEN $4 = ANY (clicked_link_ids) THEN clicked_link_ids ELSE array_append(clicked_link_ids, $4) END,
		       open_count = GREATEST(open_count, 1), first_opened_at = COALESCE(first_opened_at, now()), last_opened_at = COALESCE(last_opened_at, now())
		 WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, personID, link.ID); err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `
		UPDATE customer_campaign_links SET click_count = click_count + 1, people_count = people_count + $4
		 WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, link.ID, once(!followed)); err != nil {
		return err
	}
	if opened && clicked {
		return nil
	}
	_, err = q.Exec(ctx, `
		UPDATE customer_campaigns SET opened_count = opened_count + $4, clicked_count = clicked_count + $5
		 WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, link.CampaignID, once(!opened), once(!clicked))
	return err
}

func once(first bool) int {
	if first {
		return 1
	}
	return 0
}
