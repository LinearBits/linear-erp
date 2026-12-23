//go:build integration

package http_test

import (
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// segmentApp is a deskApp with customers who bought at the till and on invoice.
type segmentApp struct{ *deskApp }

func newSegmentApp(t *testing.T) *segmentApp {
	t.Helper()
	d := newDeskApp(t)
	d.deps.Registry.Register(plugincaps.CapFinanceDocuments, financerepo.NewDocumentsPort(d.deps.DB))
	return &segmentApp{deskApp: d}
}

func (s *segmentApp) shopper(name, extra string) string {
	s.t.Helper()
	id := uuid.NewString()
	s.exec(`INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, $4)`, id, s.tenantID, s.companyID, name)
	if extra != "" {
		s.exec(`UPDATE customers SET `+extra+` WHERE id = $1`, id)
	}
	return id
}

func (s *segmentApp) bought(customer string, total float64, daysAgo int) {
	s.t.Helper()
	register := s.text(`INSERT INTO registers (id, tenant_id, company_id, name) VALUES (gen_random_uuid()::text, $1, $2, 'Till ' || gen_random_uuid()) RETURNING id`, s.tenantID, s.companyID)
	s.exec(`INSERT INTO sales (id, tenant_id, company_id, register_id, customer_id, currency, status, total, sale_date)
		VALUES (gen_random_uuid()::text, $1, $2, $3, $4, 'EGP', 'completed', $5, now() - make_interval(days => $6))`, s.tenantID, s.companyID, register, customer, total, daysAgo)
}

func (s *segmentApp) invoiced(customer string, total float64, daysAgo int) {
	s.t.Helper()
	s.exec(`INSERT INTO invoices (id, invoice_number, tenant_id, company_id, currency, invoice_type, status, total, amount_paid, balance_due, invoice_date, due_at, customer_id)
		VALUES (gen_random_uuid()::text, 'INV-' || gen_random_uuid(), $1, $2, 'EGP', 'sales', 'paid', $4, $4, 0, now() - make_interval(days => $5), now(), $3)`, s.tenantID, s.companyID, customer, total, daysAgo)
}

func (s *segmentApp) segment(name string) string {
	s.t.Helper()
	row, err := s.records.Create(s.as(s.manager()), "CustomerSegment", map[string]any{"name": name, "code": name})
	require.NoError(s.t, err)
	return row["id"].(string)
}

func (s *segmentApp) members(segment string) string {
	s.t.Helper()
	return s.text(`SELECT COALESCE(string_agg(c.full_name, ',' ORDER BY c.full_name), '') FROM customer_segment_members m JOIN customers c ON c.id = m.customer_id WHERE m.segment_id = $1`, segment)
}

func (s *segmentApp) rules(segment, match string, rules ...map[string]any) map[string]any {
	s.t.Helper()
	return s.boss("setSegmentRules", map[string]any{"segment_id": segment, "match": match, "rules": rules})
}

func newShop(t *testing.T) (*segmentApp, map[string]string) {
	s := newSegmentApp(t)
	group := s.text(`INSERT INTO customer_groups (id, tenant_id, company_id, name) VALUES (gen_random_uuid()::text, $1, $2, 'Trade') RETURNING id`, s.tenantID, s.companyID)
	s.exec(`INSERT INTO custom_field_definitions (id, tenant_id, entity_type, field_key, label, field_type) VALUES (gen_random_uuid()::text, $1, 'Customer', 'floor', 'Floor', 'number')`, s.tenantID)
	ids := map[string]string{
		"group": group,
		"Amal":  s.shopper("Amal", `customer_group_id = '`+group+`', shipping_city = 'Cairo', custom_fields = '{"floor": 3}'`),
		"Basil": s.shopper("Basil", `billing_city = ' cairo ', tags = '["Wholesale"]'`),
		"Chris": s.shopper("Chris", `shipping_city = 'Giza', custom_fields = '{"floor": 9}'`),
		"Dina":  s.shopper("Dina", ""),
	}
	s.shopper("Gone", `archived = TRUE`)
	s.shopper("Blocked", `status = 'blocked'`)
	s.bought(ids["Amal"], 300, 5)
	s.bought(ids["Amal"], 100, 200)
	s.invoiced(ids["Basil"], 900, 40)
	s.bought(ids["Chris"], 50, 100)
	return s, ids
}

// The members are who keeps to the rules, with what they bought at the till
// and on invoice, and a new answer replaces the last one.
func TestSegments_WorkOutTheirMembers(t *testing.T) {
	s, ids := newShop(t)
	id := s.segment("LOYAL")
	for _, c := range []struct {
		name, match, want string
		rules             []map[string]any
	}{
		{"spent ever", "all", "Amal,Basil", []map[string]any{{"field": "spent", "op": "at_least", "value": 400}}},
		{"spent lately", "all", "Basil", []map[string]any{{"field": "spent", "op": "at_least", "value": 301, "days": 90}}},
		{"spent little counts who never bought", "all", "Chris,Dina", []map[string]any{{"field": "spent", "op": "at_most", "value": 50}}},
		{"orders", "all", "Amal", []map[string]any{{"field": "orders", "op": "at_least", "value": 2}}},
		{"bought lately", "all", "Amal,Basil", []map[string]any{{"field": "last_purchase", "op": "within", "days": 60}}},
		{"stopped buying", "all", "Chris", []map[string]any{{"field": "last_purchase", "op": "before", "days": 60}}},
		{"never bought", "all", "Dina", []map[string]any{{"field": "last_purchase", "op": "never"}}},
		{"group", "all", "Amal", []map[string]any{{"field": "group", "op": "in", "value": []string{ids["group"]}}}},
		{"not in the group", "all", "Basil,Chris,Dina", []map[string]any{{"field": "group", "op": "not_in", "value": []string{ids["group"]}}}},
		{"city", "all", "Amal,Basil", []map[string]any{{"field": "city", "op": "in", "value": []string{"CAIRO"}}}},
		{"elsewhere", "all", "Chris,Dina", []map[string]any{{"field": "city", "op": "not_in", "value": []string{"Cairo"}}}},
		{"tag", "all", "Basil", []map[string]any{{"field": "tag", "op": "in", "value": []string{"wholesale"}}}},
		{"own field", "all", "Chris", []map[string]any{{"field": "custom_fields.floor", "op": "at_least", "value": 5}}},
		{"own field empty", "all", "Basil,Dina", []map[string]any{{"field": "custom_fields.floor", "op": "empty"}}},
		{"own field filled", "all", "Amal,Chris", []map[string]any{{"field": "custom_fields.floor", "op": "filled"}}},
		{"all of two", "all", "Amal", []map[string]any{{"field": "city", "op": "in", "value": []string{"Cairo"}}, {"field": "spent", "op": "at_least", "value": 300, "days": 30}}},
		{"any of two", "any", "Amal,Basil,Dina", []map[string]any{{"field": "city", "op": "in", "value": []string{"Cairo"}}, {"field": "last_purchase", "op": "never"}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			preview := s.boss("previewSegmentRules", map[string]any{"match": c.match, "rules": c.rules})
			figures := s.rules(id, c.match, c.rules...)
			require.Equal(t, c.want, s.members(id))
			require.Equal(t, preview, figures)
			require.Equal(t, s.number(`SELECT count(*) FROM customer_segment_members WHERE segment_id = $1`, id), figures["customers"])
		})
	}

	figures := s.rules(id, "all", map[string]any{"field": "city", "op": "in", "value": []string{"Cairo"}})
	require.Equal(t, map[string]any{"customers": 2.0, "avg_spent": 650.0, "avg_orders": 1.5}, figures)
	require.Equal(t, "2|650|1.5|t|", s.text(`SELECT concat_ws('|', customer_count, avg_ltv::float8, avg_order_frequency::float8, refreshed_at IS NOT NULL, refresh_problem) FROM customer_segments WHERE id = $1`, id))

	page := s.boss("listSegmentMembers", map[string]any{"segment_id": id, "limit": 1})
	require.Equal(t, 2.0, page["total"])
	first := page["members"].([]any)[0].(map[string]any)
	require.Equal(t, "Basil", first["customer"].(map[string]any)["full_name"])
	require.Equal(t, 900.0, first["spent"])

	require.Equal(t, 0.0, s.rules(id, "all")["customers"])
	require.Equal(t, "", s.members(id))
	require.Equal(t, "0|t|t", s.text(`SELECT concat_ws('|', customer_count, refreshed_at IS NULL, next_refresh_at IS NULL) FROM customer_segments WHERE id = $1`, id))
}

func TestSegments_RefuseARuleThatCannotBeAsked(t *testing.T) {
	s, _ := newShop(t)
	id := s.segment("ODD")
	for name, rule := range map[string]map[string]any{
		"unknown field":     {"field": "phone", "op": "in", "value": []string{"1"}},
		"unknown own field": {"field": "custom_fields.nope", "op": "is", "value": "x"},
		"text in a number":  {"field": "custom_fields.floor", "op": "at_least", "value": "high"},
		"contains a number": {"field": "custom_fields.floor", "op": "contains", "value": "1"},
		"no value":          {"field": "custom_fields.floor", "op": "is"},
		"negative":          {"field": "spent", "op": "at_least", "value": -1},
		"half an order":     {"field": "orders", "op": "at_least", "value": 1.5},
		"no days":           {"field": "last_purchase", "op": "within"},
		"wrong word":        {"field": "spent", "op": "in", "value": 1},
		"no choice":         {"field": "city", "op": "in", "value": []string{" "}},
		"another's group":   {"field": "group", "op": "in", "value": []string{"g-x"}},
		"SQL":               {"field": "custom_fields.floor' OR true --", "op": "empty"},
	} {
		t.Run(name, func(t *testing.T) {
			code, body := s.call(s.manager(), "setSegmentRules", map[string]any{"segment_id": id, "rules": []any{rule}})
			require.Equal(t, http.StatusUnprocessableEntity, code, body)
		})
	}
	require.Equal(t, "[]", s.text(`SELECT rules::text FROM customer_segments WHERE id = $1`, id))
	_, err := s.records.Update(s.as(s.manager()), "CustomerSegment", id, map[string]any{"rules": []any{}})
	require.Error(t, err)
}

// The job works out what is due, in open workspaces only, and one segment that
// cannot be worked out keeps its members and holds nobody else up.
func TestSegments_RefreshByTheJob(t *testing.T) {
	s, ids := newShop(t)
	good, broken := s.segment("GOOD"), s.segment("BROKEN")
	s.rules(good, "all", map[string]any{"field": "spent", "op": "at_least", "value": 400})
	s.rules(broken, "all", map[string]any{"field": "custom_fields.floor", "op": "at_least", "value": 1})
	require.Equal(t, "Amal,Chris", s.members(broken))
	s.bought(ids["Dina"], 1000, 0)
	s.exec(`UPDATE custom_field_definitions SET retired_at = now() WHERE tenant_id = $1`, s.tenantID)

	refresh := func() { require.NoError(t, s.module.Segments().RefreshDue(tenant.BypassContext(s.ctx))) }
	refresh()
	require.Equal(t, "Amal,Basil", s.members(good), "worked out a moment ago: not due")

	s.exec(`UPDATE customer_segments SET next_refresh_at = now() - interval '1 minute' WHERE tenant_id = $1`, s.tenantID)
	s.exec(`UPDATE companies SET is_active = FALSE WHERE id = $1`, s.companyID)
	refresh()
	require.Equal(t, "Amal,Basil", s.members(good), "nothing is worked out for a closed company")
	s.exec(`UPDATE companies SET is_active = TRUE WHERE id = $1`, s.companyID)

	refresh()
	require.Equal(t, "Amal,Basil,Dina", s.members(good))
	require.Equal(t, "Amal,Chris", s.members(broken))
	require.Contains(t, s.text(`SELECT refresh_problem FROM customer_segments WHERE id = $1`, broken), "custom_fields.floor")
	require.Equal(t, 0.0, s.number(`SELECT count(*) FROM customer_segments WHERE tenant_id = $1 AND next_refresh_at <= now()`, s.tenantID))
}

func TestSegments_TwoAtOnceAndOtherCompanies(t *testing.T) {
	s, _ := newShop(t)
	id := s.segment("BUSY")
	s.rules(id, "all", map[string]any{"field": "spent", "op": "at_least", "value": 1})
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if code, body := s.call(s.manager(), "refreshSegment", map[string]any{"segment_id": id}); code != http.StatusOK {
				t.Errorf("refresh: %d %v", code, body)
			}
		})
	}
	wg.Wait()
	require.Equal(t, "Amal,Basil,Chris", s.members(id))

	other := newSegmentApp(t)
	for _, fn := range []string{"refreshSegment", "listSegmentMembers", "setSegmentRules"} {
		payload := map[string]any{"segment_id": id}
		if fn == "setSegmentRules" {
			payload["rules"] = []any{}
		}
		code, _ := other.call(other.manager(), fn, payload)
		require.Equal(t, http.StatusNotFound, code, fn)
	}
	var seen int
	require.NoError(t, other.deps.DB.QueryRow(other.as(other.manager()), `SELECT count(*) FROM customer_segment_members`).Scan(&seen))
	require.Zero(t, seen, "another workspace's members are out of sight")
	code, _ := s.call(s.scope("till", "cashier"), "refreshSegment", map[string]any{"segment_id": id})
	require.Equal(t, http.StatusForbidden, code)
}

