package repository

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LinearBits/linear-erp/internal/testutil/schemasql"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// defaultListEntityTables maps defaultListColumnsByEntity keys to backing tables.
var defaultListEntityTables = map[string]string{
	"auditlog":         "audit_logs",
	"sale":             "sales",
	"salesorder":       "sales_orders",
	"return":           "returns",
	"invoice":          "invoices",
	"quotation":        "quotations",
	"entityrevisions":  "entity_revisions",
	"role":             "roles",
	"userrole":         "user_roles",
	"user":             "workspace_members",
	"workflow":         "workflows",
	"workflowtemplate": "workflow_templates",
	"notification":     "notifications",
	"document":         "documents",
	"task":             "tasks",
	"importhistory":    "import_histories",
	"payment":          "payments",
	"customer":         "customers",
	"purchaseorder":    "purchase_orders",
	"employee":         "employees",
	"stocklevel":       "stock_levels",
}

func loadAllSchemaColumnsForTest(t *testing.T) map[string]map[string]bool {
	t.Helper()
	return schemasql.Columns(t)
}

func TestDefaultListColumns_matchBackingSchema(t *testing.T) {
	t.Parallel()

	schemaCols := loadAllSchemaColumnsForTest(t)
	var missing []string

	for entityKey, cols := range defaultListColumnsByEntity {
		table, ok := defaultListEntityTables[entityKey]
		if !ok {
			t.Errorf("defaultListEntityTables missing mapping for entity key %q", entityKey)
			continue
		}
		tableCols := schemaCols[table]
		if tableCols == nil {
			t.Fatalf("schema has no table %q for entity %q", table, entityKey)
		}
		for _, col := range cols {
			if !tableCols[col] {
				missing = append(missing, entityKey+"."+col+" missing on "+table)
			}
		}
	}

	if len(missing) > 0 {
		t.Fatalf("default list columns without backing schema columns:\n%s", strings.Join(missing, "\n"))
	}
}

func TestDefaultListColumns_roleAndUser_noLegacyPhantomColumns(t *testing.T) {
	t.Parallel()

	forbidden := map[string][]string{
		"role": {"role_type", "status"},
		"user": {"role_type"},
	}

	for entityKey, badCols := range forbidden {
		// List projections may include optional keys stripped at runtime; only fail on forbidden legacy cols above.
		for _, col := range defaultListColumnsByEntity[entityKey] {
			for _, bad := range badCols {
				if col == bad {
					t.Fatalf("%s default list includes %q (not on %s table)", entityKey, bad, entityKey)
				}
			}
		}
	}

	if !contains(defaultListColumnsByEntity["role"], "base_role_type") {
		t.Fatal("role default list should include base_role_type")
	}
}

func contains(cols []string, want string) bool {
	for _, c := range cols {
		if c == want {
			return true
		}
	}
	return false
}

func assertExcluded(t *testing.T, entityKey string, all []string, excluded ...string) {
	t.Helper()
	got := resolveListColumns(entityKey, all, nil)
	gotSet := make(map[string]struct{}, len(got))
	for _, c := range got {
		gotSet[c] = struct{}{}
	}
	for _, col := range excluded {
		if _, ok := gotSet[col]; ok {
			t.Fatalf("%s: expected %q excluded from default list projection", entityKey, col)
		}
	}
}

func assertIncluded(t *testing.T, entityKey string, all []string, required ...string) {
	t.Helper()
	got := resolveListColumns(entityKey, all, nil)
	gotSet := make(map[string]struct{}, len(got))
	for _, c := range got {
		gotSet[c] = struct{}{}
	}
	for _, col := range required {
		if _, ok := gotSet[col]; !ok {
			t.Fatalf("%s: expected %q in default list projection", entityKey, col)
		}
	}
}

