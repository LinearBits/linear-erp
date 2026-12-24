//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	catalogservice "github.com/LinearBits/linear-erp/internal/modules/catalog/service"
	catalogtypes "github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	exportservice "github.com/LinearBits/linear-erp/internal/modules/export/service"
	systemservice "github.com/LinearBits/linear-erp/internal/modules/system/service"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

var (
	customFieldOwner   = tenant.Scope{UserID: "it-owner", Role: "tenant_admin"}
	customFieldManager = tenant.Scope{UserID: "it-company-admin", Role: "company_admin"}
	customFieldCashier = tenant.Scope{UserID: "it-cashier", Role: "cashier"}
	customFieldSales   = tenant.Scope{UserID: "it-sales", Role: "sales_rep"}
)

// customFieldsIT is entityRolesIT with the functions that manage a company's
// own fields.
type customFieldsIT struct {
	*entityRolesIT
	functions http.Handler
}

func newCustomFieldsIT(ctx context.Context, t *testing.T) *customFieldsIT {
	t.Helper()
	f := &customFieldsIT{entityRolesIT: newEntityRolesIT(ctx, t)}
	t.Cleanup(func() {
		for _, table := range []string{"custom_field_definitions", "customers", "products", "entity_revisions", "audit_logs"} {
			_, _ = f.db.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, f.tenantID)
		}
	})
	registry := functions.NewRegistry()
	systemservice.RegisterCustomFieldFunctions(registry, f.db, authztest.RealAuthorizationPort())
	handler, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
		Repo: repository.NewPostgresEntityRepository(f.db), Registry: registry, Authz: authztest.RealAuthorizationPort(),
	})
	if err != nil {
		t.Fatal(err)
	}
	f.functions = handler.Routes()
	return f
}

func (f *customFieldsIT) call(t *testing.T, caller tenant.Scope, name string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	caller.TenantID, caller.CompanyID = f.tenantID, f.companyID
	return doEntityPostIT(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := platformhttp.WithClaimsForTest(tenant.WithScope(r.Context(), caller),
			&platformauth.Claims{UserID: caller.UserID, TenantID: caller.TenantID, Role: caller.Role})
		f.functions.ServeHTTP(w, r.WithContext(c))
	}), "/"+name, body)
}

