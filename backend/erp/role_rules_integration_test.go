//go:build integration

package erp

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

// roleWith is customRole with the rules a role has beside its permissions.
func (s *rolesShop) roleWith(rules map[string]any, name, base string, grants ...string) string {
	s.t.Helper()
	id := s.customRole(name, base, grants...)
	code, body := s.setRole(s.owner, id, rules, grants...)
	require.Equal(s.t, http.StatusOK, code, "%+v", body)
	return id
}

func (s *rolesShop) setRole(caller, id string, rules map[string]any, grants ...string) (int, map[string]any) {
	body := map[string]any{"role_id": id, "permissions": permissionList(grants...)}
	for k, v := range rules {
		body[k] = v
	}
	return s.fn(caller, "updateCustomRolePermissions", body)
}

// insert puts a record straight into the company's books.
func (s *rolesShop) insert(table string, values map[string]any) string {
	s.t.Helper()
	id := uuid.NewString()
	row := map[string]any{"id": id, "tenant_id": s.tenantID, "company_id": s.companyID, "created_at": time.Now(), "updated_at": time.Now()}
	for k, v := range values {
		row[k] = v
	}
	raw, err := json.Marshal(row)
	require.NoError(s.t, err)
	columns := ""
	for k := range row {
		if columns != "" {
			columns += ","
		}
		columns += `"` + k + `"`
	}
	_, err = s.pool.Exec(s.ctx, `INSERT INTO `+table+` (`+columns+`) SELECT `+columns+` FROM jsonb_populate_record(NULL::`+table+`, $1)`, raw)
	require.NoError(s.t, err, table)
	return id
}

// sees are the records out of these that a person's own list shows and opens.
func (s *rolesShop) sees(email, entity string, of map[string]string) []string {
	s.t.Helper()
	code, body := s.callIn(s.companyID, email, http.MethodPost, "/api/v1/entities/"+entity+"/filter", map[string]any{"filters": map[string]any{}, "limit": 200})
	require.Equal(s.t, http.StatusOK, code, "%s: %+v", entity, body)
	raw, err := json.Marshal(body)
	require.NoError(s.t, err)
	seen := []string{}
	for name, id := range of {
		listed := containsID(body, id)
		code, _ := s.callIn(s.companyID, email, http.MethodGet, "/api/v1/entities/"+entity+"/"+id, nil)
		require.Equal(s.t, listed, code == http.StatusOK, "%s %s: the list and the record disagree (%d) %s", entity, name, code, raw)
		if listed {
			seen = append(seen, name)
		}
	}
	return seen
}

func containsID(v any, id string) bool {
	switch v := v.(type) {
	case map[string]any:
		if v["id"] == id {
			return true
		}
		for _, child := range v {
			if containsID(child, id) {
				return true
			}
		}
	case []any:
		for _, child := range v {
			if containsID(child, id) {
				return true
			}
		}
	}
	return false
}

