//go:build integration

package http_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	returnsmodule "github.com/LinearBits/linear-erp/internal/modules/returns"
	salesmodule "github.com/LinearBits/linear-erp/internal/modules/sales"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// branchLimitedAuthPort allows everything to a role that sees its branches only.
type branchLimitedAuthPort struct{ permissiveIntegrationAuthPort }

func (branchLimitedAuthPort) DataScopeType(context.Context, string) string { return "locations" }

func (b *financeBooks) center(code, kind string) string {
	b.t.Helper()
	return b.create("CostCenter", map[string]any{"code": code, "name": code + " name", "kind": kind, "status": "active"})
}

// byCenter is an account's posted debit less credit per cost center ("" is
// unassigned) over the journals of a document.
func (b *financeBooks) byCenter(code, referenceID string) map[string]float64 {
	b.t.Helper()
	rows, err := b.db.Query(b.ctx, `SELECT COALESCE(tl.cost_center_id, ''), SUM(tl.debit - tl.credit)::float8
		FROM transaction_ledgers tl JOIN journals j ON j.id = tl.journal_id JOIN chart_of_accounts a ON a.id = tl.account_id
		WHERE tl.tenant_id = $1 AND a.account_code = $2 AND ($3 = '' OR j.reference_id = $3) GROUP BY 1`, b.tenantID, code, referenceID)
	b.must("ledger by cost center", err)
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var center string
		var net float64
		b.must("ledger row", rows.Scan(&center, &net))
		if net != 0 {
			out[center] = net
		}
	}
	b.must("ledger rows", rows.Err())
	return out
}

func (b *financeBooks) warehouse(name string) string {
	b.t.Helper()
	return b.create("Warehouse", map[string]any{"name": name, "code": name + "-" + uuid.NewString()[:8]})
}

func statementFigure(t *testing.T, statement any, field string) float64 {
	t.Helper()
	row, ok := statement.(map[string]any)
	require.True(t, ok, "no statement in %v", statement)
	return amount(row, field)
}