func dataOf[T any](t *testing.T, resp *httptest.ResponseRecorder) T {
	t.Helper()
	if resp.Code != http.StatusOK && resp.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", resp.Code, resp.Body.String())
	}
	var out struct {
		Data T `json:"data"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out.Data
}

func (f *customFieldsIT) add(t *testing.T, entity, label string, kind customfields.Type, more map[string]any) customfields.Field {
	t.Helper()
	body := map[string]any{"entity": entity, "label": label, "type": kind}
	for k, v := range more {
		body[k] = v
	}
	return dataOf[customfields.Field](t, f.call(t, customFieldOwner, "saveCustomField", body))
}

func (f *customFieldsIT) create(t *testing.T, caller tenant.Scope, name string, values map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	body := map[string]any{"full_name": name}
	if values != nil {
		body["custom_fields"] = values
	}
	return f.post(t, caller, "/Customer", body)
}

func (f *customFieldsIT) patch(t *testing.T, caller tenant.Scope, id string, values map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	return f.post(t, caller, "/Customer/bulk-update", map[string]any{
		"items": []map[string]any{{"id": id, "custom_fields": values}},
	})
}

func (f *customFieldsIT) stored(ctx context.Context, t *testing.T, id string) string {
	t.Helper()
	var raw string
	if err := f.db.QueryRow(ctx, `SELECT custom_fields::text FROM customers WHERE id = $1`, id).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	return raw
}

func (f *customFieldsIT) list(filters map[string]any, sort string) map[string]any {
	return map[string]any{
		"filters": filters, "sort": sort, "fields": []string{"full_name", "custom_fields"},
		"response_mode": "paginated", "count_mode": "exact", "page": 1, "size": 50,
	}
}

func customersFound(rows []map[string]any) string {
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = fmt.Sprint(row["full_name"])
	}
	return strings.Join(names, ",")
}

func TestCustomFieldsOnEveryWriteAndListIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	f := newCustomFieldsIT(ctx, t)
	area := f.add(t, "Customer", "Delivery area", customfields.Choice, map[string]any{"options": []string{"North", "South", "East"}, "required": true})
	f.add(t, "Customer", "Floor", customfields.Number, nil)
	f.add(t, "Customer", "Customer since", customfields.Date, nil)
	f.add(t, "Customer", "VIP", customfields.YesNo, nil)
	note := f.add(t, "Customer", "Gate code", customfields.Text, nil)
	if area.Key != "delivery_area" || note.Key != "gate_code" || note.Position != 4 {
		t.Fatalf("saved %+v and %+v", area, note)
	}

	create := func(name string, values map[string]any) string {
		return fmt.Sprint(dataOf[map[string]any](t, f.create(t, customFieldManager, name, values))["id"])
	}
	amal := create("Amal", map[string]any{"delivery_area": "north", "floor": 3, "customer_since": "2024-05-01", "vip": true, "gate_code": "12% off"})
	create("Basel", map[string]any{"delivery_area": "South", "floor": 12.5, "customer_since": "2026-01-15", "vip": false})
	create("Carol", nil) // made by something that knows no custom fields
	created := f.post(t, customFieldManager, "/Customer/bulk-create", map[string]any{"items": []map[string]any{
		{"full_name": "Dina", "custom_fields": map[string]any{"delivery_area": "East", "floor": "2"}},
	}})
	if created.Code != http.StatusOK {
		t.Fatalf("bulk create: %d %s", created.Code, created.Body.String())
	}
	if got := f.stored(ctx, t, amal); got != `{"vip": true, "floor": 3, "gate_code": "12% off", "delivery_area": "North", "customer_since": "2024-05-01"}` {
		t.Fatalf("stored %s", got)
	}

	for name, values := range map[string]map[string]any{
		"a field that is not there": {"delivery_area": "North", "shoe_size": 42},
		"another choice":            {"delivery_area": "West"},
		"text for a number":         {"delivery_area": "North", "floor": "high"},
		"a required field left out": {"floor": 1},
	} {
		if resp := f.create(t, customFieldManager, "Refused", values); resp.Code != http.StatusUnprocessableEntity && resp.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, resp.Code, resp.Body.String())
		}
	}

	for name, tc := range map[string]struct {
		filters map[string]any
		sort    string
		want    string
	}{
		"a choice":            {map[string]any{"custom_fields.delivery_area": "North"}, "full_name", "Amal"},
		"several choices":     {map[string]any{"custom_fields.delivery_area": map[string]any{"$in": []string{"South", "East"}}}, "full_name", "Basel,Dina"},
		"at least a number":   {map[string]any{"custom_fields.floor": map[string]any{"$gte": 3}}, "full_name", "Amal,Basel"},
		"between two dates":   {map[string]any{"custom_fields.customer_since": map[string]any{"$gte": "2025-01-01", "$lte": "2026-12-31"}}, "full_name", "Basel"},
		"no":                  {map[string]any{"custom_fields.vip": false}, "full_name", "Basel"},
		"part of a text":      {map[string]any{"custom_fields.gate_code": map[string]any{"$contains": "% OFF"}}, "full_name", "Amal"},
		"without a value":     {map[string]any{"custom_fields.delivery_area": nil}, "full_name", "Carol"},
		"with another filter": {map[string]any{"custom_fields.floor": map[string]any{"$lt": 10}, "status": "active"}, "full_name", "Amal,Dina"},
		"largest first":       {map[string]any{}, "-custom_fields.floor", "Basel,Amal,Dina,Carol"},
		"smallest first":      {map[string]any{}, "custom_fields.floor", "Dina,Amal,Basel,Carol"},
	} {
		rows, total := f.page(t, customFieldManager, "/Customer/list", f.list(tc.filters, tc.sort))
		if got := customersFound(rows); got != tc.want || total != len(rows) {
			t.Errorf("%s: found %s (total %d), want %s", name, got, total, tc.want)
		}
	}
	for name, filters := range map[string]map[string]any{
		"unknown field": {"custom_fields.shoe_size": 42},
		"SQL as a key":  {"custom_fields.x' = '' OR '1'='1": "x"},
		"as a path":     {"custom_fields->>'delivery_area') OR (1=1": "x"},
	} {
		if resp := f.post(t, customFieldManager, "/Customer/list", f.list(filters, "full_name")); resp.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, resp.Code, resp.Body.String())
		}
	}
	if resp := f.post(t, customFieldManager, "/Customer/list", f.list(nil, "custom_fields.floor)--")); resp.Code != http.StatusBadRequest {
		t.Errorf("SQL as a sort key: %d", resp.Code)
	}

	// Two people fill in different fields at the same time: both stay.
	var wg sync.WaitGroup
	for _, values := range []map[string]any{{"floor": 7}, {"gate_code": "B2"}} {
		wg.Go(func() {
			if resp := f.patch(t, customFieldManager, amal, values); resp.Code != http.StatusOK {
				t.Errorf("patch %v: %d %s", values, resp.Code, resp.Body.String())
			}
		})
	}
	wg.Wait()
	if resp := f.patch(t, customFieldManager, amal, map[string]any{"vip": nil}); resp.Code != http.StatusOK {
		t.Fatalf("empty a field: %d %s", resp.Code, resp.Body.String())
	}
	if got := f.stored(ctx, t, amal); got != `{"floor": 7, "gate_code": "B2", "delivery_area": "North", "customer_since": "2024-05-01"}` {
		t.Fatalf("stored %s", got)
	}
	if resp := f.patch(t, customFieldManager, amal, map[string]any{"delivery_area": ""}); resp.Code == http.StatusOK {
		t.Fatal("a required field was emptied")
	}

	// A retired field keeps its values but takes, filters and lists no more.
	dataOf[customfields.Field](t, f.call(t, customFieldOwner, "retireCustomField", map[string]any{"id": note.ID, "retired": true}))
	if resp := f.patch(t, customFieldManager, amal, map[string]any{"gate_code": "C3"}); resp.Code == http.StatusOK {
		t.Fatal("a retired field took a value")
	}
	if resp := f.post(t, customFieldManager, "/Customer/list", f.list(map[string]any{"custom_fields.gate_code": "B2"}, "")); resp.Code != http.StatusBadRequest {
		t.Fatalf("filter on a retired field: %d", resp.Code)
	}
	if resp := f.patch(t, customFieldManager, amal, map[string]any{"floor": 8}); resp.Code != http.StatusOK {
		t.Fatalf("patch beside a retired field: %d %s", resp.Code, resp.Body.String())
	}
	if got := f.stored(ctx, t, amal); !strings.Contains(got, `"gate_code": "B2"`) {
		t.Fatalf("a retired field lost its value: %s", got)
	}
	dataOf[customfields.Field](t, f.call(t, customFieldOwner, "retireCustomField", map[string]any{"id": note.ID, "retired": false}))
	if rows, _ := f.page(t, customFieldManager, "/Customer/list", f.list(map[string]any{"custom_fields.gate_code": "b2"}, "")); customersFound(rows) != "Amal" {
		t.Fatalf("a field brought back found %s", customersFound(rows))
	}
}

func TestCustomFieldsFollowRoleRulesIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	f := newCustomFieldsIT(ctx, t)
	f.systemRole(ctx, t, "sales_rep", `{"type":"company"}`,
		`{"customer":{"custom_fields.risk":false},"customer:edit":{"custom_fields.area":false}}`)
	f.add(t, "Customer", "Risk", customfields.Text, map[string]any{"required": true})
	f.add(t, "Customer", "Area", customfields.Text, nil)
	f.add(t, "Customer", "Floor", customfields.Number, nil)
	id := fmt.Sprint(dataOf[map[string]any](t, f.create(t, customFieldManager, "Amal", map[string]any{"risk": "late payer", "area": "North", "floor": 1}))["id"])

	rows, _ := f.page(t, customFieldSales, "/Customer/list", f.list(nil, "full_name"))
	if len(rows) != 1 || fmt.Sprint(rows[0]["custom_fields"]) != "map[area:North floor:1]" {
		t.Fatalf("a sales rep reads %v", rows)
	}
	if resp := f.post(t, customFieldSales, "/Customer/list", f.list(map[string]any{"custom_fields.risk": "late payer"}, "")); resp.Code != http.StatusForbidden {
		t.Fatalf("a sales rep filtering a hidden field: %d %s", resp.Code, resp.Body.String())
	}
	if resp := f.patch(t, customFieldSales, id, map[string]any{"risk": "none", "area": "South", "floor": 2}); resp.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", resp.Code, resp.Body.String())
	}
	if got := f.stored(ctx, t, id); got != `{"area": "North", "risk": "late payer", "floor": 2}` {
		t.Fatalf("a sales rep wrote %s", got)
	}
	// A required field the role does not show cannot stop them.
	if resp := f.create(t, customFieldSales, "Basel", map[string]any{"floor": 3}); resp.Code != http.StatusOK && resp.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", resp.Code, resp.Body.String())
	}

	// Their screens are not told the name of a field they do not see.
	var labels []string
	for _, field := range dataOf[systemservice.CustomFieldsResponse](t, f.call(t, customFieldSales, "listCustomFields", map[string]any{"include_retired": true})).Fields {
		labels = append(labels, field.Label)
	}
	if !slices.Equal(labels, []string{"Area", "Floor"}) {
		t.Fatalf("a sales rep is told of the fields %v", labels)
	}

	// A customer in the portal reads their record without the staff's notes.
	row := platformauth.StripReadRestrictedFields(
		tenant.WithScope(ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: "it-portal", Role: "customer", CustomerID: id}),
		"Customer", map[string]any{"id": id, "full_name": "Amal", "custom_fields": map[string]any{"risk": "late payer"}},
	)
	if _, leaked := row["custom_fields"]; leaked || row["full_name"] != "Amal" {
		t.Fatalf("a portal customer reads %v", row)
	}
}

func TestCustomFieldDefinitionsIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	f := newCustomFieldsIT(ctx, t)
	field := map[string]any{"entity": "Project", "label": "Site", "type": "text"}
	if resp := f.call(t, customFieldCashier, "saveCustomField", field); resp.Code != http.StatusForbidden {
		t.Fatalf("a cashier added a field: %d %s", resp.Code, resp.Body.String())
	}
	everywhere := map[string]any{"entity": "Project", "label": "Client PO", "type": "text", "all_companies": true}
	if resp := f.call(t, customFieldManager, "saveCustomField", everywhere); resp.Code != http.StatusForbidden {
		t.Fatalf("a company admin added a field for every company: %d %s", resp.Code, resp.Body.String())
	}

	// Two people adding the same field at once: one gets it.
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() { codes[i] = f.call(t, customFieldManager, "saveCustomField", field).Code })
	}
	wg.Wait()
	slices.Sort(codes)
	if !slices.Equal(codes, []int{http.StatusOK, http.StatusConflict}) {
		t.Fatalf("adding a field twice at once: %v", codes)
	}

	shared := dataOf[customfields.Field](t, f.call(t, customFieldOwner, "saveCustomField", everywhere))
	if shared.CompanyID != "" {
		t.Fatalf("a field for every company belongs to %q", shared.CompanyID)
	}
	if resp := f.call(t, customFieldManager, "retireCustomField", map[string]any{"id": shared.ID, "retired": true}); resp.Code != http.StatusForbidden {
		t.Fatalf("a company admin retired every company's field: %d", resp.Code)
	}
	// What a field holds is settled when it is added.
	changed := dataOf[customfields.Field](t, f.call(t, customFieldOwner, "saveCustomField",
		map[string]any{"id": shared.ID, "entity": "Customer", "label": "Client order", "type": "number", "required": true}))
	if changed.Entity != "Project" || changed.Type != customfields.Text || changed.Key != "client_po" || changed.Label != "Client order" || !changed.Required {
		t.Fatalf("changed to %+v", changed)
	}
	listed := dataOf[systemservice.CustomFieldsResponse](t, f.call(t, customFieldManager, "listCustomFields", map[string]any{"entity": "project"}))
	if len(listed.Fields) != 2 || listed.Fields[0].Label != "Site" {
		t.Fatalf("listed %+v", listed.Fields)
	}
	ordered := dataOf[systemservice.CustomFieldsResponse](t, f.call(t, customFieldOwner, "orderCustomFields",
		map[string]any{"entity": "Project", "ids": []string{shared.ID, listed.Fields[0].ID}}))
	if ordered.Fields[0].ID != shared.ID || ordered.Fields[1].Position != 1 {
		t.Fatalf("ordered %+v", ordered.Fields)
	}
	if got := dataOf[systemservice.CustomFieldsResponse](t, f.call(t, customFieldCashier, "listCustomFields", map[string]any{})); len(got.Fields) != 0 {
		t.Fatalf("a cashier, who opens no project, is told of %+v", got.Fields)
	}
	var audited int
	if err := f.db.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE tenant_id = $1 AND entity_type = 'CustomField'`, f.tenantID).Scan(&audited); err != nil || audited != 4 {
		t.Fatalf("%d audit rows, %v", audited, err)
	}

	// Another company of the workspace has the shared field, not this one's.
	// Another workspace has neither, also past the function's own filter.
	other := tenant.WithScope(ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: uuid.NewString()})
	fields, err := customfields.Load(other, f.db, "Project")
	if err != nil || len(fields) != 1 || fields[0].ID != shared.ID {
		t.Fatalf("another company reads %+v, %v", fields, err)
	}
	stranger := tenant.WithScope(ctx, tenant.Scope{TenantID: uuid.NewString(), CompanyID: f.companyID, UserID: "x", Role: "tenant_admin"})
	var seen int
	pool := testutil.OpenIntegrationRLSDBPool(t, ctx)
	if err := pool.QueryRow(stranger, `SELECT count(*) FROM custom_field_definitions`).Scan(&seen); err != nil || seen != 0 {
		t.Fatalf("another tenant sees %d definitions, %v", seen, err)
	}
	mine := tenant.WithScope(ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: "x", Role: "tenant_admin"})
	if err := pool.QueryRow(mine, `SELECT count(*) FROM custom_field_definitions`).Scan(&seen); err != nil || seen != 2 {
		t.Fatalf("the tenant itself sees %d definitions, %v", seen, err)
	}
}

