//go:build integration

package http_test

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A tenant denies its cashiers a customer's email, status and balance. The
// rows come back without them, but a list filter on one still said which
// customers hold a value (an equality, a list, or a range that narrows down to
// the value itself), and a sort on one ranked the customers by it. The filter
// is refused with the field named, because a list without its filter is every
// row. The sort is dropped: the same rows come back newest first, or in the
// list's own order for a role that may not read created_at either. A role the
// tenant denied nothing is answered as before, and so is the cashier for
// everything it may read.
func TestEntityListRefusesFilterAndDropsSortOnFieldsTheRoleMayNotReadIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	f := newEntityRolesIT(ctx, t)
	// The fields the server filters by on its own (tenant, company, owner,
	// soft delete) are denied too: they are not the client's filter.
	f.systemRole(ctx, t, "cashier", `{"type":"company"}`,
		`{"customer":{"email":false,"status":false,"account_balance":false,"tenant_id":false,"company_id":false,"deleted_at":false}}`)
	f.systemRole(ctx, t, "sales_rep", `{"type":"own"}`,
		`{"customer":{"account_balance":false,"created_at":false},
		  "salesorder":{"created_by":false,"created_by_id":false,"tenant_id":false,"company_id":false,"deleted_at":false}}`)
	// By balance: Noor, Lina, Omar. By age, newest first: Lina, Omar, Noor.
	f.exec(ctx, t,
		`INSERT INTO customers (id, tenant_id, company_id, full_name, email, phone, status, account_balance, created_at) VALUES
		 (gen_random_uuid()::text, $1, $2, 'Noor Haddad', 'private.address@example.test', '+201000000001', 'inactive', 900, now() - interval '3 hours'),
		 (gen_random_uuid()::text, $1, $2, 'Omar Said', 'other.address@example.test', '+201000000002', 'active', 100, now() - interval '2 hours'),
		 (gen_random_uuid()::text, $1, $2, 'Lina Aziz', 'third.address@example.test', '+201000000003', 'active', 500, now() - interval '1 hour')`,
		f.tenantID, f.companyID)
	f.exec(ctx, t,
		`INSERT INTO sales_orders (id, tenant_id, company_id, order_number, status, created_by) VALUES
		 (gen_random_uuid()::text, $1, $2, 'SO-OWN', 'pending', 'it-user'),
		 (gen_random_uuid()::text, $1, $2, 'SO-OTHER', 'pending', 'another-user')`,
		f.tenantID, f.companyID)

	cashier := tenant.Scope{UserID: "it-user", Role: "cashier"}
	salesRep := tenant.Scope{UserID: "it-user", Role: "sales_rep"}
	manager := tenant.Scope{UserID: "it-manager", Role: "manager"}
	list := func(extra map[string]any) map[string]any {
		body := map[string]any{"filters": map[string]any{}, "response_mode": "paginated", "count_mode": "exact", "page": 1, "size": 10}
		maps.Copy(body, extra)
		return body
	}
	filter := func(filters map[string]any) map[string]any { return list(map[string]any{"filters": filters}) }
	names := func(rows []map[string]any) []string {
		out := make([]string, len(rows))
		for i, row := range rows {
			out[i], _ = row["full_name"].(string)
		}
		return out
	}

	for name, tc := range map[string]struct {
		field string
		body  map[string]any
	}{
		"filter, equality": {"email", filter(map[string]any{"email": "private.address@example.test"})},
		"filter, one of":   {"email", filter(map[string]any{"email": map[string]any{"$in": []string{"private.address@example.test", "nobody@example.test"}}})},
		"filter, range":    {"email", filter(map[string]any{"email": map[string]any{"$gte": "p", "$lt": "q"}})},
		"filter, status":   {"status", filter(map[string]any{"status": "inactive"})},
	} {
		t.Run(name, func(t *testing.T) {
			if rows, total := f.page(t, manager, "/Customer/filter", tc.body); !slices.Equal(names(rows), []string{"Noor Haddad"}) || total != 1 {
				t.Fatalf("a manager, denied nothing, got %v (total %d), want Noor Haddad", names(rows), total)
			}
			resp := f.post(t, cashier, "/Customer/filter", tc.body)
			if resp.Code != http.StatusForbidden || !strings.Contains(resp.Body.String(), tc.field+`\" is not available to your role`) {
				t.Fatalf("a cashier asking by %s, which its role may not read: status %d, want 403 naming the field: %s", tc.field, resp.Code, resp.Body.String())
			}
		})
	}

	newestFirst := []string{"Lina Aziz", "Omar Said", "Noor Haddad"}
	for sort, byBalance := range map[string][]string{
		"-account_balance": {"Noor Haddad", "Lina Aziz", "Omar Said"},
		"account_balance":  {"Omar Said", "Lina Aziz", "Noor Haddad"},
	} {
		t.Run("sort "+sort, func(t *testing.T) {
			body := list(map[string]any{"sort": sort})
			if rows, total := f.page(t, manager, "/Customer/filter", body); !slices.Equal(names(rows), byBalance) || total != 3 {
				t.Fatalf("a manager, denied nothing, got %v (total %d), want %v", names(rows), total, byBalance)
			}
			if rows, total := f.page(t, cashier, "/Customer/filter", body); !slices.Equal(names(rows), newestFirst) || total != 3 {
				t.Fatalf("a cashier, who may not read the balance, got %v (total %d), want the three newest first %v", names(rows), total, newestFirst)
			}
			// The sales rep may read neither the balance nor created_at: the
			// rows come in the list's own order, by id.
			rows, total := f.page(t, salesRep, "/Customer/filter", body)
			ids := make([]string, len(rows))
			for i, row := range rows {
				ids[i], _ = row["id"].(string)
			}
			if total != 3 || len(ids) != 3 || !slices.IsSorted(ids) {
				t.Fatalf("a sales rep, who may read neither the balance nor created_at, got %v (total %d), want the three by id", names(rows), total)
			}
		})
	}

	for name, tc := range map[string]struct {
		body map[string]any
		want []string
	}{
		"no filter, columns and a total asked for": {list(map[string]any{"fields": []string{"id", "full_name"}, "sort": "full_name"}), []string{"Lina Aziz", "Noor Haddad", "Omar Said"}},
		"the session's company, as the pages send": {filter(map[string]any{"company_id": f.companyID}), []string{"Lina Aziz", "Noor Haddad", "Omar Said"}},
		"a filter on a field it reads":             {filter(map[string]any{"phone": "+201000000002"}), []string{"Omar Said"}},
		"a sort on a field it reads":               {list(map[string]any{"sort": "-full_name"}), []string{"Omar Said", "Noor Haddad", "Lina Aziz"}},
	} {
		t.Run("cashier, "+name, func(t *testing.T) {
			rows, total := f.page(t, cashier, "/Customer/filter", tc.body)
			if got := names(rows); !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(tc.want))) || total != len(tc.want) {
				t.Fatalf("got %v (total %d), want %v", got, total, tc.want)
			}
			if strings.Contains(name, "sort") && !slices.Equal(names(rows), tc.want) {
				t.Fatalf("got %v, want them in the order %v", names(rows), tc.want)
			}
		})
	}

	// The owner filter the server adds for a role that sees its own records
	// is on a field the role may not read, and is no reason to refuse: the
	// rep gets its own order, without the owner it may not read.
	rows, total := f.page(t, salesRep, "/SalesOrder/filter", list(nil))
	if len(rows) != 1 || total != 1 || rows[0]["order_number"] != "SO-OWN" {
		t.Fatalf("a sales rep listing sales orders got %d row(s) (total %d), want its own order alone: %v", len(rows), total, rows)
	}
	if _, has := rows[0]["created_by"]; has {
		t.Fatalf("the sales rep's order carries created_by, which its role may not read: %v", rows[0])
	}
}
