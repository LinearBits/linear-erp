package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Bought is what one customer bought in one span of days.
type Bought struct {
	CustomerID string
	Orders     int64
	Spent      float64
	Last       time.Time
}

// Audience asks for the open customers that keep to Where. Bought holds the
// purchases of each span of days the condition speaks of; the one named 0 is
// everything they ever bought, and is always there.
type Audience struct {
	Bought map[int][]Bought
	// Where reads customers as c and the purchases of a span as b<days>
	// (orders, spent, last_on). Its parameters are Args.
	Where string
	Args  []any
}

// AudienceFigures is how many are in an audience and what they bought on
// average, ever.
type AudienceFigures struct {
	Customers int64
	AvgSpent  float64
	AvgOrders float64
}

// SegmentMember is one customer of a segment.
type SegmentMember struct {
	CustomerID     string
	Orders         int64
	Spent          float64
	LastPurchaseOn *time.Time
}

// params collects the parameters of a query as its text is put together.
type params []any

func (p *params) bind(v any) string {
	*p = append(*p, v)
	return fmt.Sprintf("$%d", len(*p))
}

// found is the head of a query that names the audience's customers found.
func (a Audience) found(p *params, tenantID, companyID string) string {
	var with, joins strings.Builder
	for days, rows := range a.Bought {
		ids, orders, spent, last := make([]string, len(rows)), make([]int64, len(rows)), make([]float64, len(rows)), make([]time.Time, len(rows))
		for i, b := range rows {
			ids[i], orders[i], spent[i], last[i] = b.CustomerID, b.Orders, b.Spent, b.Last
		}
		fmt.Fprintf(&with, "b%d AS MATERIALIZED (SELECT * FROM unnest(%s::text[], %s::bigint[], %s::float8[], %s::date[]) AS t(customer_id, orders, spent, last_on)),\n",
			days, p.bind(ids), p.bind(orders), p.bind(spent), p.bind(last))
		fmt.Fprintf(&joins, " LEFT JOIN b%[1]d ON b%[1]d.customer_id = c.id", days)
	}
	return `WITH ` + with.String() + `found AS (
		SELECT c.id, COALESCE(b0.orders, 0) AS orders, COALESCE(b0.spent, 0)::numeric(18,4) AS spent, b0.last_on
		  FROM customers c` + joins.String() + `
		 WHERE c.tenant_id = ` + tenantID + `::uuid AND c.company_id = ` + companyID + ` AND c.deleted_at IS NULL AND NOT COALESCE(c.archived, false)
		   AND NOT COALESCE(c.is_system, false) AND c.anonymized_at IS NULL AND COALESCE(c.is_active, true)
		   AND COALESCE(NULLIF(c.status, ''), 'active') NOT IN ('inactive', 'blocked')
		   AND (` + a.Where + `)
	), figures(customers, avg_spent, avg_orders) AS (
		SELECT count(*), COALESCE(round(avg(spent), 2), 0), COALESCE(round(avg(orders), 2), 0) FROM found
	)`
}

// CountAudience is how many the audience has, without keeping it.
func (r *PostgresRepository) CountAudience(ctx context.Context, a Audience) (AudienceFigures, error) {
	scope := tenant.FromContext(ctx)
	args := append(params{}, a.Args...)
	head := a.found(&args, args.bind(scope.TenantID), args.bind(scope.CompanyID))
	var f AudienceFigures
	err := db.Querier(ctx, r.Pool).QueryRow(ctx, head+` SELECT customers, avg_spent::float8, avg_orders::float8 FROM figures`, args...).
		Scan(&f.Customers, &f.AvgSpent, &f.AvgOrders)
	return f, err
}

// maxNamedMembers is how many of the customers who entered or left a segment at
// once are named.
const maxNamedMembers = 500