// Income and costs are booked to the cost center chosen by hand, else the
// warehouse's or the department's, and the split adds up to the company's
// profit and loss whatever was left unassigned.
func TestProfitAndLossSplitsByCostCenter(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	city, kiosk, fair := b.center("CITY", "branch"), b.center("KIOSK", "branch"), b.center("FAIR", "project")
	customer := b.create("Customer", map[string]any{"full_name": "Center Customer"})
	supplier := b.create("Vendor", map[string]any{"name": "Center Supplier"})
	main := b.warehouse("Main")

	b.issue("2025-01-10", 1000, map[string]any{"customer_id": customer})
	before := b.mustCall("setCostCenterDefault", map[string]any{"source_type": "warehouse", "source_id": main, "cost_center_id": city})
	if list, _ := before["defaults"].([]any); len(list) != 1 {
		t.Fatalf("defaults = %v, want the warehouse's", before)
	}
	shipped := b.issue("2025-01-11", 200, map[string]any{"customer_id": customer, "warehouse_id": main})
	chosen := b.issue("2025-01-12", 300, map[string]any{"customer_id": customer, "warehouse_id": main, "cost_center_id": fair})
	require.Equal(t, map[string]float64{city: -200}, b.byCenter("4000", shipped), "an invoice takes its warehouse's")
	require.Equal(t, city, crud.Stringify(b.get("Invoice", shipped)["cost_center_id"]), "and keeps it")
	require.Equal(t, map[string]float64{fair: -300}, b.byCenter("4000", chosen), "a chosen one is kept")

	bill, err := b.fin.Invoices().Create(b.ctx, map[string]any{
		"invoice_type": "purchase", "supplier_id": supplier, "status": "sent", "invoice_date": "2025-01-13", "cost_center_id": city,
		"items": []any{
			map[string]any{"description": "Rent of the kiosk", "quantity": 1, "unit_price": 40, "cost_center_id": kiosk},
			map[string]any{"description": "Cleaning", "quantity": 1, "unit_price": 60},
		},
	})
	b.must("bill", err)
	billID := crud.Stringify(bill["id"])
	require.Equal(t, map[string]float64{kiosk: 40, city: 60}, b.byCenter("6900", billID), "each bill line goes to its own cost center, else the bill's")

	department := b.create("Department", map[string]any{"name": "Kiosk team", "cost_center": "kiosk"})
	clerk := b.create("Employee", map[string]any{"full_name": "Kiosk Clerk", "department_id": department, "employment_status": "active"})
	require.NotEmpty(t, clerk)
	paid := b.mustCall("recordPaidExpense", map[string]any{"amount": 25, "category": "supplies", "description": "Fair banner", "expense_date": "2025-01-14",
		"payment_method": "bank_transfer", "cost_center_id": fair, "idempotency_key": uuid.NewString()})
	require.NotEmpty(t, paid)

	window := map[string]any{"date_from": "2025-01-01", "date_to": "2025-01-31"}
	split := b.mustCall("getProfitLossByCostCenter", window)
	company := b.mustCall("getProfitLoss", window)
	columns := map[string]any{}
	sum := map[string]float64{}
	add := func(statement any) {
		for _, f := range []string{"total_revenue", "total_cogs", "total_expenses", "net_profit"} {
			sum[f] += statementFigure(t, statement, f)
		}
	}
	for _, c := range split["columns"].([]any) {
		column := c.(map[string]any)
		columns[crud.Stringify(column["cost_center_id"])] = column["statement"]
		add(column["statement"])
	}
	add(split["unassigned"])
	for f, got := range sum {
		if want := amount(company, f); !sameMoney(got, want) || !sameMoney(statementFigure(t, split["total"], f), want) {
			t.Fatalf("%s: the columns add up to %v and the total says %v, want the company's %v", f, got, statementFigure(t, split["total"], f), want)
		}
	}
	for center, want := range map[string][2]float64{city: {200, 60}, kiosk: {0, 40}, fair: {300, 25}} {
		revenue := statementFigure(t, columns[center], "total_revenue")
		cost := statementFigure(t, columns[center], "total_cogs") + statementFigure(t, columns[center], "total_expenses")
		if !sameMoney(revenue, want[0]) || !sameMoney(cost, want[1]) {
			t.Fatalf("cost center %s earned %v and cost %v, want %v", center, revenue, cost, want)
		}
	}
	if got := statementFigure(t, split["unassigned"], "total_revenue"); !sameMoney(got, 1000) {
		t.Fatalf("unassigned income = %v, want what was issued before any cost center", got)
	}

	limited := newFinanceBooks(t, branchLimitedAuthPort{})
	if _, err := limited.call(limited.ctx, "getProfitLossByCostCenter", window); !apperr.IsForbidden(err) {
		t.Fatalf("a role limited to a branch reads the company's profit = %v, want refused", err)
	}
}

// Undoing a document takes it off the cost center it was booked to, also when
// the defaults changed since, and what was unassigned stays so.
func TestReversalsKeepTheCostCenter(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	city, kiosk := b.center("CITY", "branch"), b.center("KIOSK", "branch")
	customer := b.create("Customer", map[string]any{"full_name": "Undo Customer"})
	main := b.warehouse("Main")
	early := b.issue("2025-02-01", 70, map[string]any{"customer_id": customer, "warehouse_id": main})
	b.mustCall("setCostCenterDefault", map[string]any{"source_type": "warehouse", "source_id": main, "cost_center_id": city})
	inv := b.issue("2025-02-02", 100, map[string]any{"customer_id": customer, "warehouse_id": main})
	credited := b.issue("2025-02-03", 50, map[string]any{"customer_id": customer, "warehouse_id": main})
	b.mustCall("setCostCenterDefault", map[string]any{"source_type": "warehouse", "source_id": main, "cost_center_id": kiosk})

	for _, id := range []string{early, inv} {
		_, err := b.fin.Invoices().Update(b.ctx, id, map[string]any{"status": "cancelled"})
		b.must("cancel invoice", err)
		require.Empty(t, b.byCenter("4000", id), "a cancelled invoice leaves nothing on any cost center")
	}
	note := b.issue("2025-02-04", 50, map[string]any{"invoice_type": "credit_note", "customer_id": customer, "warehouse_id": main, "credited_invoice_id": credited})
	require.Equal(t, city, crud.Stringify(b.get("Invoice", note)["cost_center_id"]), "a credit note goes where the invoice went")

	bank, rent := b.account("1010"), b.account("6100")
	journal, err := b.fin.Journals().Create(b.ctx, map[string]any{"journal_date": "2025-02-05", "description": "Rent split", "status": "draft", "entries": []any{
		map[string]any{"account_id": rent, "debit": 30, "cost_center_id": city},
		map[string]any{"account_id": rent, "debit": 20, "cost_center_id": kiosk},
		map[string]any{"account_id": bank, "credit": 50},
	}})
	b.must("draft journal", err)
	journalID := crud.Stringify(journal["id"])
	b.mustCall("postJournal", map[string]any{"journal_id": journalID})
	require.Equal(t, map[string]float64{city: 30, kiosk: 20}, b.byCenter("6100", ""))
	b.mustCall("reverseJournal", map[string]any{"journal_id": journalID, "reason": "wrong month"})
	require.Empty(t, b.byCenter("6100", ""), "the reversal takes each part off its own cost center")
}