// A field every company has gets its place after the fields of all of them, so
// in a company with fewer fields there is a gap before it. An administrator of
// that company still puts the company's own fields in order around it.
func TestCompanyAdminOrdersOwnFieldsAroundSharedOnesIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	f := newCustomFieldsIT(ctx, t)
	second := uuid.NewString()
	if _, err := f.db.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Second', 'USD')`, second, f.tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = f.db.Exec(context.Background(), `DELETE FROM custom_field_definitions WHERE tenant_id = $1`, f.tenantID)
		_, _ = f.db.Exec(context.Background(), `DELETE FROM companies WHERE id = $1`, second)
	})
	for i := range 3 {
		if _, err := f.db.Exec(ctx, `INSERT INTO custom_field_definitions (id, tenant_id, company_id, entity_type, field_key, label, field_type, position)
			VALUES ($1, $2, $3, 'Project', 'other_' || $4::int, 'Other ' || $4::int, 'text', $4::int)`, uuid.NewString(), f.tenantID, second, i); err != nil {
			t.Fatal(err)
		}
	}
	shared := f.add(t, "Project", "Client PO", customfields.Text, map[string]any{"all_companies": true})
	site, lead := f.add(t, "Project", "Site", customfields.Text, nil), f.add(t, "Project", "Lead", customfields.Text, nil)
	for _, want := range [][]string{{shared.ID, lead.ID, site.ID}, {lead.ID, shared.ID, site.ID}} {
		dataOf[systemservice.CustomFieldsResponse](t, f.call(t, customFieldManager, "orderCustomFields", map[string]any{"entity": "Project", "ids": want}))
		var got []string
		for _, field := range dataOf[systemservice.CustomFieldsResponse](t, f.call(t, customFieldManager, "listCustomFields", map[string]any{"entity": "Project"})).Fields {
			got = append(got, field.ID)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("ordered %v, want %v", got, want)
		}
	}
	extra := f.add(t, "Project", "Budget code", customfields.Text, map[string]any{"all_companies": true})
	if resp := f.call(t, customFieldManager, "orderCustomFields", map[string]any{"entity": "Project", "ids": []string{extra.ID, shared.ID}}); resp.Code != http.StatusForbidden {
		t.Fatalf("a company admin moved a field every company has: %d %s", resp.Code, resp.Body.String())
	}
}

func TestCustomFieldsReachEveryRecordTypeIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	f := newCustomFieldsIT(ctx, t)
	repo := repository.NewPostgresEntityRepository(f.db)
	scope := tenant.WithScope(ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: "it-owner", Role: "tenant_admin"})
	for _, entity := range customfields.Records() {
		f.add(t, entity, "Reference", customfields.Text, nil)
		if _, _, err := repo.List(scope, entity, map[string]any{"custom_fields.reference": "R1"}, 1, 0); err != nil {
			t.Errorf("list %s by its field: %v", entity, err)
		}
		if n, err := repo.UpdateMany(scope, entity, []string{uuid.NewString()}, map[string]any{"custom_fields": map[string]any{"reference": "R1"}}); err != nil || n != 0 {
			t.Errorf("update many of %s: %d, %v", entity, n, err)
		}
		if _, err := repo.UpdateMany(scope, entity, []string{uuid.NewString()}, map[string]any{"custom_fields": map[string]any{"other": "R1"}}); err == nil {
			t.Errorf("update many of %s stored a field that is not there", entity)
		}
	}
	if _, _, err := repo.List(scope, "Warehouse", map[string]any{"custom_fields.reference": "R1"}, 1, 0); err == nil {
		t.Error("a record without fields of its own was filtered by one")
	}
	if _, err := repo.Create(scope, "Warehouse", map[string]any{"custom_fields": map[string]any{"reference": "R1"}}); err == nil {
		t.Error("a record without fields of its own stored one")
	}
}

