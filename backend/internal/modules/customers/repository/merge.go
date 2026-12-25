package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// MergeCard is a customer as joining two of them needs it.
type MergeCard struct {
	ID            string
	Archived      bool
	System        bool
	Erased        bool
	AsksCredit    bool
	MergedInto    string
	Balance       float64
	StoreCredit   float64
	LoyaltyPoints float64
}

const mergeCardColumns = `id, archived, COALESCE(is_system, false), anonymized_at IS NOT NULL,
	requested_credit_limit IS NOT NULL, COALESCE(merged_into_id, ''), COALESCE(account_balance, 0)::float8,
	store_credit_balance::float8, loyalty_points::float8`

// HoldForMerge locks the customers with these ids in the company, always in the
// same order. Until the transaction ends nothing new can name one of them.
func (r *PostgresRepository) HoldForMerge(ctx context.Context, ids ...string) (map[string]MergeCard, error) {
	return r.mergeCards(ctx, " ORDER BY id FOR UPDATE", ids)
}

// MergeCards reads the customers without holding them.
func (r *PostgresRepository) MergeCards(ctx context.Context, ids ...string) (map[string]MergeCard, error) {
	return r.mergeCards(ctx, "", ids)
}

func (r *PostgresRepository) mergeCards(ctx context.Context, hold string, ids []string) (map[string]MergeCard, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, r.Pool).Query(ctx, `
		SELECT `+mergeCardColumns+` FROM customers
		 WHERE tenant_id = $1 AND company_id = $2 AND id = ANY ($3) AND deleted_at IS NULL`+hold, scope.TenantID, scope.CompanyID, ids)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[MergeCard])
	if err != nil {
		return nil, err
	}
	out := make(map[string]MergeCard, len(list))
	for _, c := range list {
		out[c.ID] = c
	}
	return out, nil
}

// TakenOver are the details the kept card takes from the other when it has none.
// What the business agreed with the customer (group, prices, credit, terms) is
// not among them: the kept card's terms stand.
var TakenOver = []string{
	"phone", "email", "first_name", "last_name", "mobile", "whatsapp", "other_mobile", "company", "job_title", "tax_id",
	"address", "address_line_2", "postal_code", "country", "billing_address", "billing_city", "billing_country",
	"shipping_address", "shipping_city", "shipping_country", "gender", "preferred_language", "preferred_contact_method",
	"barcode", "photo_url", "user_id",
}