// Posted lines never move: a cost center is refused when it is not the
// company's or not in use, a closed one keeps what it has, and no other tenant
// sees or uses it.
func TestCostCentersAreGuarded(t *testing.T) {
	b := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	other := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	city := b.center("CITY", "branch")
	theirs := other.center("CITY", "branch")
	customer := b.create("Customer", map[string]any{"full_name": "Guard Customer"})
	main := b.warehouse("Main")
	b.mustCall("setCostCenterDefault", map[string]any{"source_type": "warehouse", "source_id": main, "cost_center_id": city})

	line := func(center string) map[string]any {
		return map[string]any{"journal_date": "2025-03-01", "description": "Guard", "status": "draft", "entries": []any{
			map[string]any{"account_id": b.account("6100"), "debit": 5, "cost_center_id": center},
			map[string]any{"account_id": b.account("1010"), "credit": 5},
		}}
	}
	if _, err := b.fin.Invoices().Create(b.ctx, map[string]any{"customer_id": customer, "status": "draft", "invoice_date": "2025-03-01", "cost_center_id": theirs,
		"items": []any{map[string]any{"description": "x", "quantity": 1, "unit_price": 1}}}); !apperr.IsClientStatus(err) {
		t.Fatalf("an invoice in another company's cost center = %v, want refused", err)
	}
	for name, req := range map[string]map[string]any{
		"their cost center": {"source_type": "warehouse", "source_id": main, "cost_center_id": theirs},
		"their warehouse":   {"source_type": "warehouse", "source_id": other.warehouse("Theirs"), "cost_center_id": city},
		"no such source":    {"source_type": "customer", "source_id": customer, "cost_center_id": city},
	} {
		if _, err := b.call(b.ctx, "setCostCenterDefault", req); !apperr.IsClientStatus(err) {
			t.Fatalf("booking %s = %v, want refused", name, err)
		}
	}
	if got, _ := other.mustCall("getCostCenterDefaults", nil)["defaults"].([]any); len(got) != 0 {
		t.Fatalf("another tenant sees %v", got)
	}
	b.onlyTenantRows("cost_center_defaults", other.tenantID)

	inv := b.issue("2025-03-02", 10, map[string]any{"customer_id": customer, "warehouse_id": main})
	if _, err := b.db.Exec(b.ctx, `UPDATE transaction_ledgers SET cost_center_id = NULL WHERE tenant_id = $1`, b.tenantID); err == nil {
		t.Fatal("a posted line was moved to another cost center")
	}
	if _, err := b.fin.Invoices().Update(b.ctx, inv, map[string]any{"cost_center_id": nil}); !apperr.IsClientStatus(err) {
		t.Fatalf("changing the cost center of an issued invoice = %v, want refused", err)
	}

	_, err := b.crud.Update(b.ctx, "CostCenter", city, map[string]any{"status": "inactive"})
	b.must("close the cost center", err)
	created, err := b.fin.Journals().Create(b.ctx, line(city))
	if err == nil {
		_, err = b.call(b.ctx, "postJournal", map[string]any{"journal_id": created["id"]})
	}
	if !apperr.IsClientStatus(err) {
		t.Fatalf("posting by hand to a closed cost center = %v, want refused", err)
	}
	late := b.issue("2025-03-03", 10, map[string]any{"customer_id": customer, "warehouse_id": main})
	require.Equal(t, map[string]float64{"": -10}, b.byCenter("4000", late), "a closed default leaves the posting unassigned")
	b.mustCall("setCostCenterDefault", map[string]any{"source_type": "warehouse", "source_id": main, "cost_center_id": ""})
	if got, _ := b.mustCall("getCostCenterDefaults", nil)["defaults"].([]any); len(got) != 0 {
		t.Fatalf("cleared default = %v", got)
	}
}