// KeptAudience is a segment after its members were worked out.
type KeptAudience struct {
	AudienceFigures
	// Row is the segment's record.
	Row map[string]any
	// Entered and Left count who joined and who no longer belongs; the ids name
	// the first maxNamedMembers of each.
	Entered, Left       int64
	EnteredIDs, LeftIDs []string
}

// KeepAudience makes the audience the members of the segment: who no longer
// belongs leaves, who does joins, and the segment says when that was.
func (r *PostgresRepository) KeepAudience(ctx context.Context, segmentID string, a Audience, next time.Time) (KeptAudience, error) {
	scope := tenant.FromContext(ctx)
	args := append(params{}, a.Args...)
	tenantID, companyID, segment := args.bind(scope.TenantID), args.bind(scope.CompanyID), args.bind(segmentID)
	head := a.found(&args, tenantID, companyID)
	own := `tenant_id = ` + tenantID + `::uuid AND %[1]scompany_id = ` + companyID
	most := args.bind(maxNamedMembers)
	var f KeptAudience
	err := db.Querier(ctx, r.Pool).QueryRow(ctx, head+`, came AS (
			SELECT found.id AS customer_id FROM found
			 WHERE NOT EXISTS (SELECT 1 FROM customer_segment_members m
			        WHERE m.`+fmt.Sprintf(own, "m.")+` AND m.segment_id = `+segment+` AND m.customer_id = found.id)
		), gone AS (
			DELETE FROM customer_segment_members m
			 WHERE m.`+fmt.Sprintf(own, "m.")+` AND m.segment_id = `+segment+`
			   AND NOT EXISTS (SELECT 1 FROM found WHERE found.id = m.customer_id)
			RETURNING m.customer_id
		), members AS (
			INSERT INTO customer_segment_members AS m (tenant_id, company_id, segment_id, customer_id, orders, spent, last_purchase_on)
			SELECT `+tenantID+`::uuid, `+companyID+`, `+segment+`, id, orders, spent, last_on FROM found
			ON CONFLICT (tenant_id, company_id, segment_id, customer_id) DO UPDATE
			   SET orders = EXCLUDED.orders, spent = EXCLUDED.spent, last_purchase_on = EXCLUDED.last_purchase_on
			 WHERE (m.orders, m.spent, m.last_purchase_on) IS DISTINCT FROM (EXCLUDED.orders, EXCLUDED.spent, EXCLUDED.last_purchase_on)
		)
		UPDATE customer_segments s
		   SET customer_count = f.customers, avg_ltv = f.avg_spent, avg_order_frequency = f.avg_orders,
		       refreshed_at = now(), next_refresh_at = `+args.bind(next)+`, refresh_problem = ''
		  FROM figures f WHERE s.`+fmt.Sprintf(own, "s.")+` AND s.id = `+segment+`
		RETURNING f.customers, f.avg_spent::float8, f.avg_orders::float8, to_jsonb(s),
		          ARRAY(SELECT customer_id FROM came ORDER BY customer_id LIMIT `+most+`), (SELECT count(*) FROM came),
		          ARRAY(SELECT customer_id FROM gone ORDER BY customer_id LIMIT `+most+`), (SELECT count(*) FROM gone)`, args...).
		Scan(&f.Customers, &f.AvgSpent, &f.AvgOrders, &f.Row, &f.EnteredIDs, &f.Entered, &f.LeftIDs, &f.Left)
	return f, err
}

// SegmentRules is what a segment asks of its members, as stored.
type SegmentRules struct {
	ID, Name, Match string
	Rules           []byte
	// Row is the segment's whole record.
	Row map[string]any
}

