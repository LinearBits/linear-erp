//go:build integration

package http_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	financerepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	salesrepo "github.com/LinearBits/linear-erp/internal/modules/sales/repository"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestDocumentMetricsMatchRecordOwnershipIntegration(t *testing.T) {
	ctx := context.Background()
	db := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := testutil.SeedDefaultFlowTenantAndCompany(ctx, t, db)
	finance := financerepo.NewRepository(db)
	sales := salesrepo.NewRepository(db)
	companyCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, Role: "manager", UserID: uuid.NewString()})
	beforeInvoices, err := finance.AggregateInvoiceMetrics(companyCtx, tenantID, companyID, "sales")
	if err != nil {
		t.Fatal(err)
	}
	beforeOrders, err := sales.AggregateSalesOrderMetrics(companyCtx, tenantID, companyID)
	if err != nil {
		t.Fatal(err)
	}
	owner, other := uuid.NewString(), uuid.NewString()
	roleIDs := []string{uuid.NewString(), uuid.NewString()}
	previousLoader := authcore.GetRolePolicyLoaderForInvalidation()
	authcore.SetRolePolicyLoader(authcore.NewRolePolicyLoader(authcore.NewPoolDBTX(db)))
	t.Cleanup(func() { authcore.SetRolePolicyLoader(previousLoader) })
	customers := []string{uuid.NewString(), uuid.NewString()}
	ids := []string{uuid.NewString(), uuid.NewString(), uuid.NewString()}
	t.Cleanup(func() {
		_, _ = db.Exec(ctx, `DELETE FROM invoices WHERE id = ANY($1)`, ids)
		_, _ = db.Exec(ctx, `DELETE FROM sales_orders WHERE id = ANY($1)`, ids)
		_, _ = db.Exec(ctx, `DELETE FROM customers WHERE id = ANY($1)`, customers)
		_, _ = db.Exec(ctx, `DELETE FROM roles WHERE id = ANY($1)`, roleIDs)
	})
	for i, id := range roleIDs {
		dataScope := "own"
		if i == 1 {
			dataScope = "company"
		}
		if _, err := db.Exec(ctx, `INSERT INTO roles (id,tenant_id,name,base_role_type,data_scope) VALUES ($1,$2,$1,'viewer',jsonb_build_object('type',$3::text))`, id, tenantID, dataScope); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range customers {
		if _, err := db.Exec(ctx, `INSERT INTO customers (id,tenant_id,company_id,full_name) VALUES ($1,$2,$3,'Metrics scope fixture')`, id, tenantID, companyID); err != nil {
			t.Fatal(err)
		}
	}
	for i, id := range ids {
		userID, customerID, amount := owner, customers[0], 100
		deleted := i == 2
		if i == 1 {
			userID, customerID, amount = other, customers[1], 200
		}
		if _, err := db.Exec(ctx, `INSERT INTO invoices (id,tenant_id,company_id,invoice_number,invoice_type,status,total,amount_paid,balance_due,currency,created_by,customer_id,deleted_at)
			VALUES ($1,$2,$3,$1,'sales','paid',$4,$4,0,'USD',$5,$6,CASE WHEN $7 THEN NOW() ELSE NULL END)`, id, tenantID, companyID, amount, userID, customerID, deleted); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, `INSERT INTO sales_orders (id,tenant_id,company_id,order_number,status,total,created_by,customer_id,customer_name,deleted_at,raw_payload)
			VALUES ($1,$2,$3,$1,'confirmed',$4,$5,$6,'Metrics scope fixture',CASE WHEN $7 THEN NOW() ELSE NULL END,'{"currency":"USD"}'::jsonb)`, id, tenantID, companyID, amount, userID, customerID, deleted); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, role, userID, customerID, roleID string
		invoiceCount, orderCount               int64
		invoiceAmount, orderAmount             float64
	}{
		{"own", "sales_rep", owner, "", "", 1, 1, 100, 100},
		{"missing principal", "sales_rep", "", "", "", 0, 0, 0, 0},
		{"customer", "customer", owner, customers[0], "", 1, 1, 100, 100},
		{"company", "manager", owner, "", "", beforeInvoices.TotalCount + 2, beforeOrders.TotalCount + 2, beforeInvoices.TotalAmount + 300, beforeOrders.TotalAmount + 300},
		{"admin", "tenant_admin", owner, "", "", beforeInvoices.TotalCount + 2, beforeOrders.TotalCount + 2, beforeInvoices.TotalAmount + 300, beforeOrders.TotalAmount + 300},
		{"resolved own manager", "manager", owner, "", roleIDs[0], 1, 1, 100, 100},
		{"resolved company salesrep", "sales_rep", owner, "", roleIDs[1], beforeInvoices.TotalCount + 2, beforeOrders.TotalCount + 2, beforeInvoices.TotalAmount + 300, beforeOrders.TotalAmount + 300},
	} {
		t.Run(tc.name, func(t *testing.T) {
			readCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, Role: tc.role, RoleID: tc.roleID, UserID: tc.userID, CustomerID: tc.customerID})
			invoices, err := finance.AggregateInvoiceMetrics(readCtx, tenantID, companyID, "sales")
			if err != nil {
				t.Fatal(err)
			}
			orders, err := sales.AggregateSalesOrderMetrics(readCtx, tenantID, companyID)
			if err != nil {
				t.Fatal(err)
			}
			if invoices.TotalCount != tc.invoiceCount || invoices.TotalAmount != tc.invoiceAmount || orders.TotalCount != tc.orderCount || orders.TotalAmount != tc.orderAmount {
				t.Fatalf("invoice metrics=%+v, order metrics=%+v; expected counts %d/%d and amounts %g/%g", invoices, orders, tc.invoiceCount, tc.orderCount, tc.invoiceAmount, tc.orderAmount)
			}
			if tc.name == "own" && (invoices.AmountsByCurrency["USD"] != 100 || orders.AmountsByCurrency["USD"] != 100) {
				t.Fatalf("own currency totals leaked another owner's value: invoices=%v, orders=%v", invoices.AmountsByCurrency, orders.AmountsByCurrency)
			}
			if tc.invoiceCount == 1 && (invoices.PaidCount != 1 || invoices.OpenCount != 0 || orders.PositiveCount != 1 || orders.PendingCount != 0) {
				t.Fatalf("scoped status counts leaked another record: invoices=%+v orders=%+v", invoices, orders)
			}
		})
	}
}