// A sale is booked to its till's cost center, and its return comes off it.
func TestTillSaleAndReturnTakeTheTillsCostCenter(t *testing.T) {
	till := newTillFixture(t)
	center := uuid.NewString()
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := till.db.Exec(till.ctx, q, args...)
		require.NoError(t, err)
	}
	exec(`INSERT INTO cost_centers (id, tenant_id, company_id, code, name, kind, status) VALUES ($1, $2, $3, $4, 'Till branch', 'branch', 'active')`, center, till.tenantID, till.companyID, "T-"+center[:8])
	exec(`INSERT INTO cost_center_defaults (tenant_id, company_id, source_type, source_id, cost_center_id) VALUES ($1, $2, 'register', $3, $4)`, till.tenantID, till.companyID, till.register, center)
	t.Cleanup(func() {
		_, _ = till.db.Exec(context.Background(), `DELETE FROM cost_center_defaults WHERE tenant_id = $1`, till.tenantID)
	})
	product := till.product(t, "Centered", 12)
	sale, err := till.services.sales.ProcessSaleTransaction(till.scoped, till.cashSale(12, product))
	require.NoError(t, err)
	lines := func(key string) (assigned, unassigned int) {
		t.Helper()
		require.NoError(t, till.db.QueryRow(till.ctx, `SELECT COUNT(*) FILTER (WHERE l.cost_center_id = $3), COUNT(*) FILTER (WHERE l.cost_center_id IS NULL)
			FROM transaction_ledgers l JOIN journals j ON j.id = l.journal_id WHERE j.tenant_id = $1 AND j.dedupe_key LIKE $2`,
			till.tenantID, key, center).Scan(&assigned, &unassigned))
		return assigned, unassigned
	}
	if in, out := lines("sale:" + sale.SaleID); in == 0 || out != 0 {
		t.Fatalf("sale lines in the till's cost center = %d, outside = %d", in, out)
	}
	deps := till.services.deps
	deps.Registry.Register(plugincaps.CapSalesLookup, salesmodule.NewSalesLookupPort(till.services.crud, till.db))
	deps.Registry.Register(plugincaps.CapSalesPolicy, salesmodule.NewPolicyPort())
	deps.Registry.Register(plugincaps.CapPOSSessionOps, &returnCashOps{})
	deps.Registry.Register(plugincaps.CapReturnsProcess, returnsmodule.NewReturnsProcessPort(deps))
	returner := till.services.sales.(interface {
		ProcessReturn(context.Context, salesservice.ProcessReturnRequest) (*salesservice.ProcessReturnResponse, error)
	})
	giveBack := func(saleID string) string {
		t.Helper()
		back, err := returner.ProcessReturn(till.scoped, salesservice.ProcessReturnRequest{
			SaleID: saleID, RegisterID: till.register, SessionID: till.session, RefundMethod: "cash", IdempotencyKey: uuid.NewString(),
			Items: []salesservice.ProcessReturnItem{{ProductID: product, Quantity: 1}},
		})
		require.NoError(t, err)
		return back.ReturnID
	}
	if in, out := lines("%" + giveBack(sale.SaleID)); in == 0 || out != 0 {
		t.Fatalf("return lines in the till's cost center = %d, outside = %d", in, out)
	}

	// The till belongs to another branch by the time the goods come back.
	before, err := till.services.sales.ProcessSaleTransaction(till.scoped, till.cashSale(12, product))
	require.NoError(t, err)
	moved := uuid.NewString()
	exec(`INSERT INTO cost_centers (id, tenant_id, company_id, code, name, kind, status) VALUES ($1, $2, $3, $4, 'New branch', 'branch', 'active')`, moved, till.tenantID, till.companyID, "N-"+moved[:8])
	exec(`UPDATE cost_center_defaults SET cost_center_id = $2 WHERE tenant_id = $1`, till.tenantID, moved)
	if in, out := lines("%" + giveBack(before.SaleID)); in == 0 || out != 0 {
		t.Fatalf("after the till moved, return lines in the sale's cost center = %d, outside = %d", in, out)
	}
	exec(`DELETE FROM cost_center_defaults WHERE tenant_id = $1`, till.tenantID)
	unassigned, err := till.services.sales.ProcessSaleTransaction(till.scoped, till.cashSale(12, product))
	require.NoError(t, err)
	exec(`INSERT INTO cost_center_defaults (tenant_id, company_id, source_type, source_id, cost_center_id) VALUES ($1, $2, 'register', $3, $4)`, till.tenantID, till.companyID, till.register, center)
	if in, out := lines("%" + giveBack(unassigned.SaleID)); in != 0 || out == 0 {
		t.Fatalf("a sale booked to no cost center came off one: %d lines, %d outside", in, out)
	}
}