func TestRestoringARevisionRestoresCustomFieldsIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	f := newCustomFieldsIT(ctx, t)
	f.add(t, "Vendor", "Rep", customfields.Text, nil)
	f.add(t, "Vendor", "Lead", customfields.Number, nil)
	port := crud.NewCRUDPort(repository.NewPostgresEntityRepository(f.db))
	cfg := crud.EntityConfigFor("Vendor", "vendors")
	cfg.EnableRevision = true
	svc := crud.NewCRUDServiceFromDeps(cfg, httpTestDeps(port))
	scope := tenant.WithScope(ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: "it-owner", Role: "tenant_admin"})
	t.Cleanup(func() { _, _ = f.db.Exec(context.Background(), `DELETE FROM vendors WHERE tenant_id = $1`, f.tenantID) })
	row, err := svc.Create(scope, map[string]any{"name": "Delta", "custom_fields": map[string]any{"rep": "Omar"}})
	if err != nil {
		t.Fatal(err)
	}
	id := fmt.Sprint(row["id"])
	if _, err := svc.Update(scope, id, map[string]any{"custom_fields": map[string]any{"rep": "Huda", "lead": 5}}); err != nil {
		t.Fatal(err)
	}
	revisions, _, err := svc.ListRevisions(scope, map[string]any{"entity_id": id}, 5, 0)
	if err != nil || len(revisions) != 1 {
		t.Fatalf("%d revisions, %v", len(revisions), err)
	}
	row, err = svc.Rollback(scope, revisions[0].ID)
	if err != nil || fmt.Sprint(row["custom_fields"]) != "map[rep:Omar]" {
		t.Fatalf("restored to %v, %v", row["custom_fields"], err)
	}
}