// A joined card leaves its place in a segment to the kept one, and promotions
// ask for the segments of a customer.
func TestSegments_FollowAMergeAndAnswerPromotions(t *testing.T) {
	s, ids := newShop(t)
	both, one := s.segment("BOTH"), s.segment("ONE")
	s.rules(both, "all", map[string]any{"field": "last_purchase", "op": "never"}, map[string]any{"field": "city", "op": "not_in", "value": []string{"x"}})
	s.rules(both, "any", map[string]any{"field": "city", "op": "in", "value": []string{"giza"}}, map[string]any{"field": "last_purchase", "op": "never"})
	s.rules(one, "all", map[string]any{"field": "city", "op": "in", "value": []string{"giza"}})
	port, ok, err := pluginkit.ResolveOptional(s.as(s.manager()), s.deps.Registry, pluginkit.CustomerSegmentsCapability)
	require.NoError(t, err)
	require.True(t, ok)
	of := func(customer string) []string {
		got, err := port.SegmentsOf(s.as(s.manager()), customer)
		require.NoError(t, err)
		return got
	}
	require.ElementsMatch(t, []string{both, one}, of(ids["Chris"]))
	require.ElementsMatch(t, []string{both}, of(ids["Dina"]))
	s.boss("mergeCustomers", map[string]any{"keep_id": ids["Dina"], "join_id": ids["Chris"]})
	require.ElementsMatch(t, []string{both, one}, of(ids["Dina"]))
	require.Empty(t, of(ids["Chris"]))
	s.exec(`UPDATE customer_segments SET status = 'inactive' WHERE id = $1`, both)
	require.ElementsMatch(t, []string{one}, of(ids["Dina"]))
}
