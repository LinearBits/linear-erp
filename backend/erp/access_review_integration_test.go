//go:build integration

package erp

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// Supervisors read the change log and not pay, so what somebody borrowed, was
// given or had taken off is not in it.
func TestTheChangeLogDoesNotTellWhatPeopleAreLentOrPaid(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "Quiet Log")
	supervisor, supervisorID := shop.person("supervisor")
	shop.give(supervisorID, "supervisor")
	employee := shop.insert("employees", map[string]any{"full_name": "Hana", "salary": 1000, "salary_type": "monthly", "employment_status": "active"})
	day := time.Now().AddDate(0, 1, 0).Format(time.DateOnly)

	// Eight digits: the entries also hold ids and microseconds, where any four
	// digits turn up by chance.
	for entity, change := range map[string]struct{ create, update map[string]any }{
		"EmployeeLoan": {
			map[string]any{"employee_id": employee, "principal": 75319753, "installment_amount": 24688642, "first_deduction_date": day},
			map[string]any{"principal": 86421357, "installment_amount": 13577531},
		},
		"PayrollPayItem": {
			map[string]any{"employee_id": employee, "name": "Bonus", "amount": 75319753, "effective_date": day},
			map[string]any{"amount": 86421357},
		},
	} {
		code, body := shop.callIn(shop.companyID, shop.owner, http.MethodPost, "/api/v1/entities/"+entity, change.create)
		require.Less(t, code, 300, "%s: %+v", entity, body)
		id := deepString(body, "id")
		code, body = shop.callIn(shop.companyID, shop.owner, http.MethodPatch, "/api/v1/entities/"+entity+"/"+id, change.update)
		require.Less(t, code, 300, "%s: %+v", entity, body)
		require.Empty(t, shop.may(shop.companyID, supervisor, entity))

		var log string
		require.Eventually(t, func() bool {
			code, body := shop.callIn(shop.companyID, supervisor, http.MethodPost, "/api/v1/entities/AuditLog/filter", map[string]any{"filters": map[string]any{"entity_id": id}, "limit": 50})
			require.Equal(t, http.StatusOK, code, "%+v", body)
			rows := body["data"].([]any)
			log = ""
			for _, row := range rows {
				code, entry := shop.callIn(shop.companyID, supervisor, http.MethodGet, "/api/v1/entities/AuditLog/"+row.(map[string]any)["id"].(string), nil)
				require.Equal(t, http.StatusOK, code, "%+v", entry)
				log += asJSON(t, entry)
			}
			return len(rows) >= 2
		}, 10*time.Second, 50*time.Millisecond, "%s: %s", entity, log)
		require.Contains(t, log, "changes", entity)
		for _, amount := range []string{"75319753", "24688642", "86421357", "13577531"} {
			require.NotContains(t, log, amount, "%s", entity)
		}
	}
}

