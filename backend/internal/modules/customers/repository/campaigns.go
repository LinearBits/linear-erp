package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const campaignEntity = "CustomerCampaign"

// What became of a person's mail of a campaign.
const (
	PersonWaiting = "waiting"
	PersonQueued  = "queued"
	PersonSent    = "sent"
	PersonFailed  = "failed"
	PersonSkipped = "skipped"
)

// Campaign is the mail of a campaign and how far it got.
type Campaign struct {
	ID, Name, SegmentID, Subject, Message, ButtonLabel, ButtonURL, Status string
	// Counts says whether the campaign counts who opened its mail and who
	// followed its links.
	Counts bool
	// Row is the whole record.
	Row map[string]any
}

// CampaignState is how far a campaign got and how many of its readers opened
// the mail and followed a link.
type CampaignState struct {
	Status, WaitingFor string
	Counts             bool
	Opened, Clicked    int64
}

// CampaignLink is an address the campaign's mail links to. Key names it in the
// mail; People followed it, Clicks times in all.
type CampaignLink struct {
	ID, CampaignID, Key, URL, Label string
	People, Clicks                  int64
}

// CampaignReach is how many members of a segment a campaign gets to.
type CampaignReach struct {
	Members   int64 `json:"members"`
	WillGet   int64 `json:"will_get"`
	NoConsent int64 `json:"no_consent"`
	NoEmail   int64 `json:"no_email"`
	// Doubles are members whose address another member already has.
	Doubles int64 `json:"doubles"`
}

// CampaignPerson is one mail of a campaign.
type CampaignPerson struct {
	ID, CustomerID, Status, Reason, Name, Email string
	SettledAt                                   *time.Time
	Agreed                                      bool
	// OpenedAt and ClickedAt are the first time; Opens and Clicks count all.
	OpenedAt, ClickedAt *time.Time
	Opens, Clicks       int
}

// reached is the head of a query over the members of segment $3. agreed is
// what the customer last said to marketing: a yes on the card, and no later no
// on any card of the company with the same address. What was said on a card that
// was joined to another stands on that one, and covers the address of both.
const reached = `WITH refused AS MATERIALIZED (
		SELECT DISTINCT lower(btrim(o.email)) AS address
		  FROM (SELECT DISTINCT ON (k.customer_id) k.customer_id, k.granted FROM customer_consents k
		         WHERE k.tenant_id = $1 AND k.company_id = $2 AND k.kind = 'marketing'
		         ORDER BY k.customer_id, k.recorded_at DESC, k.id DESC) a
		  JOIN customers o ON o.tenant_id = $1 AND o.company_id = $2 AND COALESCE(o.merged_into_id, o.id) = a.customer_id
		 WHERE NOT a.granted AND btrim(COALESCE(o.email, '')) <> ''
	), members AS (
		SELECT c.id, m.spent, lower(btrim(COALESCE(c.email, ''))) AS address,
		       COALESCE(c.consent_marketing, false) AND NOT EXISTS (SELECT 1 FROM refused r WHERE r.address = lower(btrim(c.email))) AS agreed
		  FROM customer_segment_members m
		  JOIN customers c ON c.tenant_id = m.tenant_id AND c.company_id = m.company_id AND c.id = m.customer_id
		 WHERE m.tenant_id = $1 AND m.company_id = $2 AND m.segment_id = $3
		   AND c.deleted_at IS NULL AND NOT COALESCE(c.archived, false) AND c.anonymized_at IS NULL
	), able AS (
		SELECT DISTINCT ON (address) id FROM members
		 WHERE agreed AND address ~ '^[^@[:space:],;<>"]+@[^@[:space:],;<>"]+\.[^@[:space:],;<>"]+$'
		 ORDER BY address, spent DESC, id
	)`