// JoinCards writes the two cards once the records have moved: the joined card
// is archived, points to the kept one and holds nothing; the kept card has the
// credit, points and purchases of both, and the details it lacked. It returns
// the kept card's figures.
func (r *PostgresRepository) JoinCards(ctx context.Context, keep, joined string) (MergeCard, error) {
	scope := tenant.FromContext(ctx)
	q := db.Querier(ctx, r.Pool)
	args := pgx.NamedArgs{
		"tenant": scope.TenantID, "company": scope.CompanyID, "keep": keep, "joined": joined, "user": scope.UserID,
	}
	sets := make([]string, 0, len(TakenOver))
	for _, column := range TakenOver {
		if column == "user_id" {
			sets = append(sets, "user_id = COALESCE(k.user_id, j.user_id)")
			continue
		}
		sets = append(sets, fmt.Sprintf("%[1]s = COALESCE(NULLIF(k.%[1]s, ''), j.%[1]s)", column))
	}
	// The other card is read as it was, before it lets go of the telephone
	// number and the sign-in, which only one card can hold.
	var was string
	if err := q.QueryRow(ctx, `SELECT to_jsonb(c)::text FROM customers c WHERE c.tenant_id = @tenant AND c.company_id = @company AND c.id = @joined`,
		args).Scan(&was); err != nil {
		return MergeCard{}, err
	}
	args["was"] = was
	for _, statement := range []string{
		`INSERT INTO customer_contacts (tenant_id, company_id, customer_id, name, email, phone, created_by_id, updated_by_id)
		 SELECT @tenant, @company, @keep, left(j.full_name, 200),
		        CASE WHEN lower(COALESCE(j.email, '')) <> lower(COALESCE(k.email, '')) AND COALESCE(k.email, '') <> '' THEN lower(left(j.email, 200)) ELSE '' END,
		        CASE WHEN COALESCE(j.phone, '') <> COALESCE(k.phone, '') AND COALESCE(k.phone, '') <> '' THEN left(j.phone, 200) ELSE '' END,
		        NULLIF(@user, ''), NULLIF(@user, '')
		   FROM customers k, customers j
		  WHERE k.tenant_id = @tenant AND k.id = @keep AND j.tenant_id = @tenant AND j.id = @joined AND j.merged_into_id IS NULL
		    AND btrim(COALESCE(j.full_name, '')) <> ''
		    AND ((COALESCE(j.email, '') <> '' AND COALESCE(k.email, '') <> '' AND lower(j.email) <> lower(k.email))
		      OR (COALESCE(j.phone, '') <> '' AND COALESCE(k.phone, '') <> '' AND j.phone <> k.phone))`,
		`UPDATE customers SET merged_into_id = @keep, merged_at = COALESCE(merged_at, now()), archived = TRUE,
		        archived_at = COALESCE(archived_at, now()), archived_by_id = COALESCE(archived_by_id, NULLIF(@user, '')),
		        archive_reason = 'Merged into another customer', phone = NULL, user_id = NULL, profile_id = NULL, barcode = NULL,
		        notes = NULL, attachments = '{}',
		        account_balance = 0, store_credit_balance = 0, loyalty_points = 0, total_points_earned = 0, total_points_redeemed = 0,
		        total_orders = 0, total_purchases = 0, average_order_value = 0, updated_at = now(), version = version + 1
		  WHERE tenant_id = @tenant AND company_id = @company AND id = @joined`,
		`UPDATE customers SET merged_into_id = @keep, updated_at = now()
		  WHERE tenant_id = @tenant AND company_id = @company AND merged_into_id = @joined`,
	} {
		if _, err := q.Exec(ctx, statement, args); err != nil {
			return MergeCard{}, err
		}
	}
	if _, err := q.Exec(ctx, `
		UPDATE customers k SET `+strings.Join(sets, ", ")+`,
		       date_of_birth = COALESCE(k.date_of_birth, j.date_of_birth), profile_id = COALESCE(k.profile_id, j.profile_id),
		       notes = NULLIF(concat_ws(E'\n\n', NULLIF(btrim(k.notes), ''), NULLIF(btrim(j.notes), '')), ''),
		       tags = CASE WHEN jsonb_typeof(k.tags) = 'array' AND jsonb_typeof(j.tags) = 'array'
		                   THEN (SELECT COALESCE(jsonb_agg(DISTINCT tag), '[]'::jsonb) FROM jsonb_array_elements(k.tags || j.tags) tag) ELSE k.tags END,
		       custom_fields = COALESCE(j.custom_fields, '{}'::jsonb) || jsonb_strip_nulls(k.custom_fields),
		       attachments = k.attachments || COALESCE(j.attachments, '{}'),
		       account_balance = COALESCE(k.account_balance, 0) + COALESCE(j.account_balance, 0),
		       store_credit_balance = k.store_credit_balance + COALESCE(j.store_credit_balance, 0),
		       loyalty_points = k.loyalty_points + COALESCE(j.loyalty_points, 0),
		       total_points_earned = COALESCE(k.total_points_earned, 0) + COALESCE(j.total_points_earned, 0),
		       total_points_redeemed = COALESCE(k.total_points_redeemed, 0) + COALESCE(j.total_points_redeemed, 0),
		       loyalty_tier = COALESCE(NULLIF(k.loyalty_tier, ''), j.loyalty_tier),
		       loyalty_joined_date = LEAST(k.loyalty_joined_date, j.loyalty_joined_date),
		       total_orders = k.total_orders + COALESCE(j.total_orders, 0),
		       total_purchases = k.total_purchases + COALESCE(j.total_purchases, 0),
		       average_order_value = CASE WHEN k.total_orders + COALESCE(j.total_orders, 0) > 0
		            THEN round((k.total_purchases + COALESCE(j.total_purchases, 0)) / (k.total_orders + COALESCE(j.total_orders, 0)), 4)
		            ELSE k.average_order_value END,
		       first_purchase_date = LEAST(k.first_purchase_date, j.first_purchase_date),
		       last_purchase_date = GREATEST(k.last_purchase_date, j.last_purchase_date),
		       consent_data_processing = k.consent_data_processing OR COALESCE(j.consent_data_processing, false),
		       consent_marketing = COALESCE((SELECT c.granted FROM customer_consents c
		            WHERE c.tenant_id = k.tenant_id AND c.company_id = k.company_id AND c.customer_id = k.id AND c.kind = 'marketing'
		            ORDER BY c.recorded_at DESC, c.id DESC LIMIT 1), k.consent_marketing),
		       updated_at = now(), version = k.version + 1
		  FROM jsonb_populate_record(NULL::customers, @was::jsonb) j
		 WHERE k.tenant_id = @tenant AND k.company_id = @company AND k.id = @keep`, args); err != nil {
		return MergeCard{}, err
	}
	cards, err := r.HoldForMerge(ctx, keep)
	return cards[keep], err
}

