//go:build integration

package http_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestSalespersonGoesThroughTheDocuments names who sold a quotation: its order
// and its invoice name them too, nobody outside the company can be named, and
// an issued invoice's salesperson is fixed.
func TestSalespersonGoesThroughTheDocuments(t *testing.T) {
	f := newTradeFixture(t, "Seller")
	bolt := f.product("bolt", 4, 50, nil)
	rep := f.create("Employee", map[string]any{"first_name": "Rana", "last_name": "Adel"})
	other := f.create("Employee", map[string]any{"first_name": "Omar", "last_name": "Fathy"})
	outsider := seedOtherCompanyEmployee(t, f)
	save := func(entity, id string, patch map[string]any) (int, map[string]any) {
		t.Helper()
		return f.save(entity, id, f.row(entity, id)["updated_at"], patch)
	}
	refused := func(step, entity, id string, patch map[string]any, want string) {
		t.Helper()
		code, out := save(entity, id, patch)
		require.True(t, code != http.StatusOK && strings.Contains(conv.AsString(out["error"]), want), "%s = %d %v, want %q", step, code, out, want)
	}

	for _, id := range []string{uuid.NewString(), outsider} {
		_, err := f.sales.Quotations().Create(f.scope, map[string]any{"customer_id": f.customer, "sales_rep_id": id, "items": []any{orderLine(bolt, 2, 10)}})
		require.ErrorContains(t, err, "employee of this company")
	}
	quote, err := f.sales.Quotations().Create(f.scope, map[string]any{"customer_id": f.customer, "sales_rep_id": rep, "items": []any{orderLine(bolt, 2, 10)}})
	f.must("quotation", err)
	quoteID := conv.AsString(quote["id"])
	for _, status := range []string{"sent", "accepted"} {
		code, out := save("Quotation", quoteID, map[string]any{"status": status})
		require.Equal(t, http.StatusOK, code, out)
	}
	order := conv.AsString(f.run("convert", "convertQuotation", map[string]any{"quotation_id": quoteID})["sales_order_id"])
	require.Equal(t, rep, f.row("SalesOrder", order)["sales_rep_id"])
	refused("an employee of another company", "SalesOrder", order, map[string]any{"sales_rep_id": outsider}, "employee of this company")
	code, out := save("SalesOrder", order, map[string]any{"status": "confirmed"})
	require.Equal(t, http.StatusOK, code, out)

	invoiceID := conv.AsString(f.run("invoice", "invoiceSalesOrder", map[string]any{"sales_order_id": order})["invoice_id"])
	require.Equal(t, rep, f.row("Invoice", invoiceID)["sales_rep_id"])

	draft, err := f.finance.Invoices().Create(f.scope, map[string]any{"customer_id": f.customer, "invoice_type": "sales", "status": "draft", "sales_rep_id": rep, "items": []any{orderLine(bolt, 1, 10)}})
	f.must("draft invoice", err)
	draftID := conv.AsString(draft["id"])
	refused("an unknown salesperson", "Invoice", draftID, map[string]any{"sales_rep_id": uuid.NewString()}, "employee of this company")
	code, out = save("Invoice", draftID, map[string]any{"sales_rep_id": other})
	require.Equal(t, http.StatusOK, code, out)
	code, out = save("Invoice", draftID, map[string]any{"status": "sent"})
	require.Equal(t, http.StatusOK, code, out)
	require.Equal(t, other, f.row("Invoice", draftID)["sales_rep_id"])
	refused("another salesperson on an issued invoice", "Invoice", draftID, map[string]any{"sales_rep_id": rep}, "sales_rep_id")

	_, err = f.finance.Invoices().Create(f.scope, map[string]any{"invoice_type": "purchase", "status": "draft", "supplier_name": "Supplier", "sales_rep_id": rep,
		"items": []any{map[string]any{"description": "Boxes", "quantity": 1, "unit_price": 10}}})
	require.ErrorContains(t, err, "only a sales invoice names a salesperson")
}