func TestResolveListColumns_AuditLogDefaultExcludesMetadata(t *testing.T) {
	t.Parallel()
	all := []string{
		"id", "metadata", "changes", "permission_changes", "user_agent",
		"action", "entity_name", "created_at", "user_email",
	}
	assertExcluded(t, "auditlog", all, "metadata", "changes", "permission_changes", "user_agent")
	assertIncluded(t, "auditlog", all, "id", "action", "user_email", "created_at")
}

func TestResolveListColumns_POSCatalogRowsStayComplete(t *testing.T) {
	t.Parallel()
	assertIncluded(t, "product", []string{
		"id", "price", "tax_rate", "track_batches", "unit_of_measure", "images", "packaging",
	}, "price", "tax_rate", "track_batches", "unit_of_measure", "images", "packaging")
	assertIncluded(t, "productvariant", []string{
		"id", "product_id", "pricing_mode", "price_extra", "supplier_sku", "attributes",
	}, "product_id", "pricing_mode", "price_extra", "supplier_sku", "attributes")
}

func TestResolveListColumns_DecisionColumnsStayOnDefaultProjection(t *testing.T) {
	t.Parallel()
	assertIncluded(t, "invoice", []string{
		"id", "total", "amount_paid", "balance_due", "due_at", "status",
	}, "amount_paid", "balance_due", "due_at")
	assertIncluded(t, "customer", []string{
		"id", "account_balance", "loyalty_points", "total_points_earned",
		"total_points_redeemed", "credit_limit", "allow_credit",
	}, "loyalty_points", "total_points_earned", "total_points_redeemed",
		"credit_limit", "allow_credit")
	assertIncluded(t, "employee", []string{
		"id", "full_name", "salary", "employment_status", "status", "user_id", "badge_id",
	}, "salary", "employment_status", "user_id", "badge_id")
	assertIncluded(t, "stocklevel", []string{
		"id", "product_variant_id", "quantity", "quantity_reserved", "quantity_on_hand", "quantity_available",
	}, "product_variant_id", "quantity_on_hand", "quantity_reserved", "quantity_available")
	assertIncluded(t, "userrole", []string{
		"id", "is_active", "status", "is_default", "valid_from", "expires_at", "warehouse_ids",
	}, "status", "is_default", "valid_from", "expires_at", "warehouse_ids")
}