// ReachOf counts who in the segment a campaign would get to.
func (r *PostgresRepository) ReachOf(ctx context.Context, segmentID string) (CampaignReach, error) {
	scope := tenant.FromContext(ctx)
	var out CampaignReach
	err := db.Querier(ctx, r.Pool).QueryRow(ctx, reached+`
		SELECT count(*), (SELECT count(*) FROM able), count(*) FILTER (WHERE NOT agreed),
		       count(*) FILTER (WHERE agreed AND address !~ '^[^@[:space:],;<>"]+@[^@[:space:],;<>"]+\.[^@[:space:],;<>"]+$')
		  FROM members`, scope.TenantID, scope.CompanyID, segmentID).
		Scan(&out.Members, &out.WillGet, &out.NoConsent, &out.NoEmail)
	out.Doubles = out.Members - out.WillGet - out.NoConsent - out.NoEmail
	return out, err
}

// HoldCampaign locks a campaign until the transaction ends. pgx.ErrNoRows when
// the company has none with the id.
func (r *PostgresRepository) HoldCampaign(ctx context.Context, id string) (Campaign, error) {
	return r.campaign(ctx, id, " FOR UPDATE")
}

// Campaign reads a campaign. pgx.ErrNoRows when the company has none with the
// id.
func (r *PostgresRepository) Campaign(ctx context.Context, id string) (Campaign, error) {
	return r.campaign(ctx, id, "")
}

func (r *PostgresRepository) campaign(ctx context.Context, id, lock string) (Campaign, error) {
	scope := tenant.FromContext(ctx)
	var c Campaign
	err := db.Querier(ctx, r.Pool).QueryRow(ctx, `
		SELECT id, name, COALESCE(segment_id, ''), subject, message, button_label, button_url, status, track_engagement, to_jsonb(customer_campaigns)
		  FROM customer_campaigns
		 WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND deleted_at IS NULL`+lock,
		scope.TenantID, scope.CompanyID, id).
		Scan(&c.ID, &c.Name, &c.SegmentID, &c.Subject, &c.Message, &c.ButtonLabel, &c.ButtonURL, &c.Status, &c.Counts, &c.Row)
	return c, err
}

// CampaignState is a campaign's status, what it is waiting for and its counts.
func (r *PostgresRepository) CampaignState(ctx context.Context, id string) (CampaignState, error) {
	scope := tenant.FromContext(ctx)
	var c CampaignState
	err := db.Querier(ctx, r.Pool).QueryRow(ctx, `
		SELECT status, waiting_for, track_engagement, opened_count, clicked_count FROM customer_campaigns
		 WHERE tenant_id = $1 AND company_id = $2 AND id = $3`,
		scope.TenantID, scope.CompanyID, id).Scan(&c.Status, &c.WaitingFor, &c.Counts, &c.Opened, &c.Clicked)
	return c, err
}

// StartCampaign puts everybody the campaign gets to on its list and sets it
// going. It returns how many there are.
func (r *PostgresRepository) StartCampaign(ctx context.Context, c Campaign) (int64, error) {
	scope := tenant.FromContext(ctx)
	tag, err := db.Querier(ctx, r.Pool).Exec(ctx, reached+`
		INSERT INTO customer_campaign_people (tenant_id, company_id, campaign_id, customer_id)
		SELECT $1, $2, $4, id FROM able ON CONFLICT DO NOTHING`, scope.TenantID, scope.CompanyID, c.SegmentID, c.ID)
	if err != nil || tag.RowsAffected() == 0 {
		return 0, err
	}
	_, err = r.change(ctx, campaignEntity, c.Row, `
		UPDATE customer_campaigns SET status = 'sending', people_count = $4, started_at = now(), started_by_id = NULLIF($5, ''),
		       waiting_for = '', updated_at = now(), version = version + 1
		 WHERE tenant_id = $1 AND company_id = $2 AND id = $3
		RETURNING to_jsonb(customer_campaigns)`, scope.TenantID, scope.CompanyID, c.ID, tag.RowsAffected(), scope.UserID)
	return tag.RowsAffected(), err
}