// A role that is not shown what products cost is not told by the supplier's
// price list, the value of the stock or the change log either.
func TestWhatProductsCostHasNoSideDoor(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "Side Doors")
	product := shop.insert("products", map[string]any{"name": "Milk", "sku": "MLK", "is_active": true, "track_inventory": true, "cost_price": 73.19, "price": 90})
	vendor := shop.insert("vendors", map[string]any{"name": "Dairy"})
	shop.insert("vendor_items", map[string]any{"vendor_id": vendor, "product_id": product, "unit_price": 73.19, "currency": "USD", "min_quantity": 1})
	code, body := shop.callIn(shop.companyID, shop.owner, http.MethodPatch, "/api/v1/entities/Product/"+product, map[string]any{"cost_price": 73.18})
	require.Equal(t, http.StatusOK, code, "%+v", body)

	grants := []string{"product:view", "inventory_reports:view", "stocklevel:view", "purchaseorder:view", "auditlog:view"}
	// What the role editor's "What products cost" sets (web access/lib/fieldGroups.ts).
	hidden := map[string]any{"field_rules": []map[string]any{
		{"resource": "product", "field": "cost_price", "access": "hidden"},
		{"resource": "vendoritem", "field": "unit_price", "access": "hidden"},
	}}
	role := shop.roleWith(hidden, "Buyer without costs", "employee", grants...)
	email, userID := shop.person("buyer")
	shop.give(userID, "employee", map[string]any{"role_id": role})

	ask := map[string]any{"items": []map[string]any{{"supplier_id": vendor, "product_id": product, "quantity": 5}}}
	today := map[string]any{"as_of": time.Now().UTC().Format(time.DateOnly)}
	list := func(entity string, filters map[string]any, extra map[string]any) (int, map[string]any) {
		body := map[string]any{"filters": filters, "limit": 5}
		for k, v := range extra {
			body[k] = v
		}
		return shop.callIn(shop.companyID, email, http.MethodPost, "/api/v1/entities/"+entity+"/filter", body)
	}
	history := func() string {
		code, rows := list("AuditLog", map[string]any{"entity_id": product}, nil)
		require.Equal(t, http.StatusOK, code, "%+v", rows)
		said := ""
		for _, row := range rows["data"].([]any) {
			_, entry := shop.callIn(shop.companyID, email, http.MethodGet, "/api/v1/entities/AuditLog/"+row.(map[string]any)["id"].(string), nil)
			said += asJSON(t, entry)
		}
		return said
	}

	code, body = shop.fn(email, "getSupplierPrices", ask)
	require.Equal(t, http.StatusOK, code, "%+v", body)
	require.NotContains(t, asJSON(t, body), "73.19", "the price an order would be drafted with")
	code, body = list("VendorItem", map[string]any{}, nil)
	require.Equal(t, http.StatusOK, code, "%+v", body)
	require.Contains(t, asJSON(t, body), vendor)
	require.NotContains(t, asJSON(t, body), "73.19", "the supplier's price list")
	for name, extra := range map[string]map[string]any{"sort": {"sort": "-unit_price"}, "sort_by": {"sort_by": "unit_price", "sort_order": "desc"}} {
		code, body = list("VendorItem", map[string]any{}, extra)
		require.Less(t, code, http.StatusInternalServerError, "%s: %+v", name, body)
	}
	code, body = list("VendorItem", map[string]any{"unit_price": map[string]any{"$gt": 73}}, nil)
	require.NotEqual(t, http.StatusOK, code, "a filter would tell the price: %+v", body)
	code, body = shop.fn(email, "getStockValueAsOf", today)
	require.Equal(t, http.StatusForbidden, code, "%+v", body)
	require.Contains(t, asJSON(t, body), "what products cost")
	require.Eventually(t, func() bool { return history() != "" }, 10*time.Second, 50*time.Millisecond)
	require.Contains(t, history(), `"field":"cost_price"`, "that it changed is no secret")
	require.NotContains(t, history(), "73.1", "the change log")

	t.Run("a second role that shows costs of what it opens", func(t *testing.T) {
		shop.give(userID, "employee", map[string]any{"role_id": shop.customRole("Stock desk", "employee", "stocklevel:view", "inventory_reports:view", "auditlog:view")})
		require.NotContains(t, history(), "73.1", "it does not open products")
		shop.give(userID, "employee", map[string]any{"role_id": shop.customRole("Buyer", "employee", "product:view", "purchaseorder:view", "inventory_reports:view", "auditlog:view")})
		require.Contains(t, history(), "73.18")
		_, body := shop.fn(email, "getSupplierPrices", ask)
		require.Contains(t, asJSON(t, body), "73.19")
		code, body := shop.fn(email, "getStockValueAsOf", today)
		require.Equal(t, http.StatusOK, code, "%+v", body)
	})
}