func TestResolveLockedListColumns_DefaultsToFullRow(t *testing.T) {
	t.Parallel()
	all := []string{"id", "tenant_id", "company_id", "currency", "request_hash", "raw_payload"}
	if got := resolveLockedListColumns(all, nil); !reflect.DeepEqual(got, all) {
		t.Fatalf("locked sale columns = %v, want full row %v", got, all)
	}
	want := []string{"id", "currency", "tenant_id", "company_id"}
	if got := resolveLockedListColumns(all, []string{"id", "currency"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("explicit locked sale columns = %v, want %v", got, want)
	}
	if got := resolveListColumns("sale", all, nil); reflect.DeepEqual(got, all) {
		t.Fatalf("ordinary sale list unexpectedly loaded full row: %v", got)
	}
}

type emptyListRows struct{}

func (emptyListRows) Close()                                       {}
func (emptyListRows) Err() error                                   { return nil }
func (emptyListRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (emptyListRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (emptyListRows) Next() bool                                   { return false }
func (emptyListRows) Scan(...any) error                            { return nil }
func (emptyListRows) Values() ([]any, error)                       { return nil, nil }
func (emptyListRows) RawValues() [][]byte                          { return nil }
func (emptyListRows) Conn() *pgx.Conn                              { return nil }
func (emptyListRows) TypeMap() *pgtype.Map                         { return pgtype.NewMap() }

type captureLockedListPool struct {
	*recordingPool
	query string
}

func (p *captureLockedListPool) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	p.query = sql
	return emptyListRows{}, nil
}

func TestListForUpdateSelectsFullSaleRowByDefault(t *testing.T) {
	pool := &captureLockedListPool{recordingPool: &recordingPool{columns: map[string]bool{
		"id": true, "tenant_id": true, "company_id": true,
	}}}
	repo := &PostgresEntityRepository{db: pool}
	table, err := repo.resolveTable("Sale")
	if err != nil {
		t.Fatal(err)
	}
	seedTestTableColumns(repo, table, "id", "tenant_id", "company_id", "currency", "request_hash")
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "manager"})
	filters := map[string]any{"id": "s1", "tenant_id": "t1", "company_id": "c1"}
	if _, _, err := repo.ListForUpdate(ctx, "Sale", filters, 1, 0); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pool.query, `"currency"`) || !strings.Contains(pool.query, `"request_hash"`) || !strings.Contains(pool.query, "FOR UPDATE") {
		t.Fatalf("locked sale query omitted full row or lock: %s", pool.query)
	}
	filters = map[string]any{"id": "s1", "tenant_id": "t1", "company_id": "c1", "__fields": []string{"id", "currency"}}
	if _, _, err := repo.ListForUpdate(ctx, "Sale", filters, 1, 0); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(pool.query, `"request_hash"`) || !strings.Contains(pool.query, `"currency"`) {
		t.Fatalf("explicit locked sale projection was ignored: %s", pool.query)
	}
	filters = map[string]any{"id": "s1", "tenant_id": "t1", "company_id": "c1", "__skip_total": true}
	if _, _, err := repo.List(ctx, "Sale", filters, 1, 0); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pool.query, `"currency"`) || strings.Contains(pool.query, `"request_hash"`) || strings.Contains(pool.query, "FOR UPDATE") {
		t.Fatalf("ordinary sale list did not use its lean projection: %s", pool.query)
	}
	filters = map[string]any{"id": "s1", "tenant_id": "t1", "company_id": "c1", "__full_row": true, "__fields": []string{"id"}}
	if _, _, err := repo.List(ctx, "Sale", filters, 1, 0); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pool.query, `"request_hash"`) || strings.Contains(pool.query, "__full_row") || strings.Contains(pool.query, "__fields") {
		t.Fatalf("full row list omitted fields or leaked the control filter: %s", pool.query)
	}
}

func TestResolveListColumns_SaleExcludesAppliedPromotions(t *testing.T) {
	t.Parallel()
	all := []string{
		"id", "invoice_number", "total", "items", "applied_promotions", "raw_payload",
		"notes", "tenant_id", "company_id", "created_at",
	}
	assertExcluded(t, "sale", all, "applied_promotions")
	assertIncluded(t, "sale", all, "id", "invoice_number", "total", "notes")
	// items and raw_payload must be included: VoidSale locks a Sale through this
	// same default projection and reads existing["items"] to restore stock and
	// existing["raw_payload"] to reverse split tenders and store-credit
	// redemptions. Dropping them here silently no-ops the void's side effects.
	assertIncluded(t, "sale", all, "items", "raw_payload")
}

// Repair 158: checkout (CreateSaleWithItems) writes sale_number and sold_at,
// not invoice_number/sale_date. A list that only selects invoice_number/sale_date
// shows a blank number/date for every sale from that write path.
func TestResolveListColumns_SaleIncludesSaleNumberAndSaleDate(t *testing.T) {
	t.Parallel()
	all := []string{
		"id", "invoice_number", "sale_number", "sale_date", "total",
		"customer_name", "tenant_id", "company_id", "created_at",
	}
	assertIncluded(t, "sale", all, "sale_number", "sale_date", "customer_name")
}

// The POS shows a "partially / fully returned" badge on listed sales from
// return_status; without the column in the lean list the badge never shows.
func TestResolveListColumns_SaleIncludesReturnStatus(t *testing.T) {
	t.Parallel()
	all := []string{"id", "tenant_id", "company_id", "status", "return_status", "request_hash"}
	assertIncluded(t, "sale", all, "return_status")
	assertExcluded(t, "sale", all, "request_hash")
}

