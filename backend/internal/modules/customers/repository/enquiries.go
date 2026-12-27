package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// FollowUp is something promised to a customer or to someone who asked:
// the next step of an open enquiry, or the follow-up a contact asked for.
type FollowUp struct {
	Kind       string // enquiry or contact
	ID         string
	CustomerID string
	Name       string
	Phone      string
	Email      string
	About      string
	Todo       string
	DueOn      time.Time
	OwnerID    string
	OwnerName  string
}

// FollowUpFilter narrows the follow-ups.
type FollowUpFilter struct {
	Until time.Time
	// Timezone is the company's: a follow-up with a time falls on its day.
	Timezone string
	// OwnerID keeps the ones of one person; empty keeps everyone's.
	OwnerID             string
	Enquiries, Contacts bool
	Limit, Offset       int
}

// FollowUps lists what is due by the day, today's first and then the ones that
// waited longest, and how many there are in all. A contact's follow-up is done
// once it was marked so, or once somebody spoke to the customer again on or
// after its day.
func (r *PostgresRepository) FollowUps(ctx context.Context, f FollowUpFilter) ([]FollowUp, int64, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, r.Pool).Query(ctx, `
		WITH contacts AS (
			SELECT i.*, CASE WHEN (i.follow_up_at AT TIME ZONE 'UTC')::time = '00:00' THEN (i.follow_up_at AT TIME ZONE 'UTC')::date
			                 ELSE (i.follow_up_at AT TIME ZONE $4)::date END AS due_on
			  FROM customer_interactions i
			 WHERE $7 AND i.tenant_id = $1 AND i.company_id = $2 AND i.deleted_at IS NULL AND NOT i.archived
			   AND i.customer_target_id IS NOT NULL AND i.followed_up_at IS NULL
			   AND i.follow_up_at < ($3::date + 2)::timestamp AT TIME ZONE 'UTC'
			   AND ($5 = '' OR i.performed_by = $5)
		), due AS (
			SELECT 'enquiry' AS kind, e.id, COALESCE(e.customer_id, '') AS customer_id,
			       COALESCE(NULLIF(e.person_name, ''), NULLIF(e.organisation, ''), '') AS name,
			       e.phone, e.email, e.title AS about, e.next_step AS todo, e.next_step_on AS due_on,
			       COALESCE(e.owner_id, '') AS owner_id, '' AS owner_name
			  FROM customer_enquiries e
			 WHERE $6 AND e.tenant_id = $1 AND e.company_id = $2 AND e.deleted_at IS NULL AND NOT e.archived
			   AND e.status NOT IN ('won', 'lost') AND e.next_step_on <= $3::date
			   AND ($5 = '' OR e.owner_id = $5)
			UNION ALL
			SELECT 'contact', i.id, c.id, COALESCE(c.full_name, ''), COALESCE(NULLIF(c.phone, ''), c.mobile, ''), COALESCE(c.email, ''),
			       i.subject, COALESCE(i.outcome, ''), i.due_on, COALESCE(i.performed_by, ''), COALESCE(i.performed_by_name, '')
			  FROM contacts i
			  JOIN customers c ON c.tenant_id = i.tenant_id AND c.company_id = i.company_id AND c.id = i.customer_target_id
			 WHERE i.due_on <= $3::date AND c.deleted_at IS NULL AND NOT c.archived
			   AND NOT EXISTS (
			       SELECT 1 FROM customer_interactions l
			        WHERE l.tenant_id = i.tenant_id AND l.company_id = i.company_id AND l.customer_target_id = i.customer_target_id
			          AND l.deleted_at IS NULL AND l.created_at > i.created_at AND (l.created_at AT TIME ZONE $4)::date >= i.due_on)
		)
		SELECT kind, id, customer_id, name, phone, email, about, todo, due_on, owner_id, owner_name, count(*) OVER ()
		  FROM due ORDER BY due_on DESC, kind, id LIMIT $8 OFFSET $9`,
		scope.TenantID, scope.CompanyID, f.Until, f.Timezone, f.OwnerID, f.Enquiries, f.Contacts, f.Limit, f.Offset)
	if err != nil {
		return nil, 0, err
	}
	var total int64
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (FollowUp, error) {
		var u FollowUp
		err := row.Scan(&u.Kind, &u.ID, &u.CustomerID, &u.Name, &u.Phone, &u.Email, &u.About, &u.Todo, &u.DueOn, &u.OwnerID, &u.OwnerName, &total)
		return u, err
	})
	return list, total, err
}

// MarkFollowedUp records that the follow-up of a contact, given as its row, was
// done. changed is false when it was done already.
func (r *PostgresRepository) MarkFollowedUp(ctx context.Context, contact map[string]any) (changed bool, err error) {
	scope := tenant.FromContext(ctx)
	return r.change(ctx, "CustomerInteraction", contact, `
		UPDATE customer_interactions SET followed_up_at = now(), followed_up_by = NULLIF($4, ''), updated_at = now()
		 WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND follow_up_at IS NOT NULL AND followed_up_at IS NULL AND deleted_at IS NULL
		RETURNING to_jsonb(customer_interactions)`,
		scope.TenantID, scope.CompanyID, contact["id"], scope.UserID)
}

// maxLikely is how many customers one look for a person returns.
const maxLikely = 5

// LikelyCustomers are the open customers reached at the same address or
// number. An empty address or number matches nobody.
func (r *PostgresRepository) LikelyCustomers(ctx context.Context, email, phone string) ([]string, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, r.Pool).Query(ctx, `
		SELECT id FROM customers
		 WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL AND NOT archived
		   AND NOT COALESCE(is_system, false) AND anonymized_at IS NULL
		   AND ((btrim($3) <> '' AND lower(btrim(email)) = lower(btrim($3)))
		     OR (length(regexp_replace($4, '\D', '', 'g')) >= 7 AND EXISTS (
		         SELECT 1 FROM unnest(ARRAY[phone, mobile, whatsapp]) v
		          WHERE length(regexp_replace(v, '\D', '', 'g')) >= 7
		            AND right(regexp_replace(v, '\D', '', 'g'), 9) = right(regexp_replace($4, '\D', '', 'g'), 9))))
		 ORDER BY created_at LIMIT $5`,
		scope.TenantID, scope.CompanyID, email, phone, maxLikely)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