// HoldSegment locks a segment until the transaction ends. pgx.ErrNoRows when
// the company has none with the id.
func (r *PostgresRepository) HoldSegment(ctx context.Context, id string) (SegmentRules, error) {
	scope := tenant.FromContext(ctx)
	var s SegmentRules
	err := db.Querier(ctx, r.Pool).QueryRow(ctx, `
		SELECT id, COALESCE(name, ''), rules_match, rules, to_jsonb(customer_segments) FROM customer_segments
		 WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND deleted_at IS NULL FOR UPDATE`,
		scope.TenantID, scope.CompanyID, id).Scan(&s.ID, &s.Name, &s.Match, &s.Rules, &s.Row)
	return s, err
}

// SetSegmentRules stores what the segment asks of its members. Without rules it
// has no members and nothing to work out.
func (r *PostgresRepository) SetSegmentRules(ctx context.Context, s SegmentRules, empty bool) (KeptAudience, error) {
	scope := tenant.FromContext(ctx)
	q := db.Querier(ctx, r.Pool)
	out := KeptAudience{EnteredIDs: []string{}, LeftIDs: []string{}}
	if err := q.QueryRow(ctx, `
		UPDATE customer_segments SET rules = $4, rules_match = $5, next_refresh_at = CASE WHEN $6 THEN NULL ELSE now() END,
		       refresh_problem = '', updated_at = now(), version = version + 1,
		       customer_count = CASE WHEN $6 THEN 0 ELSE customer_count END, avg_ltv = CASE WHEN $6 THEN 0 ELSE avg_ltv END,
		       avg_order_frequency = CASE WHEN $6 THEN 0 ELSE avg_order_frequency END, refreshed_at = CASE WHEN $6 THEN NULL ELSE refreshed_at END
		 WHERE tenant_id = $1 AND company_id = $2 AND id = $3
		RETURNING to_jsonb(customer_segments)`,
		scope.TenantID, scope.CompanyID, s.ID, string(s.Rules), s.Match, empty).Scan(&out.Row); err != nil || !empty {
		return out, err
	}
	tag, err := q.Exec(ctx, `DELETE FROM customer_segment_members WHERE tenant_id = $1 AND company_id = $2 AND segment_id = $3`,
		scope.TenantID, scope.CompanyID, s.ID)
	out.Left = tag.RowsAffected()
	return out, err
}

// NoteSegmentProblem says on the segment why it could not be worked out. Its
// members stay as they were. A problem it had already is not announced again.
func (r *PostgresRepository) NoteSegmentProblem(ctx context.Context, id, problem string, next time.Time) error {
	scope := tenant.FromContext(ctx)
	var before, after map[string]any
	err := db.Querier(ctx, r.Pool).QueryRow(ctx, `
		WITH was AS (
			SELECT s.id, to_jsonb(s) AS row FROM customer_segments s
			 WHERE s.tenant_id = $1 AND s.company_id = $2 AND s.id = $3 AND jsonb_array_length(s.rules) > 0 FOR UPDATE
		)
		UPDATE customer_segments s SET refresh_problem = $4, next_refresh_at = $5 FROM was
		 WHERE s.tenant_id = $1 AND s.company_id = $2 AND s.id = was.id
		RETURNING was.row, to_jsonb(s)`,
		scope.TenantID, scope.CompanyID, id, problem, next).Scan(&before, &after)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil || before["refresh_problem"] == after["refresh_problem"] {
		return err
	}
	return crud.PublishUpdated(ctx, "CustomerSegment", id, before, after)
}

// SegmentMembers lists the members of a segment, the biggest spenders first,
// and how many there are in all.
func (r *PostgresRepository) SegmentMembers(ctx context.Context, segmentID string, limit, offset int) ([]SegmentMember, int64, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, r.Pool).Query(ctx, `
		SELECT m.customer_id, m.orders, m.spent::float8, m.last_purchase_on, count(*) OVER ()
		  FROM customer_segment_members m
		  JOIN customers c ON c.tenant_id = m.tenant_id AND c.company_id = m.company_id AND c.id = m.customer_id
		 WHERE m.tenant_id = $1 AND m.company_id = $2 AND m.segment_id = $3 AND c.deleted_at IS NULL AND NOT COALESCE(c.archived, false)
		 ORDER BY m.spent DESC, m.last_purchase_on DESC NULLS LAST, m.customer_id LIMIT $4 OFFSET $5`,
		scope.TenantID, scope.CompanyID, segmentID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	var total int64
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (SegmentMember, error) {
		var m SegmentMember
		return m, row.Scan(&m.CustomerID, &m.Orders, &m.Spent, &m.LastPurchaseOn, &total)
	})
	return list, total, err
}