// The POS admin display groups listed sales by cashier and the void-sale list
// has a Cashier column; without cashier_name every cashier read "Unknown".
func TestResolveListColumns_SaleIncludesCashierName(t *testing.T) {
	t.Parallel()
	all := []string{"id", "tenant_id", "company_id", "cashier_id", "cashier_name", "request_hash"}
	assertIncluded(t, "sale", all, "cashier_id", "cashier_name")
}

func TestResolveListColumns_RoleExcludesPermissions(t *testing.T) {
	t.Parallel()
	all := []string{
		"id", "role_name", "permissions", "field_permissions", "restrictions",
		"data_scope", "tenant_id", "company_id",
	}
	assertExcluded(t, "role", all, "permissions", "field_permissions", "restrictions", "data_scope")
	assertIncluded(t, "role", all, "id", "role_name")
}

// name is the label the auth module writes on a role (role_name is left
// empty), so a role list without it shows ids or "Unnamed role".
func TestResolveListColumns_RoleIncludesNameAndDescription(t *testing.T) {
	t.Parallel()
	all := []string{"id", "name", "description", "role_name", "permissions", "tenant_id", "company_id"}
	assertIncluded(t, "role", all, "name", "description")
	assertExcluded(t, "role", all, "permissions")
}

func TestResolveListColumns_WorkflowExcludesData(t *testing.T) {
	t.Parallel()
	all := []string{
		"id", "name", "data", "trigger", "enabled", "tenant_id", "company_id", "created_at",
	}
	assertExcluded(t, "workflow", all, "data")
	assertIncluded(t, "workflow", all, "id", "name", "trigger")
}

func TestResolveListColumns_UnknownEntityReturnsAll(t *testing.T) {
	t.Parallel()
	all := []string{"id", "name", "metadata"}
	got := resolveListColumns("unknownentity", all, nil)
	if len(got) != len(all) {
		t.Fatalf("expected all columns for unknown entity, got %v", got)
	}
}

func TestExtractColumnProjection(t *testing.T) {
	t.Parallel()
	filters := map[string]any{
		"__fields": []string{"action", "created_at"},
		"status":   "success",
	}
	got := extractColumnProjection(filters)
	if len(got) != 2 || got[0] != "action" {
		t.Fatalf("projection = %#v", got)
	}
	if _, ok := filters["__fields"]; ok {
		t.Fatal("__fields should be removed from filters")
	}
}

func TestCompileEntityFilterQuery_ExcludesFieldsProjectionHint(t *testing.T) {
	t.Parallel()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "t-1",
		CompanyID: "c-2",
	})
	filters := map[string]any{
		"__fields":     []string{"auth_user_id", "role_type"},
		"auth_user_id": "u1",
		"is_active":    true,
	}
	extractColumnProjection(filters)
	whereSQL, _, err := compileEntityFilterQuery(ctx, "UserRole", filters, 1)
	if err != nil {
		t.Fatalf("compileEntityFilterQuery returned error: %v", err)
	}
	if strings.Contains(whereSQL, "__fields") {
		t.Fatalf("expected __fields stripped from WHERE, got: %s", whereSQL)
	}
	if _, ok := filters["__fields"]; ok {
		t.Fatal("__fields should be removed from filters before WHERE compilation")
	}
}

func TestResolveListColumns_ExplicitProjection(t *testing.T) {
	t.Parallel()
	all := []string{"id", "name", "metadata", "tenant_id", "company_id"}
	got := resolveListColumns("product", all, []string{"name"})
	gotSet := make(map[string]struct{}, len(got))
	for _, c := range got {
		gotSet[c] = struct{}{}
	}
	for _, required := range []string{"id", "name", "tenant_id", "company_id"} {
		if _, ok := gotSet[required]; !ok {
			t.Fatalf("missing projected column %q", required)
		}
	}
	if _, ok := gotSet["metadata"]; ok {
		t.Fatal("metadata should not be in explicit projection")
	}
}