// Payroll costs go to the cost centers of the employees' departments, the
// liabilities stay whole, and reversing the run takes each part back.
func TestPayrollSplitsByDepartmentCostCenter(t *testing.T) {
	f := newPayrollFlow(t)
	t.Cleanup(func() {
		for _, table := range []string{"departments", "cost_centers"} {
			_, _ = f.db.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, f.tenantID)
		}
	})
	center := func(code string) string {
		id := uuid.NewString()
		f.exec(`INSERT INTO cost_centers (id, tenant_id, company_id, code, name, kind, status) VALUES ($1, $2, $3, $4, $4, 'department', 'active')`, id, f.tenantID, f.companyID, code)
		return id
	}
	department := func(name, code string) string {
		id := uuid.NewString()
		f.exec(`INSERT INTO departments (id, tenant_id, company_id, name, cost_center) VALUES ($1, $2, $3, $4, NULLIF($5, ''))`, id, f.tenantID, f.companyID, name, code)
		return id
	}
	kitchen, counter := center("KITCHEN"), center("COUNTER")
	cooks, waiters, office := department("Cooks", "kitchen"), department("Waiters", "COUNTER"), department("Office", "")
	for _, e := range []struct {
		name, department string
		pay              float64
	}{{"Cook", cooks, 3000}, {"Baker", cooks, 1000.5}, {"Waiter", waiters, 2000}, {"Clerk", office, 500}} {
		f.employee(e.name, map[string]any{"salary": e.pay, "department_id": e.department})
	}
	run := f.run(map[string]any{"period_start": "2026-06-01", "period_end": "2026-06-30"})
	f.call(flowApprover, "approvePayrollRun", map[string]any{"payroll_run_id": run["id"]})
	byCenter := func(keys ...string) map[string]float64 {
		t.Helper()
		rows, err := f.db.Query(f.ctx, `SELECT COALESCE(l.cost_center_id, ''), SUM(l.debit - l.credit)::float8 FROM transaction_ledgers l JOIN journals j ON j.id = l.journal_id
			JOIN chart_of_accounts a ON a.id = l.account_id WHERE j.company_id = $1 AND j.dedupe_key = ANY($2) AND a.account_type = 'expense' GROUP BY 1`, f.companyID, keys)
		require.NoError(t, err)
		defer rows.Close()
		out := map[string]float64{}
		for rows.Next() {
			var id string
			var net float64
			require.NoError(t, rows.Scan(&id, &net))
			if net != 0 {
				out[id] = net
			}
		}
		require.NoError(t, rows.Err())
		return out
	}
	accrual := "payroll-run:" + crud.Stringify(run["id"])
	require.Equal(t, map[string]float64{kitchen: 4000.5, counter: 2000, "": 500}, byCenter(accrual))
	f.journal(accrual)

	f.exec(`UPDATE departments SET cost_center = 'COUNTER' WHERE id = $1`, cooks)
	f.call(flowApprover, "reversePayrollRun", map[string]any{"payroll_run_id": run["id"], "reason": "wrong rates", "reversal_date": "2026-06-30"})
	reversal := "payroll-run-reversal:" + crud.Stringify(run["id"])
	require.NotEmpty(t, byCenter(reversal))
	require.Empty(t, byCenter(accrual, reversal), "each part comes off the cost center it was booked to")
}