func TestCustomFieldsInProductImportBulkUpdateAndExportIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	f := newCustomFieldsIT(ctx, t)
	f.add(t, "Product", "Shelf", customfields.Text, map[string]any{"required": true})
	f.add(t, "Product", "Grade", customfields.Choice, map[string]any{"options": []string{"A", "B"}})
	origin := f.add(t, "Product", "Origin", customfields.Text, nil)
	deps := httpTestDepsWith(crud.NewCRUDPort(repository.NewPostgresEntityRepository(f.db)),
		pluginkit.ServiceDeps{Config: testutil.Config(), TxMgr: typedrepo.NewTxManager(f.db), DB: f.db})
	catalog := catalogservice.NewService(deps)
	scope := tenant.WithScope(ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: "it-owner", Role: "tenant_admin"})
	t.Cleanup(func() {
		_, _ = f.db.Exec(context.Background(), `DELETE FROM price_histories WHERE tenant_id = $1`, f.tenantID)
	})
	send := func(dryRun bool, items ...catalogtypes.ProductImportItem) []catalogtypes.ProductImportRowOutcome {
		t.Helper()
		result, err := catalog.ImportProducts(scope, catalogtypes.ImportProductsRequest{DryRun: dryRun, Products: items})
		if err != nil {
			t.Fatal(err)
		}
		return result.Rows
	}
	rows := []catalogtypes.ProductImportItem{
		{Name: "Mug", SKU: "IT-MUG", CustomFields: map[string]any{"shelf": "B-12", "grade": "a", "origin": "Egypt"}},
		{Name: "Cup", SKU: "IT-CUP"},
		{Name: "Jar", SKU: "IT-JAR", CustomFields: map[string]any{"shelf": "B-13", "grade": "C"}},
	}
	for _, dryRun := range []bool{true, false} {
		got := send(dryRun, rows...)
		if got[0].Action != "create" || got[1].Error != "Shelf is required" || got[2].Error != "Grade must be one of: A, B" {
			t.Fatalf("import (dry run %t): %+v", dryRun, got)
		}
	}
	// The same file again changes only what its row names.
	if got := send(false, catalogtypes.ProductImportItem{Name: "Mug", SKU: "IT-MUG", CustomFields: map[string]any{"grade": "B"}}); got[0].Action != "update" {
		t.Fatalf("import again: %+v", got)
	}
	var id, stored string
	read := func() string {
		t.Helper()
		if err := f.db.QueryRow(ctx, `SELECT id, custom_fields::text FROM products WHERE tenant_id = $1`, f.tenantID).Scan(&id, &stored); err != nil {
			t.Fatal(err)
		}
		return stored
	}
	if read() != `{"grade": "B", "shelf": "B-12", "origin": "Egypt"}` {
		t.Fatalf("imported %s", stored)
	}

	bulk := func(values map[string]any) *catalogtypes.BulkUpdateResponse {
		t.Helper()
		out, err := catalog.BulkUpdateProducts(scope, []catalogtypes.BulkProductUpdateRow{{ID: id, Data: map[string]any{"custom_fields": values}}})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if out := bulk(map[string]any{"grade": "Z"}); out.Updated != 0 || len(out.Errors) != 1 || !strings.Contains(out.Errors[0], "Grade must be one of") {
		t.Fatalf("bulk update with another choice: %+v", out)
	}
	if out := bulk(map[string]any{"grade": nil, "shelf": "C-1"}); out.Updated != 1 || read() != `{"shelf": "C-1", "origin": "Egypt"}` {
		t.Fatalf("bulk update: %+v, stored %s", out, stored)
	}

	// The data export gives each field its own column, also one that is retired.
	dataOf[customfields.Field](t, f.call(t, customFieldOwner, "retireCustomField", map[string]any{"id": origin.ID, "retired": true}))
	var csv strings.Builder
	export := exportservice.NewService(deps, 100)
	if err := export.ExportCSV(scope, "Product", nil, []string{"name", "custom_fields.shelf", "custom_fields.grade", "custom_fields.origin"}, &csv); err != nil {
		t.Fatal(err)
	}
	if want := "\uFEFFname,custom_fields.shelf,custom_fields.grade,custom_fields.origin\nMug,C-1,,Egypt\n"; csv.String() != want {
		t.Fatalf("exported %q", csv.String())
	}
	csv.Reset()
	if err := export.ExportCSV(scope, "Product", map[string]any{"custom_fields.shelf": "C-1"}, nil, &csv); err != nil || strings.Contains(csv.String(), "custom_fields,") || !strings.Contains(csv.String(), "custom_fields.shelf") {
		t.Fatalf("exported %q, %v", csv.String(), err)
	}
}