// SegmentsOf are the active segments the customer is a member of.
func (r *PostgresRepository) SegmentsOf(ctx context.Context, customerID string) ([]string, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, r.Pool).Query(ctx, `
		SELECT m.segment_id FROM customer_segment_members m
		  JOIN customer_segments s ON s.tenant_id = m.tenant_id AND s.company_id = m.company_id AND s.id = m.segment_id
		 WHERE m.tenant_id = $1 AND m.company_id = $2 AND m.customer_id = $3 AND s.deleted_at IS NULL AND COALESCE(s.status, 'active') = 'active'`,
		scope.TenantID, scope.CompanyID, customerID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// GroupsMissing are the ids among groupIDs that are no group of the company.
func (r *PostgresRepository) GroupsMissing(ctx context.Context, groupIDs []string) ([]string, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, r.Pool).Query(ctx, `
		SELECT g.id FROM unnest($3::text[]) AS g(id)
		 WHERE NOT EXISTS (SELECT 1 FROM customer_groups c WHERE c.tenant_id = $1 AND c.company_id = $2 AND c.id = g.id AND c.deleted_at IS NULL)`,
		scope.TenantID, scope.CompanyID, groupIDs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// DueSegments lists the segments of every open workspace that are due, the ones
// that waited longest first. ctx must allow the read across tenants.
func DueSegments(ctx context.Context, q db.DBTX, now time.Time, limit int) ([]CompanyRecord, error) {
	rows, err := q.Query(ctx, `
		SELECT s.tenant_id::text, s.company_id, s.id FROM customer_segments s
		  JOIN tenants t ON t.id = s.tenant_id AND t.deleted_at IS NULL AND t.is_active
		  JOIN companies c ON c.id = s.company_id AND c.tenant_id = s.tenant_id AND c.deleted_at IS NULL AND c.is_active
		 WHERE s.deleted_at IS NULL AND COALESCE(s.status, 'active') = 'active' AND s.next_refresh_at <= $1
		 ORDER BY s.next_refresh_at LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[CompanyRecord])
}

// CustomerCities are the cities the company's customers live in, the most
// frequent first.
func (r *PostgresRepository) CustomerCities(ctx context.Context, limit int) ([]string, error) {
	return r.frequent(ctx, `SELECT unnest(ARRAY[shipping_city, billing_city]) AS name FROM customers c`, limit)
}

// CustomerTags are the tags on the company's customers, the most frequent
// first.
func (r *PostgresRepository) CustomerTags(ctx context.Context, limit int) ([]string, error) {
	return r.frequent(ctx, `SELECT t.name FROM customers c
		CROSS JOIN LATERAL jsonb_array_elements_text(CASE WHEN jsonb_typeof(c.tags) = 'array' THEN c.tags ELSE '[]'::jsonb END) AS t(name)`, limit)
}

func (r *PostgresRepository) frequent(ctx context.Context, names string, limit int) ([]string, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, r.Pool).Query(ctx, `
		SELECT min(btrim(name)) FROM (`+names+`
			WHERE c.tenant_id = $1 AND c.company_id = $2 AND c.deleted_at IS NULL AND NOT COALESCE(c.archived, false)) n
		 WHERE btrim(COALESCE(name, '')) <> '' GROUP BY lower(btrim(name)) ORDER BY count(*) DESC, 1 LIMIT $3`,
		scope.TenantID, scope.CompanyID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