func seedOtherCompanyEmployee(t *testing.T, f *tradeFixture) string {
	t.Helper()
	company, employee := uuid.NewString(), uuid.NewString()
	_, err := f.db.Exec(f.ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Second company', 'USD')`, company, f.tenantID)
	f.must("second company", err)
	_, err = f.db.Exec(f.ctx, `INSERT INTO employees (id, tenant_id, company_id, first_name) VALUES ($1, $2, $3, 'Outsider')`, employee, f.tenantID, company)
	f.must("its employee", err)
	return employee
}

// TestTillSaleNamesItsSalesperson rings up a sale for a colleague: it keeps the
// cashier and the salesperson apart and tells commission who sold it.
func TestTillSaleNamesItsSalesperson(t *testing.T) {
	till := newTillFixture(t)
	shirt := till.product(t, "Shirt", 50)
	employee := func(first, status string, lastDay any) string {
		id := uuid.NewString()
		_, err := till.db.Exec(till.ctx, `INSERT INTO employees (id, tenant_id, company_id, first_name, last_name, employment_status, termination_date) VALUES ($1, $2, $3, $4, 'Seller', $5, $6)`,
			id, till.tenantID, till.companyID, first, status, lastDay)
		require.NoError(t, err)
		return id
	}
	seller := employee("Zeina", "active", nil)
	left := employee("Gone", "terminated", time.Now().AddDate(0, -1, 0))

	sale := till.cashSale(50, shirt)
	sale.SalesRepID = uuid.NewString()
	_, err := till.services.sales.ProcessSaleTransaction(till.scoped, sale)
	require.ErrorContains(t, err, "employee of this company")
	require.True(t, apperr.IsClientStatus(err))

	sale = till.cashSale(50, shirt)
	sale.SalesRepID = seller
	made, err := till.services.sales.ProcessSaleTransaction(till.scoped, sale)
	require.NoError(t, err)
	var cashier, rep string
	require.NoError(t, till.db.QueryRow(till.ctx, `SELECT cashier_id, sales_rep_id FROM sales WHERE id = $1`, made.SaleID).Scan(&cashier, &rep))
	require.Equal(t, seller, rep)
	require.NotEqual(t, seller, cashier)
	require.NotEmpty(t, cashier)

	again, err := till.services.sales.ProcessSaleTransaction(till.scoped, sale)
	require.NoError(t, err)
	require.Equal(t, made.SaleID, again.SaleID)
	sale.SalesRepID = ""
	_, err = till.services.sales.ProcessSaleTransaction(till.scoped, sale)
	require.Error(t, err, "the same key for a sale put down to somebody else")

	plain, err := till.services.sales.ProcessSaleTransaction(till.scoped, till.cashSale(50, shirt))
	require.NoError(t, err)
	var unnamed *string
	require.NoError(t, till.db.QueryRow(till.ctx, `SELECT sales_rep_id FROM sales WHERE id = $1`, plain.SaleID).Scan(&unnamed))
	require.Nil(t, unnamed)

	lister := till.services.sales.(*service.DefaultService)
	people, err := lister.ListSalespeople(till.scoped, struct{}{})
	require.NoError(t, err)
	has := func(list []service.Salesperson, id string) bool {
		return slices.ContainsFunc(list, func(p service.Salesperson) bool { return p.EmployeeID == id })
	}
	require.True(t, has(people, seller), "%v", people)
	require.False(t, has(people, left), "somebody who left is not offered")
	raw, err := json.Marshal(people)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "salary")

	otherTenant, otherCompany := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(till.ctx, t, till.db, otherTenant, otherCompany, "Other Tenant", "Other Co")
	people, err = lister.ListSalespeople(tenant.WithScope(till.ctx, tenant.Scope{TenantID: otherTenant, CompanyID: otherCompany, UserID: "u", Role: "tenant_admin"}), struct{}{})
	require.NoError(t, err)
	require.Empty(t, people)
}