// StopCampaign takes everybody off who has not been written to yet.
func (r *PostgresRepository) StopCampaign(ctx context.Context, c Campaign, reason string) error {
	scope := tenant.FromContext(ctx)
	if _, err := db.Querier(ctx, r.Pool).Exec(ctx, `
		UPDATE customer_campaign_people SET status = 'skipped', reason = $4, settled_at = now()
		 WHERE tenant_id = $1 AND company_id = $2 AND campaign_id = $3 AND status = 'waiting'`,
		scope.TenantID, scope.CompanyID, c.ID, reason); err != nil {
		return err
	}
	_, err := r.change(ctx, campaignEntity, c.Row, `
		UPDATE customer_campaigns SET status = 'stopped', finished_at = now(), waiting_for = '', updated_at = now(), version = version + 1
		 WHERE tenant_id = $1 AND company_id = $2 AND id = $3
		RETURNING to_jsonb(customer_campaigns)`, scope.TenantID, scope.CompanyID, c.ID)
	return err
}

// FinishCampaign ends a campaign nobody is waiting for any more. A queued mail
// is settled within two days, so one that still says queued after four was
// settled without a word to the campaign and does not hold it open. Its mail has
// left, which no rule of the company can take back.
func (r *PostgresRepository) FinishCampaign(ctx context.Context, c Campaign) (finished bool, err error) {
	scope := tenant.FromContext(ctx)
	return r.change(rulehooks.Settled(ctx), campaignEntity, c.Row, `
		UPDATE customer_campaigns c SET status = 'sent', finished_at = now(), waiting_for = '', updated_at = now(), version = version + 1
		 WHERE c.tenant_id = $1 AND c.company_id = $2 AND c.id = $3 AND c.status = 'sending'
		   AND NOT EXISTS (SELECT 1 FROM customer_campaign_people p WHERE p.tenant_id = c.tenant_id AND p.company_id = c.company_id
		                    AND p.campaign_id = c.id AND (p.status = 'waiting' OR (p.status = 'queued' AND p.queued_at > now() - interval '4 days')))
		RETURNING to_jsonb(c)`, scope.TenantID, scope.CompanyID, c.ID)
}

// NoteCampaign says on the campaign what it is waiting for, "" for nothing.
func (r *PostgresRepository) NoteCampaign(ctx context.Context, c Campaign, waitingFor string) error {
	scope := tenant.FromContext(ctx)
	_, err := r.change(ctx, campaignEntity, c.Row, `
		UPDATE customer_campaigns SET waiting_for = $4
		 WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND status = 'sending' AND waiting_for <> $4
		RETURNING to_jsonb(customer_campaigns)`,
		scope.TenantID, scope.CompanyID, c.ID, waitingFor)
	return err
}

// QueuedSince counts the campaign mails the company wrote since then.
func (r *PostgresRepository) QueuedSince(ctx context.Context, since time.Time) (int, error) {
	scope := tenant.FromContext(ctx)
	var n int
	err := db.Querier(ctx, r.Pool).QueryRow(ctx, `
		SELECT count(*) FROM customer_campaign_people WHERE tenant_id = $1 AND company_id = $2 AND queued_at > $3`,
		scope.TenantID, scope.CompanyID, since).Scan(&n)
	return n, err
}

// lastSaid is the latest answer about marketing on card o, or on the one it was
// joined to.
const lastSaid = `CROSS JOIN LATERAL (SELECT k.granted FROM customer_consents k
	       WHERE k.tenant_id = o.tenant_id AND k.company_id = o.company_id AND k.customer_id = COALESCE(o.merged_into_id, o.id) AND k.kind = 'marketing'
	       ORDER BY k.recorded_at DESC, k.id DESC LIMIT 1) said`

// agreedNow says of card c what reached says of the members of a segment, as it
// is now. The two conditions on the other cards are apart so that each finds
// them by an index.
const agreedNow = `COALESCE(c.consent_marketing, false) AND c.anonymized_at IS NULL AND c.deleted_at IS NULL
	AND NOT EXISTS (SELECT 1 FROM customers o ` + lastSaid + `
		 WHERE o.tenant_id = c.tenant_id AND o.company_id = c.company_id AND o.id = c.id AND NOT said.granted)
	AND NOT EXISTS (SELECT 1 FROM customers o ` + lastSaid + `
		 WHERE o.tenant_id = c.tenant_id AND o.company_id = c.company_id AND o.email IS NOT NULL AND o.email <> '' AND o.deleted_at IS NULL
		   AND lower(btrim(o.email)) = lower(btrim(c.email)) AND NOT said.granted)`