// A field hidden from a role stays hidden by every road to it: a JSON path in
// a filter, the audit entry of its change, and the record's saved versions.
func TestAHiddenCustomFieldHasNoOtherWayOutIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	f := newCustomFieldsIT(ctx, t)
	f.systemRole(ctx, t, "sales_rep", `{"type":"company"}`, `{"customer":{"custom_fields.risk":false}}`)
	f.add(t, "Customer", "Risk", customfields.Text, nil)
	f.add(t, "Customer", "Area", customfields.Text, nil)
	id := fmt.Sprint(dataOf[map[string]any](t, f.create(t, customFieldManager, "Amal", map[string]any{"risk": "late payer", "area": "North"}))["id"])
	if resp := f.patch(t, customFieldManager, id, map[string]any{"risk": "blacklisted", "area": "South"}); resp.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", resp.Code, resp.Body.String())
	}

	for _, filter := range []string{"custom_fields->>'risk'", "raw_payload->>'custom_fields'"} {
		resp := f.post(t, customFieldSales, "/Customer/list", f.list(map[string]any{filter: "blacklisted"}, ""))
		if resp.Code == http.StatusOK && strings.Contains(resp.Body.String(), "Amal") {
			t.Errorf("a sales rep finds a customer by %s: %s", filter, resp.Body.String())
		}
	}

	sales := tenant.WithScope(ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: "it-sales", Role: "sales_rep"})
	entry := platformauth.StripReadRestrictedFields(sales, "AuditLog", map[string]any{
		"entity_type": "Customer", "entity_id": id,
		"changes": []any{map[string]any{"field": "custom_fields",
			"old_value": map[string]any{"risk": "late payer", "area": "North"}, "new_value": map[string]any{"risk": "blacklisted", "area": "South"}}},
		"metadata": map[string]any{"custom_fields": map[string]any{"risk": "blacklisted", "area": "South"}},
	})
	if raw := fmt.Sprint(entry); strings.Contains(raw, "blacklisted") || strings.Contains(raw, "late payer") || !strings.Contains(raw, "South") {
		t.Errorf("a sales rep reads in the audit log: %s", raw)
	}
	revision := entityaccess.New(nil, nil, authztest.RealAuthorizationPort(), nil).Readable(sales, "EntityRevision", map[string]any{
		"entity_name": "Customer", "changed_fields": []any{"custom_fields"},
		"previous_data": map[string]any{"id": id, "custom_fields": map[string]any{"risk": "late payer", "area": "North"}},
		"new_data":      map[string]any{"id": id, "custom_fields": map[string]any{"risk": "blacklisted", "area": "South"}},
	})
	if raw := fmt.Sprint(revision); strings.Contains(raw, "blacklisted") || !strings.Contains(raw, "South") {
		t.Errorf("a sales rep reads in the saved versions: %s", raw)
	}
}