// A module that is not told who is asking refuses everybody, or nobody: the
// owner could not save a supplier's bank details or plan what to buy, and a
// role held to one branch read everybody's shifts.
func TestModulesKnowWhoIsAsking(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "Who Asks")
	for _, module := range []string{"forecasting", "scheduling"} {
		shop.insert("tenant_modules", map[string]any{"module_code": module, "enabled": true, "status": "active", "company_id": nil})
	}
	vendor := shop.insert("vendors", map[string]any{"name": "Dairy"})
	bank := map[string]any{"iban": "GB82WEST12345698765432"}
	path := "/api/v1/entities/Vendor/" + vendor

	code, body := shop.callIn(shop.companyID, shop.owner, http.MethodPatch, path, bank)
	require.Equal(t, http.StatusOK, code, "the owner sets a supplier's bank details: %+v", body)
	require.Contains(t, asJSON(t, body), bank["iban"])
	keeper, keeperID := shop.person("keeper")
	shop.give(keeperID, "employee", map[string]any{"role_id": shop.customRole("Supplier desk", "employee", "vendor:view", "vendor:edit")})
	code, body = shop.callIn(shop.companyID, keeper, http.MethodPatch, path, bank)
	require.Equal(t, http.StatusForbidden, code, "%+v", body)
	require.NotContains(t, asJSON(t, body), bank["iban"])

	code, body = shop.fn(shop.owner, "planReplenishment", map[string]any{})
	require.Equal(t, http.StatusOK, code, "%+v", body)

	roster := map[string]any{"id": uuid.NewString()}
	code, body = shop.fn(shop.owner, "checkSchedule", roster)
	require.Equal(t, http.StatusNotFound, code, "the owner is past the check: %+v", body)
	planner, plannerID := shop.person("planner")
	shop.give(plannerID, "employee", map[string]any{
		"role_id": shop.customRole("Shift planner", "employee", "schedule:view", "shift:view"), "warehouse_ids": []string{shop.branch("North")},
	})
	code, body = shop.fn(planner, "checkSchedule", roster)
	require.Equal(t, http.StatusForbidden, code, "%+v", body)
}