const personColumns = `p.id, c.id, p.status, p.reason, COALESCE(c.full_name, ''), btrim(COALESCE(c.email, '')), p.settled_at, ` + agreedNow

// personFrom finds the card of a person: the one theirs was joined to, if it was.
const personFrom = ` FROM customer_campaign_people p
	JOIN customers w ON w.tenant_id = p.tenant_id AND w.company_id = p.company_id AND w.id = p.customer_id
	JOIN customers c ON c.tenant_id = w.tenant_id AND c.company_id = w.company_id AND c.id = COALESCE(w.merged_into_id, w.id)`

func scanPerson(row pgx.CollectableRow) (CampaignPerson, error) {
	var p CampaignPerson
	return p, row.Scan(&p.ID, &p.CustomerID, &p.Status, &p.Reason, &p.Name, &p.Email, &p.SettledAt, &p.Agreed)
}

// NextPeople holds the next people of the campaign to write to.
func (r *PostgresRepository) NextPeople(ctx context.Context, campaignID string, limit int) ([]CampaignPerson, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, r.Pool).Query(ctx, `SELECT `+personColumns+personFrom+`
		 WHERE p.tenant_id = $1 AND p.company_id = $2 AND p.campaign_id = $3 AND p.status = 'waiting'
		 ORDER BY p.created_at, p.id LIMIT $4 FOR UPDATE OF p SKIP LOCKED`, scope.TenantID, scope.CompanyID, campaignID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanPerson)
}

// PersonAsked is one person of a campaign with the state of the campaign.
// pgx.ErrNoRows when there is none.
func (r *PostgresRepository) PersonAsked(ctx context.Context, id string) (CampaignPerson, string, error) {
	scope := tenant.FromContext(ctx)
	var (
		p      CampaignPerson
		status string
	)
	err := db.Querier(ctx, r.Pool).QueryRow(ctx, `SELECT `+personColumns+`, a.status`+personFrom+`
		JOIN customer_campaigns a ON a.tenant_id = p.tenant_id AND a.company_id = p.company_id AND a.id = p.campaign_id
		 WHERE p.tenant_id = $1 AND p.company_id = $2 AND p.id = $3`, scope.TenantID, scope.CompanyID, id).
		Scan(&p.ID, &p.CustomerID, &p.Status, &p.Reason, &p.Name, &p.Email, &p.SettledAt, &p.Agreed, &status)
	return p, status, err
}

// QueuePerson notes that the person's mail is written, what stops the next and,
// when the mail counts its reading, the hash of the secret that names them:
// "" for a mail that counts nothing.
func (r *PostgresRepository) QueuePerson(ctx context.Context, id, unsubscribeHash, trackingHash string) error {
	scope := tenant.FromContext(ctx)
	_, err := db.Querier(ctx, r.Pool).Exec(ctx, `
		UPDATE customer_campaign_people SET status = 'queued', queued_at = now(), unsubscribe_hash = $4, tracking_hash = NULLIF($5, '')
		 WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND status = 'waiting'`, scope.TenantID, scope.CompanyID, id, unsubscribeHash, trackingHash)
	return err
}

// SettlePerson keeps what became of the person's mail.
func (r *PostgresRepository) SettlePerson(ctx context.Context, id, status, reason string) error {
	scope := tenant.FromContext(ctx)
	_, err := db.Querier(ctx, r.Pool).Exec(ctx, `
		WITH settled AS (
			UPDATE customer_campaign_people SET status = $4, reason = $5, settled_at = now()
			 WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND status IN ('waiting', 'queued') RETURNING campaign_id
		)
		UPDATE customer_campaigns c SET sent_count = c.sent_count + 1 FROM settled
		 WHERE c.tenant_id = $1 AND c.company_id = $2 AND c.id = settled.campaign_id AND $4 = 'sent'`,
		scope.TenantID, scope.CompanyID, id, status, reason)
	return err
}

