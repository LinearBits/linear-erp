//go:build integration

package service

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	entityrepo "github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// Reports run on Postgres as specified: periods and months follow the
// company's calendar, defaults leave out what should not count, another
// tenant's records never do, and every field of every dataset is a real
// column the repository can list, group, add up and filter.
func TestReports_OnPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	entitywire.ManifestEntities([]pluginkit.Manifest{
		pluginkit.New("dashboard_report_it").Title("Dashboard report IT").
			Entity("sale", "sales").
			Entity("invoice", "invoices").
			Entity("payment", "payments").
			Entity("purchaseorder", "purchase_orders").
			Entity("expense", "expenses").
			Entity("stockmovement", "stock_movements").
			Entity("customer", "customers").
			Entity("product", "products").
			Entity("stocklevel", "stock_levels").
			Entity("vendor", "vendors").
			Entity("category", "categories").
			Entity("brand", "brands").
			Entity("warehouse", "warehouses").
			EntityWithPolicy("company", "companies", pluginkit.FlagTenantScoped).
			Build(),
	})
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	otherTenant, otherCompany := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Report Tenant", "Report Co")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, otherTenant, otherCompany, "Other Tenant", "Other Co")
	t.Cleanup(func() {
		for _, table := range []string{"sales", "registers", "purchase_orders", "vendors", "expenses", "products", "categories"} {
			_, _ = pool.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = ANY($1)`, []string{tenantID, otherTenant})
		}
	})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seed: %v\n%s", err, sql)
		}
	}
	exec(`UPDATE companies SET timezone = 'Africa/Cairo' WHERE id = $1`, companyID)
	for tenantOf, company := range map[string]string{tenantID: companyID, otherTenant: otherCompany} {
		exec(`INSERT INTO registers (id, tenant_id, company_id, name) VALUES ($1, $2, $1, 'Till')`, company, tenantOf)
	}
	sale := func(tenantOf, company, at string, total float64, currency, status, cashier string) {
		t.Helper()
		exec(`INSERT INTO sales (id, tenant_id, company_id, register_id, currency, status, total, sale_date, created_at, cashier_name, voided, voided_at)
			VALUES ($1, $2, $3, $3, $4, $5, $6, $7::timestamptz, $7::timestamptz, $8, $5 = 'voided', CASE WHEN $5 = 'voided' THEN $7::timestamptz END)`,
			uuid.NewString(), tenantOf, company, currency, status, total, at, cashier)
	}
	// 22:30 UTC on 31 January is already 1 February in Cairo.
	sale(tenantID, companyID, "2026-01-31T22:30:00Z", 100, "USD", "completed", "Mona")
	sale(tenantID, companyID, "2026-02-10T10:00:00Z", 50, "USD", "completed", "Mona")
	sale(tenantID, companyID, "2026-02-11T10:00:00Z", 30, "USD", "partially_refunded", "Omar")
	sale(tenantID, companyID, "2026-02-12T10:00:00Z", 999, "USD", "voided", "Omar")
	sale(tenantID, companyID, "2026-03-05T10:00:00Z", 20, "EUR", "completed", "Omar")
	sale(otherTenant, otherCompany, "2026-02-10T10:00:00Z", 5000, "USD", "completed", "Mona")

	vendorID := uuid.NewString()
	exec(`INSERT INTO vendors (id, tenant_id, company_id, name, currency) VALUES ($1, $2, $3, 'Nile Paper', 'USD')`, vendorID, tenantID, companyID)
	exec(`INSERT INTO purchase_orders (id, tenant_id, company_id, supplier_id, status, total, currency) VALUES ($1, $2, $3, $4, 'approved', 640, 'USD')`,
		uuid.NewString(), tenantID, companyID, vendorID)

	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	svc := NewReportService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(entityrepo.NewPostgresEntityRepository(pool)), Registry: reg, DB: pool,
	}))
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "u1", Role: "admin"})
	run := func(t *testing.T, spec types.ReportSpec) types.ReportResult {
		t.Helper()
		out, err := svc.RunReport(scoped, spec)
		if err != nil {
			t.Fatalf("report %+v: %v", spec, err)
		}
		return out
	}
	sumAndCount := []types.ReportSpecMeasure{{Agg: "sum", Field: "total"}, {Agg: "count"}}

	t.Run("months and periods follow the company calendar", func(t *testing.T) {
		got := run(t, types.ReportSpec{
			Dataset:  "sales",
			Columns:  []types.ReportSpecColumn{{Field: "sale_date", Bucket: "month"}},
			Measures: sumAndCount,
			DateFrom: "2026-02-01", DateTo: "2026-03-31",
		})
		if len(got.Rows) != 2 {
			t.Fatalf("rows = %+v, want February and March", got.Rows)
		}
		feb, mar := got.Rows[0], got.Rows[1]
		if feb["sale_date"] != "2026-02-01" || feb["sum_total"] != 180.0 || feb["count"] != 3.0 {
			t.Errorf("February = %+v, want 180 over 3 sales (the 31 January 22:30 UTC sale is a February sale in Cairo; the voided one does not count)", feb)
		}
		if mar["sale_date"] != "2026-03-01" || mar["sum_total"] != 20.0 || mar["count"] != 1.0 {
			t.Errorf("March = %+v", mar)
		}
		if got.Totals["sum_total"] != 200.0 || got.Totals["count"] != 4.0 || got.Truncated {
			t.Errorf("totals = %+v, truncated %v", got.Totals, got.Truncated)
		}
		if !slices.ContainsFunc(got.Notes, func(n string) bool { return strings.Contains(n, "more than one currency (EUR, USD)") }) {
			t.Errorf("notes = %q, want the mixed-currency warning", got.Notes)
		}
	})

	t.Run("a cut list is the top of the whole and says so", func(t *testing.T) {
		got := run(t, types.ReportSpec{
			Dataset: "sales", Columns: []types.ReportSpecColumn{{Field: "cashier_name"}},
			Measures: sumAndCount, Sort: []types.ReportSpecSort{{By: "sum_total", Desc: true}}, Limit: 1,
		})
		if len(got.Rows) != 1 || got.Rows[0]["cashier_name"] != "Mona" || got.Rows[0]["sum_total"] != 150.0 || !got.Truncated {
			t.Errorf("rows = %+v, truncated %v; want Mona's 150 and a cut", got.Rows, got.Truncated)
		}
		if got.Totals["sum_total"] != 200.0 {
			t.Errorf("totals = %+v, want every cashier's sales", got.Totals)
		}
	})

	t.Run("a list filters text as typed", func(t *testing.T) {
		got := run(t, types.ReportSpec{
			Dataset: "sales", Columns: []types.ReportSpecColumn{{Field: "cashier_name"}, {Field: "total"}, {Field: "sale_date"}},
			Filters: []types.ReportSpecFilter{{Field: "status", Op: "eq", Value: "VOIDED"}},
		})
		if len(got.Rows) != 1 || got.Rows[0]["total"] != 999.0 || got.Rows[0]["sale_date"] != "2026-02-12" || len(got.Notes) != 0 {
			t.Errorf("rows = %+v, notes %q; want the one voided sale", got.Rows, got.Notes)
		}
	})

	t.Run("field values are the caller's tenant's", func(t *testing.T) {
		got, err := svc.ListReportFieldValues(scoped, types.ReportFieldValuesRequest{Dataset: "sales", Field: "status"})
		if err != nil {
			t.Fatal(err)
		}
		counts := map[any]int64{}
		for _, v := range got.Values {
			counts[v.Value] = v.Count
		}
		if counts["completed"] != 3 || counts["partially_refunded"] != 1 || counts["voided"] != 1 || len(counts) != 3 {
			t.Errorf("values = %+v", got.Values)
		}
	})

	t.Run("an id is shown as the record it points to", func(t *testing.T) {
		got := run(t, types.ReportSpec{
			Dataset: "purchase_orders", Columns: []types.ReportSpecColumn{{Field: "supplier_id"}},
			Measures: []types.ReportSpecMeasure{{Agg: "sum", Field: "total"}},
		})
		if len(got.Rows) != 1 || got.Rows[0]["supplier_id"] != "Nile Paper" || got.Rows[0]["supplier_id__id"] != vendorID || got.Rows[0]["sum_total"] != 640.0 {
			t.Errorf("rows = %+v", got.Rows)
		}
	})

	t.Run("every field of every dataset is usable", func(t *testing.T) {
		for _, d := range reportDatasets {
			var plain []types.ReportSpecColumn
			var measures []types.ReportSpecMeasure
			var filters []types.ReportSpecFilter
			for _, f := range d.fields {
				plain = append(plain, types.ReportSpecColumn{Field: f.name})
				switch f.kind {
				case reportNumber, reportMoney:
					measures = append(measures, types.ReportSpecMeasure{Agg: "sum", Field: f.name}, types.ReportSpecMeasure{Agg: "max", Field: f.name})
					filters = append(filters, types.ReportSpecFilter{Field: f.name, Op: "gte", Value: "0"})
				case reportDate:
					run(t, types.ReportSpec{
						Dataset: d.key, Columns: []types.ReportSpecColumn{{Field: f.name, Bucket: "quarter"}},
						Measures: []types.ReportSpecMeasure{{Agg: "count"}}, DateField: f.name, DateFrom: "2026-01-01",
					})
				case reportBoolean:
					filters = append(filters, types.ReportSpecFilter{Field: f.name, Op: "eq", Value: "true"})
				default:
					op := "ne"
					if f.refEntity != "" {
						op = "eq"
					}
					filters = append(filters, types.ReportSpecFilter{Field: f.name, Op: op, Value: "x"})
					// A field that differs on every record lists no values; any other does.
					if _, err := svc.ListReportFieldValues(scoped, types.ReportFieldValuesRequest{Dataset: d.key, Field: f.name}); (err != nil) != f.unique {
						t.Errorf("%s.%s values: err = %v, unique field %v", d.key, f.name, err, f.unique)
					}
				}
			}
			for columns := range slices.Chunk(plain, reportMaxColumns) {
				run(t, types.ReportSpec{Dataset: d.key, Columns: columns})
			}
			for chunk := range slices.Chunk(measures, reportMaxMeasures) {
				run(t, types.ReportSpec{Dataset: d.key, Measures: chunk})
			}
			for chunk := range slices.Chunk(filters, reportMaxFilters) {
				run(t, types.ReportSpec{Dataset: d.key, Measures: []types.ReportSpecMeasure{{Agg: "count"}}, Filters: chunk})
			}
		}
	})

	t.Run("a product is found by its category", func(t *testing.T) {
		category, other := uuid.NewString(), uuid.NewString()
		exec(`INSERT INTO categories (id, tenant_id, company_id, name) VALUES ($1, $3, $4, 'Paper'), ($2, $3, $4, 'Ink')`, category, other, tenantID, companyID)
		exec(`INSERT INTO products (id, tenant_id, company_id, name, sku, price, category_id) VALUES
			($1, $3, $4, 'A4 ream', 'RPT-A4', 5, $5), ($2, $3, $4, 'Black ink', 'RPT-INK', 9, $6)`,
			uuid.NewString(), uuid.NewString(), tenantID, companyID, category, other)
		got := run(t, types.ReportSpec{
			Dataset: "products", Columns: []types.ReportSpecColumn{{Field: "name"}, {Field: "category_id"}},
			Filters: []types.ReportSpecFilter{{Field: "category_id", Op: "eq", Value: category}},
		})
		if len(got.Rows) != 1 || got.Rows[0]["name"] != "A4 ream" || got.Rows[0]["category_id"] != "Paper" {
			t.Errorf("rows = %+v, want the one product of the category, with the category named", got.Rows)
		}
	})

	t.Run("an own-records filter lands on the column the table keeps its owner in", func(t *testing.T) {
		exec(`INSERT INTO expenses (id, tenant_id, company_id, category, description, amount, status, expense_date, created_by_id) VALUES
			($1, $3, $4, 'Travel', 'Mine', 40, 'approved', '2026-02-01T00:00:00Z', 'u-own'),
			($2, $3, $4, 'Travel', 'Theirs', 5, 'approved', '2026-03-01T03:00:00Z', 'u-other')`,
			uuid.NewString(), uuid.NewString(), tenantID, companyID)
		// Expenses have no created_by column: the scope names it all the same.
		reader := crud.NewCRUDPort(entityrepo.NewPostgresEntityRepository(pool)).(plugincaps.ReportReader)
		rows, err := reader.QueryReport(scoped, "Expense", plugincaps.ReportQuery{
			Aggregations: []plugincaps.AggregationOption{{Type: "count", Alias: "count"}, {Field: "amount", Type: "sum", Alias: "sum_amount"}},
			Filters:      map[string]any{"created_by": "u-own"},
		})
		if err != nil || len(rows) != 1 || rows[0]["count"] != 1.0 || rows[0]["sum_amount"] != 40.0 {
			t.Errorf("rows = %+v, err = %v; want the caller's one expense", rows, err)
		}
	})

	t.Run("a date entered as a calendar date is that date west of Greenwich", func(t *testing.T) {
		exec(`UPDATE companies SET timezone = 'America/New_York' WHERE id = $1`, companyID)
		// 1 February was picked on a calendar (stored as midnight UTC): it is
		// 31 January in New York as a moment, and must still count as February.
		// 03:00 UTC on 1 March is a moment: 28 February, 22:00, in New York.
		got := run(t, types.ReportSpec{
			Dataset:  "expenses",
			Columns:  []types.ReportSpecColumn{{Field: "expense_date", Bucket: "month"}},
			Measures: []types.ReportSpecMeasure{{Agg: "sum", Field: "amount"}, {Agg: "count"}},
			DateFrom: "2026-02-01", DateTo: "2026-02-28",
		})
		if len(got.Rows) != 1 || got.Rows[0]["expense_date"] != "2026-02-01" || got.Rows[0]["sum_amount"] != 45.0 || got.Rows[0]["count"] != 2.0 {
			t.Errorf("rows = %+v, want February with both expenses (45)", got.Rows)
		}
		listed := run(t, types.ReportSpec{
			Dataset: "expenses", Columns: []types.ReportSpecColumn{{Field: "description"}, {Field: "expense_date"}},
			Filters: []types.ReportSpecFilter{{Field: "expense_date", Op: "eq", Value: "2026-02-01"}},
		})
		if len(listed.Rows) != 1 || listed.Rows[0]["description"] != "Mine" || listed.Rows[0]["expense_date"] != "2026-02-01" {
			t.Errorf("listed = %+v, want the expense dated 1 February, shown as 1 February", listed.Rows)
		}
	})
}