// Whoever is held to one branch gets no company-wide figure or action from the
// finance work, and of a batch, a landed cost and a bill only what is theirs.
func TestABranchRoleStopsAtItsBranch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "Branch Limits")
	north, south := shop.branch("North"), shop.branch("South")
	desk := shop.customRole("Branch desk", "employee", "journalentry:view", "journalentry:create", "journalentry:edit",
		"taxreport:view", "taxreport:edit", "batch:view", "stocklevel:view", "landedcost:view", "landedcost:void",
		"goodsreceipt:view", "invoice:view", "invoice:create", "invoice:edit", "report:view")
	held, heldID := shop.person("held")
	shop.give(heldID, "employee", map[string]any{"role_id": desk, "warehouse_ids": []string{north}})
	free, freeID := shop.person("free")
	shop.give(freeID, "employee", map[string]any{"role_id": desk})

	today, id := time.Now().UTC().Format(time.DateOnly), uuid.NewString()
	for name, body := range map[string]map[string]any{
		"getOpeningBalances":     {},
		"saveOpeningBalances":    {},
		"discardOpeningBalances": {},
		"postOpeningBalances":    {},
		"reverseOpeningBalances": {"reason": "x"},
		"getUnsettledCardSales":  {"from": today, "to": today},
		"settleCardClearing":     {},
		"getBankSignOff":         {"account_id": id},
		"completeBankSignOff":    {"account_id": id},
		"reopenBankSignOff":      {"id": id, "reason": "x"},
		"payTaxReturn":           {"tax_report_id": id},
		"reverseTaxPayment":      {"id": id, "reason": "x"},
		"reopenTaxReport":        {"id": id, "reason": "x"},
		"getBankReconciliation":  {"account_id": id},
		"getFinanceMetrics":      {},
	} {
		code, out := shop.fn(held, name, body)
		require.Equal(t, http.StatusForbidden, code, "%s: %+v", name, out)
		require.Contains(t, asJSON(t, out), "whole company", name)
		code, out = shop.fn(free, name, body)
		require.NotEqual(t, http.StatusForbidden, code, "%s with the same role and no branch: %+v", name, out)
		require.Less(t, code, http.StatusInternalServerError, "%s: %+v", name, out)
	}

	customer := shop.insert("customers", map[string]any{"full_name": "Cafe", "email": "cafe@example.com"})
	code, out := shop.fn(free, "getCustomerStatement", map[string]any{"customer_id": customer})
	require.Equal(t, http.StatusOK, code, "%+v", out)
	code, out = shop.fn(held, "getCustomerStatement", map[string]any{"customer_id": customer})
	require.Equal(t, http.StatusForbidden, code, "a statement tells what other branches sold: %+v", out)

	product := shop.insert("products", map[string]any{"name": "Milk", "sku": "MLK", "is_active": true, "track_inventory": true})
	batch := shop.insert("batches", map[string]any{"batch_number": "B1", "product_id": product, "quantity": 12, "status": "active"})
	receipts := map[string]string{}
	for branch, quantity := range map[string]int{north: 5, south: 7} {
		shop.insert("batch_stock", map[string]any{"batch_id": batch, "warehouse_id": branch, "quantity": quantity})
		receipts[branch] = shop.insert("goods_receipts", map[string]any{"receipt_number": "GR-" + branch[:6], "warehouse_id": branch, "status": "received", "supplier_name": "Supplier of " + branch})
		moved := shop.insert("stock_movements", map[string]any{
			"product_id": product, "warehouse_id": branch, "movement_type": "goods_receipt", "quantity": quantity,
			"reference_type": "GoodsReceipt", "reference_id": receipts[branch], "moved_at": time.Now(),
		})
		shop.insert("stock_movement_batches", map[string]any{"stock_movement_id": moved, "batch_id": batch, "quantity": quantity})
	}
	for name, body := range map[string]map[string]any{"getBatchTrace": {"batch_id": batch}, "listBatchStock": {"batch_ids": []string{batch}}} {
		code, out := shop.fn(free, name, body)
		require.Equal(t, http.StatusOK, code, "%s: %+v", name, out)
		require.Contains(t, asJSON(t, out), south, name)
		code, out = shop.fn(held, name, body)
		require.Equal(t, http.StatusOK, code, "%s: %+v", name, out)
		require.Contains(t, asJSON(t, out), north, name)
		require.NotContains(t, asJSON(t, out), south, "%s shows another branch", name)
		if name == "getBatchTrace" {
			require.Zero(t, out["data"].(map[string]any)["in_transit"], "what is elsewhere is not on its way")
		}
	}

	supplier := shop.insert("vendors", map[string]any{"name": "Dairy"})
	for branch, code := range map[string]int{north: http.StatusUnprocessableEntity, south: http.StatusForbidden} {
		cost := shop.insert("landed_costs", map[string]any{"goods_receipt_id": receipts[branch], "status": "draft"})
		got, out := shop.fn(held, "reverseLandedCost", map[string]any{"id": cost, "reason": "wrong receipt"})
		require.Equal(t, code, got, "%+v", out)
		bill := shop.insert("invoices", map[string]any{"invoice_type": "purchase", "invoice_number": "B-" + branch[:6], "warehouse_id": branch, "status": "sent",
			"supplier_id": supplier, "invoice_date": time.Now(), "issued_at": time.Now(),
			"currency": "USD", "total": 5, "subtotal": 5, "amount_paid": 0, "balance_due": 5, "payment_status": "unpaid", "items": []any{}})
		for _, name := range []string{"previewSupplierCreditNote", "createSupplierCreditNote"} {
			got, out = shop.fn(held, name, map[string]any{"bill_id": bill, "reason": "damaged", "idempotency_key": uuid.NewString()})
			if branch == south {
				require.Equal(t, http.StatusForbidden, got, "%s: %+v", name, out)
			} else {
				require.NotEqual(t, http.StatusForbidden, got, "%s: %+v", name, out)
			}
		}
	}
}

// The days whose clocked time is not what is paid tell a colleague's timesheet
// and corrected hours: for whoever may open one or the other.
func TestHoursToPayAreNotInTheStaffDirectory(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "Paid Hours")
	for role, want := range map[string]int{
		"supervisor": http.StatusForbidden, "sales_rep": http.StatusForbidden, "viewer": http.StatusForbidden,
		"manager": http.StatusOK, "accountant": http.StatusOK,
	} {
		email, id := shop.person(role)
		shop.give(id, role, nil)
		code, body := shop.callIn(shop.companyID, email, http.MethodPost, "/api/v1/entities/Employee/filter", map[string]any{"filters": map[string]any{}})
		require.Equal(t, http.StatusOK, code, "%s: %+v", role, body)
		code, body = shop.fn(email, "getAttendanceNotOnTimesheet", map[string]any{"from": "2026-12-01", "to": "2026-12-20"})
		require.Equal(t, want, code, "%s: %+v", role, body)
	}
}