// PeopleByStatus counts a campaign's people by what became of their mail, and
// those who then stopped marketing mail.
func (r *PostgresRepository) PeopleByStatus(ctx context.Context, campaignID string) (counts map[string]int64, stopped int64, err error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, r.Pool).Query(ctx, `
		SELECT status, count(*), count(unsubscribed_at) FROM customer_campaign_people
		 WHERE tenant_id = $1 AND company_id = $2 AND campaign_id = $3 GROUP BY status`, scope.TenantID, scope.CompanyID, campaignID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	counts = map[string]int64{}
	for rows.Next() {
		var (
			status  string
			n, left int64
		)
		if err := rows.Scan(&status, &n, &left); err != nil {
			return nil, 0, err
		}
		counts[status] = n
		stopped += left
	}
	return counts, stopped, rows.Err()
}

// What a reader did with the mail, to list the people of a campaign by.
const (
	ReadOpened   = "opened"
	ReadClicked  = "clicked"
	ReadUnopened = "unopened"
)

// CampaignPeople lists the people of a campaign with one status, or all of
// them, and how many there are. read narrows them to who opened the mail,
// followed a link, or got it and did neither.
func (r *PostgresRepository) CampaignPeople(ctx context.Context, campaignID, status, read string, limit, offset int) ([]CampaignPerson, int64, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, r.Pool).Query(ctx, `SELECT `+personColumns+`, p.first_opened_at, p.first_clicked_at, p.open_count, p.click_count, count(*) OVER ()`+personFrom+`
		 WHERE p.tenant_id = $1 AND p.company_id = $2 AND p.campaign_id = $3 AND ($4 = '' OR p.status = $4)
		   AND CASE $7 WHEN 'opened' THEN p.first_opened_at IS NOT NULL WHEN 'clicked' THEN p.first_clicked_at IS NOT NULL
		       WHEN 'unopened' THEN p.status = 'sent' AND p.first_opened_at IS NULL ELSE true END
		 ORDER BY p.settled_at DESC NULLS LAST, p.created_at, p.id LIMIT $5 OFFSET $6`,
		scope.TenantID, scope.CompanyID, campaignID, status, limit, offset, read)
	if err != nil {
		return nil, 0, err
	}
	var total int64
	people, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (CampaignPerson, error) {
		var p CampaignPerson
		return p, row.Scan(&p.ID, &p.CustomerID, &p.Status, &p.Reason, &p.Name, &p.Email, &p.SettledAt, &p.Agreed,
			&p.OpenedAt, &p.ClickedAt, &p.Opens, &p.Clicks, &total)
	})
	return people, total, err
}

// UserEmail is the address of one of the workspace's users, "" without one.
func (r *PostgresRepository) UserEmail(ctx context.Context, userID string) (string, error) {
	var address string
	err := db.Querier(ctx, r.Pool).QueryRow(ctx, `SELECT COALESCE(email, '') FROM workspace_members WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL`,
		tenant.FromContext(ctx).TenantID, userID).Scan(&address)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return address, err
}

// CompanyRecord names a record of some workspace.
type CompanyRecord struct{ TenantID, CompanyID, ID string }

const openCompany = ` JOIN tenants t ON t.id = x.tenant_id AND t.deleted_at IS NULL AND COALESCE(t.is_active, true) AND NOT COALESCE(t.archived, false)
	JOIN companies o ON o.id = x.company_id AND o.tenant_id = x.tenant_id AND o.deleted_at IS NULL AND COALESCE(o.is_active, true) AND NOT COALESCE(o.archived, false)`