// LateMerge is a card that was joined to another and has records again: a till
// or a message that was on its way still named it.
type LateMerge struct{ TenantID, CompanyID, Keep, Joined string }

// RecentlyJoined lists the cards joined within the last two days, in every
// workspace that is not suspended or deleted.
func RecentlyJoined(ctx context.Context, q db.DBTX) ([]LateMerge, error) {
	rows, err := q.Query(ctx, `
		SELECT c.tenant_id::text, c.company_id, c.merged_into_id, c.id
		  FROM customers c
		  JOIN tenants t ON t.id = c.tenant_id AND t.deleted_at IS NULL AND t.is_active
		  JOIN companies o ON o.id = c.company_id AND o.tenant_id = c.tenant_id AND o.deleted_at IS NULL AND o.is_active
		 WHERE c.merged_into_id IS NOT NULL AND c.merged_at > now() - interval '2 days'
		 ORDER BY c.tenant_id, c.company_id, c.merged_at LIMIT 5000`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[LateMerge])
}

// Twins are customers that share something only one customer should have.
type Twins struct {
	By  string
	IDs []string
}

// maxTwins is how many groups one look returns.
const maxTwins = 50

// FindTwins groups the active customers with the same telephone number, email
// address, tax number or name. Numbers are compared by their last nine digits,
// so one written with the country's code matches one without.
func (r *PostgresRepository) FindTwins(ctx context.Context, by []string) ([]Twins, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, r.Pool).Query(ctx, `
		WITH c AS (
			SELECT * FROM customers
			 WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL AND NOT archived
			   AND NOT COALESCE(is_system, false) AND anonymized_at IS NULL
		), marks AS (
			SELECT id, 'phone' AS by, right(n.digits, 9) AS mark
			  FROM c CROSS JOIN LATERAL (SELECT regexp_replace(v, '\D', '', 'g') AS digits FROM unnest(ARRAY[c.phone, c.mobile, c.whatsapp]) v) n
			 WHERE length(n.digits) >= 7
			UNION SELECT id, 'email', lower(btrim(email)) FROM c WHERE btrim(COALESCE(email, '')) <> ''
			UNION SELECT id, 'tax_id', lower(regexp_replace(tax_id, '\W', '', 'g')) FROM c WHERE length(regexp_replace(COALESCE(tax_id, ''), '\W', '', 'g')) >= 4
			UNION SELECT id, 'full_name', lower(regexp_replace(btrim(full_name), '\s+', ' ', 'g')) FROM c WHERE length(btrim(full_name)) >= 4
		)
		SELECT by, array_agg(id ORDER BY id) FROM marks WHERE by = ANY ($3)
		 GROUP BY by, mark HAVING count(*) BETWEEN 2 AND 10
		 ORDER BY array_position(ARRAY['tax_id', 'email', 'phone', 'full_name'], by), mark LIMIT $4`,
		scope.TenantID, scope.CompanyID, by, maxTwins)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Twins])
}