func TestQuotationMetricsExcludeArchivedAndHonorCustomerIntegration(t *testing.T) {
	ctx := context.Background()
	db := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := testutil.SeedDefaultFlowTenantAndCompany(ctx, t, db)
	policy := entitypolicy.GetBehavior("Quotation")
	entitypolicy.Register("Quotation", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true, Archivable: true})
	t.Cleanup(func() {
		entitypolicy.Unregister("Quotation")
		entitypolicy.Register("Quotation", policy)
	})
	sales := salesrepo.NewRepository(db)
	companyCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, Role: "manager", UserID: uuid.NewString()})
	before, err := sales.AggregateQuotationMetrics(companyCtx, tenantID, companyID)
	if err != nil {
		t.Fatal(err)
	}
	customers := []string{uuid.NewString(), uuid.NewString()}
	ids := []string{uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()}
	t.Cleanup(func() {
		_, _ = db.Exec(ctx, `DELETE FROM quotations WHERE id = ANY($1)`, ids)
		_, _ = db.Exec(ctx, `DELETE FROM customers WHERE id = ANY($1)`, customers)
	})
	for _, id := range customers {
		if _, err := db.Exec(ctx, `INSERT INTO customers (id,tenant_id,company_id,full_name) VALUES ($1,$2,$3,'Quotation metrics fixture')`, id, tenantID, companyID); err != nil {
			t.Fatal(err)
		}
	}
	for i, id := range ids {
		customerID, amount := customers[0], 60
		if i == 1 {
			customerID, amount = customers[1], 140
		}
		if _, err := db.Exec(ctx, `INSERT INTO quotations (id,tenant_id,company_id,quotation_number,status,total,currency,customer_id,customer_name,archived,deleted_at,raw_payload)
			VALUES ($1,$2,$3,$1,'accepted',$4,'USD',$5,'Quotation metrics fixture',$6,CASE WHEN $7 THEN NOW() ELSE NULL END,'{"currency":"USD"}'::jsonb)`, id, tenantID, companyID, amount, customerID, i == 2, i == 3); err != nil {
			t.Fatal(err)
		}
	}
	for _, role := range []string{"manager", "sales_rep"} {
		readCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, Role: role, UserID: uuid.NewString()})
		got, err := sales.AggregateQuotationMetrics(readCtx, tenantID, companyID)
		if err != nil {
			t.Fatal(err)
		}
		if got.TotalCount != before.TotalCount+2 || got.PositiveCount != before.PositiveCount+2 || got.PendingCount != before.PendingCount || got.TotalAmount != before.TotalAmount+200 || got.AmountsByCurrency["USD"] != before.AmountsByCurrency["USD"]+200 {
			t.Fatalf("%s quotation metrics=%+v; baseline=%+v", role, got, before)
		}
	}
	customerCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, Role: "customer", UserID: uuid.NewString(), CustomerID: customers[0]})
	got, err := sales.AggregateQuotationMetrics(customerCtx, tenantID, companyID)
	if err != nil {
		t.Fatal(err)
	}
	if got.TotalCount != 0 || got.PositiveCount != 0 || got.PendingCount != 0 || got.TotalAmount != 0 || len(got.AmountsByCurrency) != 0 {
		t.Fatalf("customer quotation metrics=%+v", got)
	}
}