// SendingCampaigns are the campaigns of every open company that are going out.
// ctx is held to no tenant.
func SendingCampaigns(ctx context.Context, pool db.Pool, limit int) ([]CompanyRecord, error) {
	rows, err := pool.Query(ctx, `SELECT x.tenant_id::text, x.company_id, x.id FROM customer_campaigns x`+openCompany+`
		 WHERE x.status = 'sending' AND x.deleted_at IS NULL ORDER BY x.started_at LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[CompanyRecord])
}

// PersonOfLink is who the secret of an unsubscribe link belongs to, in a
// company that is open. ctx is held to no tenant. pgx.ErrNoRows without one.
func PersonOfLink(ctx context.Context, pool db.Pool, hash string) (CompanyRecord, error) {
	var out CompanyRecord
	err := pool.QueryRow(ctx, `SELECT x.tenant_id::text, x.company_id, x.id FROM customer_campaign_people x`+openCompany+`
		 WHERE x.unsubscribe_hash = $1`, hash).Scan(&out.TenantID, &out.CompanyID, &out.ID)
	return out, err
}

// HoldStopped locks the person and says whose card it is and whether they
// already stopped marketing mail through this link.
func (r *PostgresRepository) HoldStopped(ctx context.Context, personID string) (customerID, campaignID string, stopped bool, err error) {
	scope := tenant.FromContext(ctx)
	err = db.Querier(ctx, r.Pool).QueryRow(ctx, `
		SELECT c.id, p.campaign_id, p.unsubscribed_at IS NOT NULL`+personFrom+`
		 WHERE p.tenant_id = $1 AND p.company_id = $2 AND p.id = $3 FOR UPDATE OF p`, scope.TenantID, scope.CompanyID, personID).
		Scan(&customerID, &campaignID, &stopped)
	return customerID, campaignID, stopped, err
}

// CardsOfAddress are the customer and every other card of the company that says
// yes to marketing under the customer's email address, that of a card that was
// joined to theirs, or mailed, the address the mail went to.
func (r *PostgresRepository) CardsOfAddress(ctx context.Context, customerID, mailed string) ([]string, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, r.Pool).Query(ctx, `
		SELECT o.id FROM customers o
		 WHERE o.tenant_id = $1 AND o.company_id = $2 AND (o.id = $3 OR (o.merged_into_id IS NULL AND COALESCE(o.consent_marketing, false)
		   AND o.email <> '' AND o.deleted_at IS NULL AND lower(btrim(o.email)) IN (SELECT lower(btrim(c.email)) FROM customers c
		         WHERE c.tenant_id = $1 AND c.company_id = $2 AND (c.id = $3 OR c.merged_into_id = $3) AND btrim(COALESCE(c.email, '')) <> ''
		         UNION ALL SELECT NULLIF(lower(btrim($4)), ''))))
		 ORDER BY o.id FOR UPDATE OF o`,
		scope.TenantID, scope.CompanyID, customerID, mailed)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// StopMarketing records that the customers said no to marketing by the link in
// the person's mail.
func (r *PostgresRepository) StopMarketing(ctx context.Context, personID string, customerIDs []string) error {
	scope := tenant.FromContext(ctx)
	q := db.Querier(ctx, r.Pool)
	if _, err := q.Exec(ctx, `UPDATE customer_campaign_people SET unsubscribed_at = now() WHERE tenant_id = $1 AND company_id = $2 AND id = $3`,
		scope.TenantID, scope.CompanyID, personID); err != nil {
		return err
	}
	for _, id := range customerIDs {
		if err := r.AddConsent(ctx, id, "marketing", false, "email"); err != nil {
			return err
		}
	}
	rows, err := q.Query(ctx, `UPDATE customers SET consent_marketing = false, updated_at = now(), version = version + 1
		 WHERE tenant_id = $1 AND company_id = $2 AND id = ANY($3) RETURNING to_jsonb(customers)`, scope.TenantID, scope.CompanyID, customerIDs)
	if err != nil {
		return err
	}
	cards, err := pgx.CollectRows(rows, pgx.RowTo[map[string]any])
	if err != nil {
		return err
	}
	for _, card := range cards {
		if err := crud.PublishUpdated(ctx, "Customer", crud.Stringify(card["id"]), nil, card); err != nil {
			return err
		}
	}
	return nil
}