// Every list the app has must answer for a role that is held to its own
// records or to branches: a rule on a column a table lacks would fail here.
func TestEveryListAnswersForANarrowedRole(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "Every List")
	north := shop.branch("North")

	own, ownID := shop.person("own")
	shop.give(ownID, "manager", map[string]any{"role_id": shop.roleWith(
		map[string]any{"data_scope": map[string]any{"type": "own", "records": platformauth.OwnScopeRecords()}}, "Own manager", "manager")})
	branch, branchID := shop.person("branch")
	shop.give(branchID, "manager", map[string]any{"warehouse_ids": []string{north}})
	both, bothID := shop.person("both")
	shop.give(bothID, "manager", map[string]any{"warehouse_ids": []string{north}})
	shop.give(bothID, "accountant")

	// A record type with no column for who wrote it would leave such a role
	// with nothing.
	tables := map[string]string{
		"customer": "customers", "goodsreceipt": "goods_receipts", "payment": "payments", "purchaserequest": "purchase_requests", "salesdelivery": "sales_deliveries", "stockadjustment": "stock_adjustments",
		"stockcount": "stock_counts", "stocktransfer": "stock_transfers", "timesheet": "timesheets",
	}
	for _, entity := range platformauth.OwnScopeRecords() {
		var signed bool
		require.NoError(t, pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns
			WHERE table_name = $1 AND column_name IN ('created_by', 'created_by_id'))`, tables[entity]).Scan(&signed))
		require.True(t, signed, "%s does not say who wrote it", entity)
	}

	for who, email := range map[string]string{"own": own, "branch": branch, "both": both} {
		answered := 0
		for _, entity := range entitypolicy.RegisteredEntityNames() {
			code, body := shop.callIn(shop.companyID, email, http.MethodPost, "/api/v1/entities/"+entity+"/filter",
				map[string]any{"filters": map[string]any{}, "limit": 5, "search": "a"})
			if code >= http.StatusInternalServerError {
				t.Errorf("%s manager, %s: %d %+v", who, entity, code, body)
			}
			if code == http.StatusOK {
				answered++
			}
		}
		require.Greater(t, answered, 60, "lists that answered for the %s manager", who)
	}
}

// A role held to its own records sees and changes only those, a second role
// adds only what it allows itself, and the rule follows the role as it changes.
func TestARoleOnItsOwnRecords(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "Own Records")
	email, userID := shop.person("rep")
	grants := []string{"customer:view", "customer:edit", "purchaseorder:view"}
	rep := shop.roleWith(map[string]any{"data_scope": map[string]any{"type": "own", "records": []string{"customer"}}}, "Rep", "employee", grants...)
	held := shop.give(userID, "employee", map[string]any{"role_id": rep})

	customers := map[string]string{
		"mine":      shop.insert("customers", map[string]any{"full_name": "Mine", "created_by": userID}),
		"colleague": shop.insert("customers", map[string]any{"full_name": "Theirs", "created_by": uuid.NewString()}),
	}
	away := openRolesShop(ctx, t, rt, pool, "Own Records Away")
	customers["another workspace"] = away.insert("customers", map[string]any{"full_name": "Away", "created_by": userID})
	elsewhere := shop.secondCompany()
	customers["another company"] = shop.insert("customers", map[string]any{"full_name": "Next door", "created_by": userID, "company_id": elsewhere})
	orders := map[string]string{"order": shop.insert("purchase_orders", map[string]any{"order_number": "P1"})}

	require.Equal(t, []string{"mine"}, shop.sees(email, "Customer", customers))
	require.Equal(t, []string{"order"}, shop.sees(email, "PurchaseOrder", orders), "record types the role does not name stay open")
	rename := func(who string) int {
		code, _ := shop.callIn(shop.companyID, email, http.MethodPatch, "/api/v1/entities/Customer/"+customers[who], map[string]any{"full_name": "Renamed"})
		return code
	}
	require.Equal(t, http.StatusOK, rename("mine"))
	for _, who := range []string{"colleague", "another company", "another workspace"} {
		require.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, rename(who), who)
	}

	t.Run("a role that opens other records does not open the customers", func(t *testing.T) {
		stock := shop.give(userID, "inventory_staff")
		require.Equal(t, []string{"mine"}, shop.sees(email, "Customer", customers))
		code, _ := shop.fn(shop.owner, "revokeUserRole", map[string]any{"assignment_id": stock})
		require.Equal(t, http.StatusOK, code)
	})

	t.Run("a role that only reads customers opens them for reading", func(t *testing.T) {
		reader := shop.give(userID, "employee", map[string]any{"role_id": shop.customRole("Reader", "employee", "customer:view")})
		require.ElementsMatch(t, []string{"mine", "colleague"}, shop.sees(email, "Customer", customers))
		require.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, rename("colleague"))
		code, _ := shop.fn(shop.owner, "revokeUserRole", map[string]any{"assignment_id": reader})
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, []string{"mine"}, shop.sees(email, "Customer", customers), "on the next request")
	})

	t.Run("the rule follows the role on the next request", func(t *testing.T) {
		code, body := shop.setRole(shop.owner, rep, map[string]any{"data_scope": map[string]any{"type": "company"}}, grants...)
		require.Equal(t, http.StatusOK, code, "%+v", body)
		require.ElementsMatch(t, []string{"mine", "colleague"}, shop.sees(email, "Customer", customers))
		code, body = shop.setRole(shop.owner, rep, map[string]any{"data_scope": map[string]any{"type": "own", "records": []string{"customer"}}}, grants...)
		require.Equal(t, http.StatusOK, code, "%+v", body)
		require.Equal(t, []string{"mine"}, shop.sees(email, "Customer", customers))
	})

	code, _ := shop.fn(shop.owner, "revokeUserRole", map[string]any{"assignment_id": held})
	require.Equal(t, http.StatusOK, code)
	require.Empty(t, shop.may(shop.companyID, email, "Customer"))
}

// A role over chosen branches reads and works in those only.
func TestARoleOverChosenBranches(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "Chosen Branches")
	north, south := shop.branch("North"), shop.branch("South")
	tills := map[string]string{
		"north": shop.insert("registers", map[string]any{"name": "N1", "code": "N1", "warehouse_id": north, "is_active": true}),
		"south": shop.insert("registers", map[string]any{"name": "S1", "code": "S1", "warehouse_id": south, "is_active": true}),
	}
	product := shop.insert("products", map[string]any{"name": "Mug", "sku": "MUG", "is_active": true, "track_inventory": true})
	sales := map[string]string{
		"north": shop.insert("sales", map[string]any{"sale_number": "S-N", "register_id": tills["north"], "status": "completed", "total": 5, "subtotal": 5, "currency": "USD", "items": []any{map[string]any{"product_id": product, "quantity": 2, "unit_price": 3}}, "sale_date": time.Now().Add(-time.Hour)}),
		"south": shop.insert("sales", map[string]any{"sale_number": "S-S", "register_id": tills["south"], "status": "completed", "total": 7, "subtotal": 5, "currency": "USD", "items": []any{map[string]any{"product_id": product, "quantity": 2, "unit_price": 3}}, "sale_date": time.Now().Add(-time.Hour)}),
	}
	levels := map[string]string{}
	for name, branch := range map[string]string{"north": north, "south": south} {
		levels[name] = shop.insert("stock_levels", map[string]any{"product_id": product, "warehouse_id": branch, "quantity_on_hand": 10})
	}

	grants := []string{"sale:view", "stocklevel:view", "warehouse:view", "stocklevel:edit", "register:view"}
	role := shop.roleWith(map[string]any{"data_scope": map[string]any{"type": "locations"}}, "Branch lead", "employee", grants...)
	email, userID := shop.person("lead")

	t.Run("it is not given without a branch", func(t *testing.T) {
		code, body := shop.fn(shop.owner, "assignUserRole", map[string]any{"user_id": userID, "role_type": "employee", "role_id": role, "company_id": shop.companyID, "scope": "company"})
		require.Equal(t, http.StatusUnprocessableEntity, code, "%+v", body)
		code, body = shop.fn(shop.owner, "createUserWithDetails", map[string]any{
			"email": uniqueEmail("no-branch"), "full_name": "No Branch", "password": "Correct-Horse-9", "company_id": shop.companyID,
			"roles": []map[string]any{{"role_type": "employee", "role_id": role}},
		})
		require.Equal(t, http.StatusUnprocessableEntity, code, "%+v", body)
		code, body = shop.callIn(shop.companyID, shop.owner, http.MethodPost, "/api/v1/companies/"+shop.companyID+"/invitations",
			map[string]any{"email": uniqueEmail("invited"), "roles": []map[string]any{{"role_type": "employee", "role_id": role}}})
		require.Equal(t, http.StatusUnprocessableEntity, code, "%+v", body)
	})

	held := shop.give(userID, "employee", map[string]any{"role_id": role, "warehouse_ids": []string{north}})
	require.Equal(t, []string{"north"}, shop.sees(email, "Sale", sales))
	require.Equal(t, []string{"north"}, shop.sees(email, "StockLevel", levels))
	require.Equal(t, []string{"north"}, shop.sees(email, "Register", tills))
	require.Equal(t, []string{"north"}, shop.sees(email, "Warehouse", map[string]string{"north": north, "south": south}))

	t.Run("nor left without one", func(t *testing.T) {
		code, body := shop.fn(shop.owner, "updateUserRoleAssignment", map[string]any{"assignment_id": held, "warehouse_ids": []string{}})
		require.Equal(t, http.StatusUnprocessableEntity, code, "%+v", body)
	})

	t.Run("nor become one while somebody holds it without a branch", func(t *testing.T) {
		plain := shop.customRole("Plain", "employee", "sale:view")
		_, someone := shop.person("someone")
		shop.give(someone, "employee", map[string]any{"role_id": plain})
		code, body := shop.setRole(shop.owner, plain, map[string]any{"data_scope": map[string]any{"type": "locations"}}, "sale:view")
		require.Equal(t, http.StatusConflict, code, "%+v", body)
		_, body = shop.fn(shop.owner, "getCustomRolePermissions", map[string]any{"role_id": plain})
		require.NotContains(t, asJSON(t, body), "locations")
	})

	adjust := func(warehouse string) (int, map[string]any) {
		return shop.fn(email, "adjustStock", map[string]any{
			"product_id": product, "warehouse_id": warehouse, "adjustment_type": "increase", "quantity": 1, "reason": "found",
		})
	}
	t.Run("work in another branch is refused", func(t *testing.T) {
		code, body := adjust(south)
		require.Equal(t, http.StatusForbidden, code, "%+v", body)
		code, body = adjust(north)
		require.NotEqual(t, http.StatusForbidden, code, "%+v", body)
		require.Less(t, code, http.StatusInternalServerError, "%+v", body)
	})

	t.Run("the figures count those branches", func(t *testing.T) {
		returns := map[string]string{}
		for name, till := range tills {
			returns[name] = shop.insert("returns", map[string]any{"register_id": till, "return_number": "R-" + name, "status": "completed", "total": 3, "subtotal": 3, "sale_id": sales[name], "return_date": time.Now(), "tax": 0, "restocking_fee": 0, "items": []any{map[string]any{"product_id": product, "quantity_returned": 1}}, "returned_at": time.Now()})
			shop.insert("cashier_sessions", map[string]any{"register_id": till, "status": "open", "opened_at": time.Now(), "opening_balance": 0})
		}
		counter, counterID := shop.person("counter")
		reads := []string{"pos:view", "sale:view", "stocklevel:view", "product:view", "return:view", "cashiersession:view", "pos:approve", "inventory_reports:view", "register:view"}
		figures := shop.roleWith(map[string]any{"data_scope": map[string]any{"type": "locations"}}, "Counter", "employee", reads...)
		desk := shop.give(counterID, "employee", map[string]any{"role_id": figures, "warehouse_ids": []string{north}})
		answer := func(email, fn string, body map[string]any) string {
			code, resp := shop.fn(email, fn, body)
			require.Equal(t, http.StatusOK, code, "%s: %+v", fn, resp)
			return asJSON(t, resp)
		}
		for _, fn := range []string{"getRecentSales", "getSessions"} {
			mine, all := answer(counter, fn, map[string]any{}), answer(shop.owner, fn, map[string]any{})
			require.Contains(t, mine, tills["north"], fn)
			require.NotContains(t, mine, tills["south"], fn)
			require.Contains(t, all, tills["south"], "%s for the owner", fn)
		}
		require.Contains(t, answer(shop.owner, "getProductQuickStats", map[string]any{"product_id": product}), `"stockQty":20`)
		require.Contains(t, answer(counter, "getProductQuickStats", map[string]any{"product_id": product}), `"stockQty":10`)
		mine, all := answer(counter, "getReturnMetrics", map[string]any{}), answer(shop.owner, "getReturnMetrics", map[string]any{})
		require.NotEqual(t, mine, all)
		require.Contains(t, answer(counter, "getInventoryHubStats", map[string]any{}), "total_products")
		code, resp := shop.fn(counter, "getInventoryHubStats", map[string]any{"warehouse_id": south})
		require.Equal(t, http.StatusForbidden, code, "another branch: %+v", resp)
		for _, fn := range []string{"getCOGSReport", "getInventoryValuation"} {
			code, resp := shop.fn(counter, fn, map[string]any{})
			require.Equal(t, http.StatusForbidden, code, "%s: %+v", fn, resp)
		}
		code, resp = shop.fn(shop.owner, "updateUserRoleAssignment", map[string]any{"assignment_id": desk, "warehouse_ids": []string{north, south}})
		require.Equal(t, http.StatusOK, code, "%+v", resp)
		code, resp = shop.fn(counter, "getInventoryHubStats", map[string]any{})
		require.Equal(t, http.StatusUnprocessableEntity, code, "%+v", resp)
		require.Contains(t, asJSON(t, resp), "Choose one of your branches")
	})

	t.Run("a role over the whole company opens only what it covers", func(t *testing.T) {
		wide := shop.give(userID, "employee", map[string]any{"role_id": shop.customRole("Sales reader", "employee", "sale:view")})
		require.ElementsMatch(t, []string{"north", "south"}, shop.sees(email, "Sale", sales))
		require.Equal(t, []string{"north"}, shop.sees(email, "StockLevel", levels))
		code, body := adjust(south)
		require.Equal(t, http.StatusForbidden, code, "%+v", body)
		code, _ = shop.fn(shop.owner, "revokeUserRole", map[string]any{"assignment_id": wide})
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, []string{"north"}, shop.sees(email, "Sale", sales))
	})

	t.Run("the branches change on the next request", func(t *testing.T) {
		code, body := shop.fn(shop.owner, "updateUserRoleAssignment", map[string]any{"assignment_id": held, "warehouse_ids": []string{south}})
		require.Equal(t, http.StatusOK, code, "%+v", body)
		require.Equal(t, []string{"south"}, shop.sees(email, "Sale", sales))
	})
}

// A hidden field reaches nobody through a list, a record, a search or a save;
// a read-only one is shown and stays as it is.
func TestFieldsKeptFromARole(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "Kept Fields")
	product := shop.insert("products", map[string]any{"name": "Mug", "sku": "MUG", "is_active": true, "track_inventory": true, "cost_price": 3, "price": 9})
	grants := []string{"product:view", "product:edit"}
	role := shop.roleWith(map[string]any{"field_rules": []map[string]any{
		{"resource": "product", "field": "cost_price", "access": "hidden"},
		{"resource": "product", "field": "price", "access": "read_only"},
	}}, "Shelf", "employee", grants...)
	email, userID := shop.person("shelf")
	shop.give(userID, "employee", map[string]any{"role_id": role})

	record := func() map[string]any {
		code, body := shop.callIn(shop.companyID, email, http.MethodGet, "/api/v1/entities/Product/"+product, nil)
		require.Equal(t, http.StatusOK, code, "%+v", body)
		if data, ok := body["data"].(map[string]any); ok {
			return data
		}
		return body
	}
	stored := func(column string) (value string) {
		require.NoError(t, pool.QueryRow(ctx, `SELECT `+column+`::numeric::float8::text FROM products WHERE id = $1`, product).Scan(&value))
		return value
	}
	require.NotContains(t, record(), "cost_price")
	require.Contains(t, record(), "price")
	_, list := shop.callIn(shop.companyID, email, http.MethodPost, "/api/v1/entities/Product/filter", map[string]any{"filters": map[string]any{}, "limit": 10})
	require.Contains(t, asJSON(t, list), "Mug")
	require.NotContains(t, asJSON(t, list), "cost_price")

	code, _ := shop.callIn(shop.companyID, email, http.MethodPost, "/api/v1/entities/Product/filter", map[string]any{"filters": map[string]any{"cost_price": 3}, "limit": 10})
	require.NotEqual(t, http.StatusOK, code, "a filter would tell the cost")

	code, body := shop.callIn(shop.companyID, email, http.MethodPatch, "/api/v1/entities/Product/"+product, map[string]any{"name": "Cup", "cost_price": 1, "price": 1})
	require.Less(t, code, http.StatusInternalServerError, "%+v", body)
	require.Equal(t, "3", stored("cost_price"))
	require.Equal(t, "9", stored("price"))

	_, session := shop.callIn(shop.companyID, email, http.MethodGet, "/api/v1/bootstrap/context?surface=tenant", nil)
	require.Contains(t, asJSON(t, session), `"hiddenFields":{"product":["cost_price"]}`)
	require.Contains(t, asJSON(t, session), `"readOnlyFields":{"product":["price"]}`)

	t.Run("a report of what each product costs is refused with it", func(t *testing.T) {
		clerk, clerkID := shop.person("clerk")
		grants := []string{"inventory_reports:view", "product:view", "stocklevel:view"}
		noCost := map[string]any{"field_rules": []map[string]any{{"resource": "product", "field": "cost_price", "access": "hidden"}}}
		costs := shop.roleWith(noCost, "Stock reports", "employee", grants...)
		shop.give(clerkID, "employee", map[string]any{"role_id": costs})
		reports := []string{"getCOGSReport", "getInventoryValuation"}
		for _, report := range reports {
			code, body := shop.fn(clerk, report, map[string]any{})
			require.Equal(t, http.StatusForbidden, code, "%s: %+v", report, body)
			require.Contains(t, asJSON(t, body), "what products cost", report)
		}
		code, body := shop.setRole(shop.owner, costs, map[string]any{"field_rules": []any{}}, grants...)
		require.Equal(t, http.StatusOK, code, "%+v", body)
		for _, report := range reports {
			code, body := shop.fn(clerk, report, map[string]any{})
			require.Equal(t, http.StatusOK, code, "%s: %+v", report, body)
		}
	})
	t.Run("a role that opens other records does not show it", func(t *testing.T) {
		shop.give(userID, "employee", map[string]any{"role_id": shop.customRole("Customers", "employee", "customer:view")})
		require.NotContains(t, record(), "cost_price")
	})
	t.Run("a role that opens products does, until it is taken away", func(t *testing.T) {
		buyer := shop.give(userID, "employee", map[string]any{"role_id": shop.customRole("Buyer", "employee", "product:view")})
		require.Contains(t, record(), "cost_price")
		code, _ := shop.callIn(shop.companyID, email, http.MethodPatch, "/api/v1/entities/Product/"+product, map[string]any{"name": "Cup", "cost_price": 1, "price": 1})
		require.Less(t, code, http.StatusInternalServerError)
		require.Equal(t, "3", stored("cost_price"), "a role that only reads products does not open the field for changes")
		require.Equal(t, "9", stored("price"))
		code, _ = shop.fn(shop.owner, "revokeUserRole", map[string]any{"assignment_id": buyer})
		require.Equal(t, http.StatusOK, code)
		require.NotContains(t, record(), "cost_price")
	})
	t.Run("the rule lifted from the role shows it on the next request", func(t *testing.T) {
		code, body := shop.setRole(shop.owner, role, map[string]any{"field_rules": []map[string]any{}}, grants...)
		require.Equal(t, http.StatusOK, code, "%+v", body)
		require.Contains(t, record(), "cost_price")
	})
}

// What a role never allows stays refused whatever it grants, and whatever the
// person's other roles allow.
func TestWhatARoleNeverAllows(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "Never Allowed")
	grants := []string{"customer:view", "customer:edit"}
	role := shop.roleWith(map[string]any{"restrictions": []map[string]any{{"resource": "*", "action": "edit"}}}, "Look only", "employee", grants...)
	email, userID := shop.person("looker")
	held := shop.give(userID, "employee", map[string]any{"role_id": role})
	customer := shop.insert("customers", map[string]any{"full_name": "Zed", "created_by": uuid.NewString()})
	rename := func() int {
		code, _ := shop.callIn(shop.companyID, email, http.MethodPatch, "/api/v1/entities/Customer/"+customer, map[string]any{"full_name": "Renamed"})
		return code
	}
	require.Equal(t, []string{"Customer"}, shop.may(shop.companyID, email, "Customer"))
	require.Equal(t, http.StatusForbidden, rename())

	t.Run("another role does not lift it, until the first is taken away", func(t *testing.T) {
		shop.give(userID, "employee", map[string]any{"role_id": shop.customRole("Editor", "employee", grants...)})
		require.Equal(t, http.StatusForbidden, rename())
		_, session := shop.callIn(shop.companyID, email, http.MethodGet, "/api/v1/bootstrap/context?surface=tenant", nil)
		require.NotContains(t, asJSON(t, session), `"customer:edit"`, "the screens are told what the server answers")
		code, _ := shop.fn(shop.owner, "revokeUserRole", map[string]any{"assignment_id": held})
		require.Equal(t, http.StatusOK, code)
		require.Equal(t, http.StatusOK, rename())
	})
}

// The rules are saved, kept when a save does not name them, and refused when
// they cannot work or reach further than the caller.
func TestSavingRoleRules(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "Saving Rules")
	rules := map[string]any{
		"data_scope":   map[string]any{"type": "own", "records": []string{"customer"}},
		"field_rules":  []map[string]any{{"resource": "customer", "field": "credit_limit", "access": "read_only"}},
		"restrictions": []map[string]any{{"resource": "customer", "action": "delete"}},
	}
	body := map[string]any{"name": "Ruled", "base_role_type": "employee", "permissions": permissionList("customer:view")}
	for k, v := range rules {
		body[k] = v
	}
	code, resp := shop.fn(shop.owner, "createCustomRole", body)
	require.Equal(t, http.StatusOK, code, "%+v", resp)
	id := deepString(resp, "role_id")
	stored := func() string {
		code, resp := shop.fn(shop.owner, "getCustomRolePermissions", map[string]any{"role_id": id})
		require.Equal(t, http.StatusOK, code, "%+v", resp)
		return asJSON(t, resp)
	}
	all := []string{
		`"data_scope":{"records":["customer"],"type":"own"}`,
		`"field_rules":[{"access":"read_only","field":"credit_limit","resource":"customer"}]`,
		`"restrictions":[{"action":"delete","resource":"customer"}]`,
	}
	for _, want := range all {
		require.Contains(t, stored(), want)
	}
	require.Contains(t, stored(), `"base_permissions":{`, "the screen shows what the built-in role underneath allows")
	code, resp = shop.setRole(shop.owner, id, nil, "customer:view", "customer:edit")
	require.Equal(t, http.StatusOK, code, "%+v", resp)
	for _, want := range all {
		require.Contains(t, stored(), want, "a save that does not name a rule keeps it")
	}

	// Everything the role editor offers is accepted (web access/lib/fieldGroups.ts, roleRules.ts).
	var fields, never []map[string]any
	for _, entity := range []string{"product", "productvariant", "pricehistory", "stockmovement", "landedcost", "vendoritem", "customer", "invoice", "receipt", "vendor", "employee"} {
		fields = append(fields, map[string]any{"resource": entity, "field": "notes", "access": "hidden"})
	}
	for _, action := range []string{"delete", "edit", "create", "approve", "export", "import", "void", "manage", "view"} {
		never = append(never, map[string]any{"resource": "*", "action": action})
	}
	code, resp = shop.setRole(shop.owner, id, map[string]any{
		"data_scope": map[string]any{"type": "own", "records": []string{
			"customer", "payment", "goodsreceipt", "stockadjustment", "stockcount", "stocktransfer", "timesheet",
		}},
		"field_rules": fields, "restrictions": never,
	}, "customer:view")
	require.Equal(t, http.StatusOK, code, "%+v", resp)
	code, resp = shop.setRole(shop.owner, id, rules, "customer:view")
	require.Equal(t, http.StatusOK, code, "%+v", resp)

	for name, rule := range map[string]map[string]any{
		"every company":         {"data_scope": map[string]any{"type": "all"}},
		"an unknown field rule": {"field_rules": []map[string]any{{"resource": "customer", "field": "phone", "access": "secret"}}},
		"the company itself":    {"field_rules": []map[string]any{{"resource": "customer", "field": "company_id", "access": "hidden"}}},
		"an unknown action":     {"restrictions": []map[string]any{{"resource": "customer", "action": "sell"}}},
	} {
		code, resp := shop.setRole(shop.owner, id, rule, "customer:view")
		require.Equal(t, http.StatusUnprocessableEntity, code, "%s: %+v", name, resp)
	}
	code, resp = shop.callIn(shop.companyID, shop.owner, http.MethodPatch, "/api/v1/entities/Role/"+id, map[string]any{"data_scope": `{"type":"company"}`})
	require.Less(t, code, http.StatusInternalServerError, "%+v", resp)
	require.Contains(t, stored(), all[0], "a generic save does not reach the rules")

	code, resp = shop.setRole(shop.owner, id, map[string]any{
		"data_scope": map[string]any{"type": "company"}, "field_rules": []any{}, "restrictions": []any{},
	}, "customer:view")
	require.Equal(t, http.StatusOK, code, "%+v", resp)
	require.Contains(t, stored(), `"data_scope":{"type":"company"},"description":"","field_rules":[]`)

	t.Run("nobody but a role manager, and not from another workspace", func(t *testing.T) {
		clerk, clerkID := shop.person("clerk")
		shop.give(clerkID, "cashier")
		code, _ := shop.setRole(clerk, id, rules, "customer:view")
		require.Equal(t, http.StatusForbidden, code)
		away := openRolesShop(ctx, t, rt, pool, "Saving Rules Away")
		code, _ = away.setRole(away.owner, id, rules, "customer:view")
		require.Contains(t, []int{http.StatusNotFound, http.StatusForbidden}, code)
	})

	t.Run("a caller held to less cannot hand out more", func(t *testing.T) {
		noCost := []map[string]any{{"resource": "product", "field": "cost_price", "access": "hidden"}}
		boss, bossID := shop.person("boss")
		shop.give(bossID, "manager", map[string]any{"role_id": shop.roleWith(map[string]any{
			"data_scope": map[string]any{"type": "own", "records": []string{"customer"}}, "field_rules": noCost,
		}, "Held manager", "manager", "accesscontrol:manage", "accesscontrol:view", "role:create", "role:edit", "role:view")})
		_, someone := shop.person("someone")
		assign := func(role string) (int, map[string]any) {
			return shop.fn(boss, "assignUserRole", map[string]any{"user_id": someone, "role_type": "employee", "role_id": role, "company_id": shop.companyID, "scope": "company"})
		}
		make := func(name string, rules map[string]any) (int, map[string]any) {
			body := map[string]any{"name": name, "base_role_type": "employee", "permissions": permissionList("customer:view", "product:view")}
			for k, v := range rules {
				body[k] = v
			}
			return shop.fn(boss, "createCustomRole", body)
		}
		own := map[string]any{"type": "own", "records": []string{"customer"}}
		code, resp := make("Everybody's customers", map[string]any{"field_rules": noCost})
		require.Equal(t, http.StatusForbidden, code, "%+v", resp)
		require.Contains(t, asJSON(t, resp), "own customer records")
		code, resp = make("Shows the cost", map[string]any{"data_scope": own})
		require.Equal(t, http.StatusForbidden, code, "%+v", resp)
		require.Contains(t, asJSON(t, resp), "cost_price")
		code, resp = make("As narrow", map[string]any{"data_scope": own, "field_rules": noCost})
		require.Equal(t, http.StatusOK, code, "%+v", resp)
		narrow := deepString(resp, "role_id")
		code, resp = assign(narrow)
		require.Equal(t, http.StatusOK, code, "%+v", resp)
		code, resp = shop.setRole(boss, narrow, map[string]any{"field_rules": []any{}}, "customer:view", "product:view")
		require.Equal(t, http.StatusForbidden, code, "%+v", resp)
		code, resp = assign(shop.customRole("Wide open", "employee", "customer:view", "product:view"))
		require.Equal(t, http.StatusForbidden, code, "%+v", resp)
	})
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	return string(raw)
}
