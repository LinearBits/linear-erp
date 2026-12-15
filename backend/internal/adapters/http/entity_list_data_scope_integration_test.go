//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The built-in sales rep sees the records it created: its sales orders and
// invoices, and like all staff its own expense claims. Every list of them is
// filtered by the owner in the query and counts right, and each row is then
// checked against the owner again. The columns a list selects (an entity's
// lean default ones, or the ones the client names) had no owner among them,
// so the check dropped every row: the Sales Orders and Invoices pages were
// empty under a non-zero total. The list now selects the owner for the check
// and removes it from the rows it returns.
func TestEntityListOfOwnRecordsReturnsTheRowsItCountsIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	f := newEntityRolesIT(ctx, t)
	id := func() string { return uuid.NewString() }
	customerID := id()
	f.exec(ctx, t, `INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Noor Haddad')`, customerID, f.tenantID, f.companyID)
	// Per entity: the rep's own records, then a colleague's.
	records := map[string]struct{ own, other []string }{
		"SalesOrder": {[]string{id(), id()}, []string{id()}},
		"Invoice":    {[]string{id()}, []string{id(), id()}},
		"Expense":    {[]string{id(), id()}, []string{id()}},
	}
	for entity, insert := range map[string]string{
		"SalesOrder": `INSERT INTO sales_orders (id, tenant_id, company_id, order_number, status, created_by) VALUES ($1, $2, $3, 'SO-' || $1, 'pending', $4)`,
		"Invoice": `INSERT INTO invoices (id, tenant_id, company_id, invoice_number, status, currency, total, amount_paid, balance_due, customer_id, customer_name, created_by)
		            VALUES ($1, $2, $3, 'INV-' || $1, 'draft', 'USD', 0, 0, 0, '` + customerID + `', 'Noor Haddad', $4)`,
		"Expense": `INSERT INTO expenses (id, tenant_id, company_id, status, created_by_id) VALUES ($1, $2, $3, 'pending', $4)`,
	} {
		for _, recordID := range records[entity].own {
			f.exec(ctx, t, insert, recordID, f.tenantID, f.companyID, "it-user")
		}
		for _, recordID := range records[entity].other {
			f.exec(ctx, t, insert, recordID, f.tenantID, f.companyID, "another-user")
		}
	}

	rep := tenant.Scope{UserID: "it-user", Role: "sales_rep"}
	manager := tenant.Scope{UserID: "it-manager", Role: "manager"}
	ids := func(rows []map[string]any) []string {
		out := make([]string, len(rows))
		for i, row := range rows {
			out[i], _ = row["id"].(string)
		}
		slices.Sort(out)
		return out
	}
	sorted := func(values ...[]string) []string { return slices.Sorted(slices.Values(slices.Concat(values...))) }
	columns := func(rows []map[string]any) []string { return slices.Sorted(maps.Keys(rows[0])) }

	plans := map[string]map[string]any{
		"plain":                 {"count_mode": "exact"},
		"plain, no total":       {},
		"named columns":         {"count_mode": "exact", "fields": []string{"id", "status"}},
		"sorted":                {"count_mode": "exact", "sort": "-created_at"},
		"sorted, named columns": {"count_mode": "exact", "sort": "-created_at", "fields": []string{"id", "status"}},
		"after a cursor":        {"count_mode": "exact", "cursor": "00000000-0000-0000-0000-000000000000"},
	}
	for entity, record := range records {
		for plan, extra := range plans {
			t.Run(entity+", "+plan, func(t *testing.T) {
				body := map[string]any{"filters": map[string]any{}, "response_mode": "paginated", "page": 1, "size": 10}
				maps.Copy(body, extra)
				counted := body["count_mode"] == "exact"

				all, total := f.page(t, manager, "/"+entity+"/filter", body)
				if want := sorted(record.own, record.other); !slices.Equal(ids(all), want) || (counted && total != len(want)) {
					t.Fatalf("a manager got %d record(s) (total %d), want all %d", len(all), total, len(want))
				}
				own, total := f.page(t, rep, "/"+entity+"/filter", body)
				if want := sorted(record.own); !slices.Equal(ids(own), want) || (counted && total != len(want)) {
					t.Fatalf("a sales rep got %d record(s) (total %d), want its own %d and a total that agrees", len(own), total, len(want))
				}
				// The rep's rows have the columns anyone's rows have for this
				// request: the owner selected for the check is not among them.
				if got, want := columns(own), columns(all); !slices.Equal(got, want) {
					t.Fatalf("a sales rep's rows have the columns %v, a manager's %v", got, want)
				}
				if _, named := body["fields"]; named && !slices.Equal(columns(own), []string{"company_id", "id", "status", "tenant_id"}) {
					t.Fatalf("rows of named columns have %v, want id and status with the tenant and company", columns(own))
				}
			})
		}
	}

	countCases := []struct {
		name    string
		caller  tenant.Scope
		extra   map[string]any
		rows    int
		total   int
		pending bool
	}{
		{name: "short first page", caller: rep, rows: 2, total: 2},
		{name: "empty first page", caller: rep, extra: map[string]any{"filters": map[string]any{"status": "cancelled"}}},
		{name: "full first page", caller: rep, extra: map[string]any{"size": 2}, rows: 2, pending: true},
		{name: "short later page", caller: manager, extra: map[string]any{"page": 2, "size": 2}, rows: 1, pending: true},
		{name: "page past the last record", caller: rep, extra: map[string]any{"page": 2}, pending: true},
		{name: "grouped first page", caller: rep, extra: map[string]any{"group_by": "status"}, rows: 2, total: 2},
		{name: "selected group", caller: rep, extra: map[string]any{"group_by": "status", "group_value": "pending"}, rows: 2, pending: true},
	}
	for _, tc := range countCases {
		t.Run(tc.name, func(t *testing.T) {
			body := map[string]any{"sort": "-created_at", "response_mode": "paginated", "count_mode": "pending", "page": 1, "size": 10}
			maps.Copy(body, tc.extra)
			resp := f.post(t, tc.caller, "/SalesOrder/filter", body)
			var result struct {
				Data struct {
					Items        []map[string]any `json:"items"`
					Total        int              `json:"total"`
					TotalPending bool             `json:"total_pending"`
				} `json:"data"`
			}
			if err := json.Unmarshal(resp.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if resp.Code != http.StatusOK || len(result.Data.Items) != tc.rows || result.Data.Total != tc.total || result.Data.TotalPending != tc.pending {
				t.Fatalf("expected %d rows, total %d, pending %v; got %d %s", tc.rows, tc.total, tc.pending, resp.Code, resp.Body.String())
			}
		})
	}

	// The owner comes back when it is asked for, and a grouped page holds the
	// rep's rows too.
	orders := records["SalesOrder"]
	rows, _ := f.page(t, rep, "/SalesOrder/filter", map[string]any{
		"filters": map[string]any{}, "fields": []string{"id", "created_by"}, "response_mode": "paginated", "count_mode": "exact", "page": 1, "size": 10,
	})
	if len(rows) != len(orders.own) || rows[0]["created_by"] != "it-user" {
		t.Fatalf("a sales rep asking for the owner got %v, want its orders with created_by", rows)
	}
	resp := f.post(t, rep, "/SalesOrder/filter", map[string]any{
		"filters": map[string]any{}, "group_by": "status", "response_mode": "paginated", "count_mode": "exact", "page": 1, "size": 10,
	})
	var grouped struct {
		Data struct {
			Groups      map[string][]map[string]any `json:"groups"`
			Total       int                         `json:"total"`
			TotalGroups int                         `json:"total_groups"`
		} `json:"data"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &grouped); err != nil {
		t.Fatal(err)
	}
	if grouped.Data.Total != 2 || grouped.Data.TotalGroups != 1 {
		t.Fatalf("unexpected complete grouped totals: %s", resp.Body.String())
	}
	if got := grouped.Data.Groups["pending"]; !slices.Equal(ids(got), sorted(orders.own)) || slices.Contains(columns(got), "created_by") {
		t.Fatalf("a sales rep's grouped page: %d (%s), want its own orders without the owner column", resp.Code, resp.Body.String())
	}

	for _, extra := range []map[string]any{
		{"size": 1},
		{"size": 1, "page": 2},
		{"group_value": "cancelled"},
	} {
		body := map[string]any{"group_by": "status", "response_mode": "paginated", "count_mode": "exact", "page": 1, "size": 10}
		maps.Copy(body, extra)
		resp := f.post(t, rep, "/SalesOrder/filter", body)
		if err := json.Unmarshal(resp.Body.Bytes(), &grouped); err != nil {
			t.Fatal(err)
		}
		if resp.Code != http.StatusOK || grouped.Data.Total != 2 || grouped.Data.TotalGroups != 1 {
			t.Fatalf("grouped totals for %v: %d %s", extra, resp.Code, resp.Body.String())
		}
	}
}
