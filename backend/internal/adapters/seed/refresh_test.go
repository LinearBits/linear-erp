package seed

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	platformseed "github.com/LinearBits/linear-erp/internal/platform/seed"
)

func mustRefreshDoc(t *testing.T, data string) *refreshDoc {
	t.Helper()
	doc, err := parseRefreshDoc([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func sourceRows(t *testing.T, data string) []map[string]any {
	t.Helper()
	var rows []any
	if err := json.Unmarshal([]byte(data), &rows); err != nil {
		t.Fatal(err)
	}
	doc := mustRefreshDoc(t, data)
	out := make([]map[string]any, len(doc.rows))
	for i, row := range doc.rows {
		out[i] = row.values
	}
	return out
}

func TestRefreshDocRoundTripsEveryLayout(t *testing.T) {
	for name, data := range map[string]string{
		"expanded":      "[\n  {\n    \"id\": \"a\",\n    \"price\": 600.0,\n    \"tags\": [\n      \"x\"\n    ],\n    \"meta\": {}\n  },\n  {\n    \"id\": \"b\",\n    \"name\": \"نور\"\n  }\n]\n",
		"inline nested": "[\n  {\n    \"id\": \"a\",\n    \"days\": {\"2026\": 4},\n    \"x\": null\n  }\n]",
		"compact rows":  "[\n  {\"id\":\"a\",\"role\":\"cashier\"},\n  {\"id\":\"b\",\"role\":\"viewer\"}\n]\n",
		"empty":         "[]\n",
		"escaped":       "[\n  {\n    \"id\": \"a\",\n    \"rule\": \"\\u003c= 0\"\n  }\n]\n",
	} {
		t.Run(name, func(t *testing.T) {
			doc := mustRefreshDoc(t, data)
			if got := string(doc.render()); got != data {
				t.Fatalf("render changed an untouched file:\n%q\nwant\n%q", got, data)
			}
		})
	}
}

func TestRefreshValuesEqualComparesMeaning(t *testing.T) {
	values := func(raw string) any {
		v, err := decodeRefreshValue([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{`600.0`, `600.00`, true},
		{`5550101`, `"5550101"`, true},
		{`"0012"`, `"12"`, false},
		{`"2026-04-25T17:12:25.818118-05:00"`, `"2026-04-25T22:12:25.818118+00:00"`, true},
		{`"2026-04-25T17:12:25-05:00"`, `"2026-04-25T17:12:25+00:00"`, false},
		{`{"a": 1, "b": null}`, `{"a": 1.0}`, true},
		{`[1, 2]`, `[2, 1]`, false},
		{`null`, `""`, false},
		{`true`, `"true"`, false},
	} {
		if got := refreshValuesEqual(values(tc.a), values(tc.b)); got != tc.want {
			t.Errorf("refreshValuesEqual(%s, %s) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestMergeRefreshRowsKeepsUpdatesAddsAndRemoves(t *testing.T) {
	file := "[\n" +
		"  {\n    \"id\": \"a\",\n    \"name\": \"same\",\n    \"price\": 10.0,\n    \"updated_at\": \"2026-01-01T00:00:00Z\"\n  },\n" +
		"  {\n    \"id\": \"b\",\n    \"name\": \"old\",\n    \"price\": 5.0,\n    \"images\": [\n      \"/x.jpg\"\n    ],\n    \"currency\": \"EGP\",\n    \"updated_at\": \"2026-01-01T00:00:00Z\"\n  },\n" +
		"  {\n    \"id\": \"c\",\n    \"name\": \"gone\",\n    \"updated_at\": \"2026-01-01T00:00:00Z\"\n  },\n" +
		"  {\n    \"id\": \"e\",\n    \"name\": \"curated\",\n    \"updated_at\": \"2026-03-01T00:00:00Z\"\n  }\n" +
		"]\n"
	source := sourceRows(t, `[
		{"id": "a", "name": "same", "price": 10.00, "updated_at": "2026-01-01T00:00:00+00:00"},
		{"id": "b", "name": "new", "price": 7.50, "images": [], "currency": "USD", "updated_at": "2026-02-01T00:00:00+00:00"},
		{"id": "d", "name": "added", "price": 3.00, "extra": "not a file column", "updated_at": "2026-02-01T00:00:00+00:00"},
		{"id": "e", "name": "older rewrite", "updated_at": "2026-03-01T00:00:00+00:00"}
	]`)
	for _, row := range source {
		normalizeRefreshNumbers(row)
	}
	doc := mustRefreshDoc(t, file)
	columns := []string{"id", "name", "price", "images", "currency", "updated_at"}
	m := mergeRefreshRows(doc, columns, source, nil, refreshPolicyFor("products", RefreshOptions{}))
	if m.result.Kept != 2 || m.result.Updated != 1 || m.result.Added != 1 || m.result.Removed != 1 {
		t.Fatalf("counts = %+v, want kept 2 updated 1 added 1 removed 1", m.result)
	}
	got := string(doc.render())
	want := "[\n" +
		"  {\n    \"id\": \"a\",\n    \"name\": \"same\",\n    \"price\": 10.0,\n    \"updated_at\": \"2026-01-01T00:00:00Z\"\n  },\n" +
		"  {\n    \"id\": \"b\",\n    \"name\": \"new\",\n    \"price\": 7.5,\n    \"images\": [\n      \"/x.jpg\"\n    ],\n    \"currency\": \"EGP\",\n    \"updated_at\": \"2026-02-01T00:00:00+00:00\"\n  },\n" +
		"  {\n    \"id\": \"d\",\n    \"name\": \"added\",\n    \"price\": 3.0,\n    \"updated_at\": \"2026-02-01T00:00:00+00:00\"\n  },\n" +
		"  {\n    \"id\": \"e\",\n    \"name\": \"curated\",\n    \"updated_at\": \"2026-03-01T00:00:00Z\"\n  }\n" +
		"]\n"
	if got != want {
		t.Fatalf("merged file:\n%s\nwant:\n%s", got, want)
	}
}

func TestMergeRefreshRowsSourceWinsUpdatesUnversionedRows(t *testing.T) {
	doc := mustRefreshDoc(t, "[\n  {\"id\":\"a\",\"qty\":1}\n]\n")
	m := mergeRefreshRows(doc, []string{"id", "qty"}, sourceRows(t, `[{"id":"a","qty":2}]`), nil, refreshPolicyFor("sale_items", RefreshOptions{SourceWins: true}))
	if m.result.Updated != 1 || string(doc.render()) != "[\n  {\"id\":\"a\",\"qty\":2}\n]\n" {
		t.Fatalf("source-wins merge = %+v %q", m.result, doc.render())
	}
}

func TestMergeRefreshRowsMakesUsersLinearBitsMembersWithoutCredentials(t *testing.T) {
	doc := mustRefreshDoc(t, "[\n  {\n    \"id\": \"u1\",\n    \"email\": \"a@b.co\",\n    \"password\": \"\",\n    \"seed_role\": \"tenant_demo\",\n    \"current_session\": {\"token\": \"x\"},\n    \"updated_date\": \"2026-01-01T00:00:00Z\"\n  }\n]\n")
	source := sourceRows(t, `[
		{"id": "u1", "email": "a@b.co", "password_hash": "$2a$10$x", "updated_at": "2026-01-01T00:00:00Z"},
		{"id": "u2", "email": "c@d.co", "password_hash": "$2a$10$y", "current_session": {"t": 1}, "updated_at": "2026-01-02T00:00:00Z"}
	]`)
	m := mergeRefreshRows(doc, []string{"id", "email", "password", "seed_role", "current_session", "updated_date"}, source, nil, refreshPolicyFor("workspace_members", RefreshOptions{}))
	if m.result.Updated != 1 || m.result.Added != 1 {
		t.Fatalf("counts = %+v", m.result)
	}
	for _, row := range doc.rows {
		if isLinearBitsMemberRecord(row.values) == false || row.has("password") || row.has("seed_role") || row.has("password_hash") {
			t.Fatalf("user row %v is not a member account without credentials", row.values)
		}
		if row.values["current_session"] != nil {
			t.Fatalf("user row %v keeps its session", row.values["id"])
		}
	}
	if added := doc.rows[1].values; added["updated_date"] != "2026-01-02T00:00:00Z" {
		t.Fatalf("aliased column not mapped: %v", added)
	}
}

func TestFinishRefreshRowBlanksNestedCredentials(t *testing.T) {
	doc := mustRefreshDoc(t, "[\n  {\n    \"id\": \"w\",\n    \"secret\": \"s3cr3t\",\n    \"config\": {\"api_key\": \"k\", \"mode\": \"live\"}\n  }\n]\n")
	finishRefreshRow(doc.rows[0], refreshPolicyFor("webhooks", RefreshOptions{}))
	got := string(doc.render())
	if strings.Contains(got, "s3cr3t") || strings.Contains(got, `"k"`) || !strings.Contains(got, `"mode": "live"`) {
		t.Fatalf("credentials survived: %s", got)
	}
}

func TestCloseRefreshReferencesKeepsTheBundleWhole(t *testing.T) {
	brands := mergeRefreshRows(mustRefreshDoc(t, "[\n  {\"id\":\"brand-1\"},\n  {\"id\":\"brand-2\"}\n]\n"), []string{"id"},
		sourceRows(t, `[{"id":"brand-2"}]`), nil, refreshPolicyFor("brands", RefreshOptions{}))
	products := mergeRefreshRows(
		mustRefreshDoc(t, "[\n  {\"id\":\"p1\",\"brand_id\":\"brand-1\"},\n  {\"id\":\"p2\",\"brand_id\":\"brand-gone\"}\n]\n"),
		[]string{"id", "brand_id"},
		sourceRows(t, `[{"id":"p1","brand_id":"brand-1"},{"id":"p2","brand_id":"brand-2"},{"id":"p3","brand_id":"brand-3"}]`),
		nil, refreshPolicyFor("products", RefreshOptions{}))
	known := map[string]bool{"brand-1": true, "brand-2": true, "brand-3": true, "brand-gone": true}
	static := refreshHeld{keys: map[string]bool{}, byTable: map[string]map[string]bool{}}
	closeRefreshReferences([]*mergedRefreshFile{brands, products}, known, static, map[string]int{}, nil)
	if brands.result.Retained != 1 || len(brands.doc.rows) != 2 {
		t.Fatalf("brands = %+v: a referenced brand the source dropped must stay", brands.result)
	}
	if products.result.Added != 0 || products.result.Unmapped != 1 {
		t.Fatalf("products = %+v: a new row referencing a row the bundle lacks must be left out", products.result)
	}
	if got := products.doc.rows[1].values["brand_id"]; got != "brand-2" {
		t.Fatalf("a reference to a dropped row must follow the source, got %v", got)
	}
}

func TestFillRequiredUsesLiteralDefaults(t *testing.T) {
	required := map[string]RefreshTargetColumn{
		"status":     {NotNull: true, Default: "'active'::text"},
		"created_by": {NotNull: true},
		"note":       {},
	}
	row := newRefreshRow(nil)
	row.set("status", nil)
	row.set("note", nil)
	if !fillRequired(row, required) || row.values["status"] != "active" || row.values["note"] != nil {
		t.Fatalf("filled row = %v", row.values)
	}
	row.set("created_by", nil)
	if fillRequired(row, required) {
		t.Fatal("a required column without a default must leave the row out")
	}
	for expr, want := range map[string]any{"0": json.Number("0"), "false": false, "'it''s'::character varying": "it's"} {
		if got, ok := refreshDefaultValue(expr); !ok || got != want {
			t.Errorf("refreshDefaultValue(%q) = %v, %v", expr, got, ok)
		}
	}
	if _, ok := refreshDefaultValue("now()"); ok {
		t.Error("an expression default is not a literal")
	}
}

func TestRefreshScopeSQL(t *testing.T) {
	for _, tc := range []struct {
		scope RefreshScope
		want  string
	}{
		{RefreshScope{Table: "tenants", Key: "id", TenantID: "t"}, `t.id::text = $1`},
		{RefreshScope{Table: "workspace_members", Key: "id", TenantID: "t", CompanyID: "c"}, `t.tenant_id::text = $1 AND t.id::text IN (SELECT member_id::text FROM user_roles WHERE tenant_id::text = $1 AND company_id::text = $2 AND deleted_at IS NULL AND is_active IS NOT FALSE)`},
		{RefreshScope{Table: "workspace_members", Key: "id", TenantID: "t"}, `AND company_id IS NULL AND deleted_at IS NULL`},
		{RefreshScope{Table: "sales", Key: "id", TenantID: "t", CompanyID: "c", HasTenant: true}, `t.company_id::text = $1 AND t.tenant_id::text = $2`},
		{RefreshScope{Table: "user_roles", Key: "id", TenantID: "t", TenantLevel: true, HasTenant: true}, `t.tenant_id::text = $1 AND t.company_id IS NULL`},
		{RefreshScope{Table: "gift_card_pins", Key: "gift_card_id", TenantID: "t", HasTenant: true}, `ORDER BY t."gift_card_id"::text`},
	} {
		if got, _ := refreshScopeSQL(tc.scope); !strings.Contains(got, tc.want) {
			t.Errorf("%s: %s does not contain %s", tc.scope.Table, got, tc.want)
		}
	}
}

type fakeRefreshSource map[string][]map[string]any

func (f fakeRefreshSource) TableColumns(_ context.Context, table string) ([]string, error) {
	if _, ok := f[table]; !ok {
		return nil, nil
	}
	return []string{"id", "tenant_id", "company_id"}, nil
}

func (f fakeRefreshSource) ScopeRows(_ context.Context, scope RefreshScope) ([]map[string]any, error) {
	return f[scope.Table], nil
}

func TestRefreshTenantBundleRewritesOnlyChangedFiles(t *testing.T) {
	root := isolatedSeedDir(t)
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(rel string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	write("production/modules.json", `[{"id":"mod-pos","code":"pos"}]`)
	bundle := "tenants/REAL"
	write(bundle+"/tenant/tenants.json", "[\n  {\n    \"id\": \"t1\",\n    \"name\": \"Old\",\n    \"code\": \"OLD\"\n  }\n]\n")
	write(bundle+"/tenant/companies.json", "[\n  {\n    \"id\": \"c1\",\n    \"tenant_id\": \"t1\",\n    \"code\": \"SHOP\"\n  }\n]\n")
	write(bundle+"/tenant/tenant_modules.json", "[]\n")
	unchanged := "[\n  {\n    \"id\": \"cat-1\",\n    \"company_id\": \"c1\"\n  }\n]\n"
	write(bundle+"/companies/SHOP/catalog/categories.json", unchanged)
	write(bundle+"/companies/SHOP/stub/giftcards/gift_card_pins.json", "[\n  {\n    \"gift_card_id\": \"g1\",\n    \"pin_hash\": \"x\"\n  }\n]\n")
	write(bundle+"/companies/SHOP/pos/sales.json", "[\n  {\n    \"id\": \"s1\"\n  }\n]\n")
	source := fakeRefreshSource{
		"tenants":        sourceRows(t, `[{"id":"t1","name":"Old","code":"OLD"}]`),
		"companies":      sourceRows(t, `[{"id":"c1","tenant_id":"t1","code":"SHOP"}]`),
		"tenant_modules": sourceRows(t, `[{"id":"tm1","module_code":"pos","module_id":"src-pos"},{"id":"tm2","module_code":"plugin","module_id":"src-plugin"}]`),
		"categories":     sourceRows(t, `[{"id":"cat-1","company_id":"c1"}]`),
		"gift_card_pins": sourceRows(t, `[{"gift_card_id":"g1","pin_hash":"y"}]`),
		"sales":          sourceRows(t, `[]`),
	}
	results, err := RefreshTenantBundle(context.Background(), source, filepath.Join(root, bundle),
		RefreshOptions{TenantName: "LinearBits", TenantCode: "LINEARBITS"})
	if err != nil {
		t.Fatal(err)
	}
	byFile := map[string]RefreshFileResult{}
	for _, r := range results {
		byFile[r.File] = r
	}
	if r := byFile["tenant/tenants.json"]; r.Updated != 1 || !strings.Contains(read(bundle+"/tenant/tenants.json"), `"name": "LinearBits"`) {
		t.Fatalf("tenant not renamed: %+v\n%s", r, read(bundle+"/tenant/tenants.json"))
	}
	if r := byFile["tenant/tenant_modules.json"]; r.Unmapped != 2 || r.Added != 0 {
		t.Fatalf("tenant_modules = %+v: a module outside the catalog is unmapped, and an empty file has no columns", r)
	}
	if got := read(bundle + "/companies/SHOP/catalog/categories.json"); got != unchanged {
		t.Fatalf("an unchanged file was rewritten:\n%s", got)
	}
	if got := read(bundle + "/companies/SHOP/stub/giftcards/gift_card_pins.json"); strings.Contains(got, `"y"`) {
		t.Fatalf("a source PIN hash was copied: %s", got)
	}
	if r := byFile["companies/SHOP/pos/sales.json"]; !strings.HasPrefix(r.Note, "seed-owned") || !strings.Contains(read(bundle+"/companies/SHOP/pos/sales.json"), "s1") {
		t.Fatalf("a seed-owned file was refreshed: %+v", r)
	}
}

func TestLinearBitsMemberUsersNeverGetAPassword(t *testing.T) {
	t.Setenv("SEED_DEV_USER_PASSWORD", "Dev-Override-Passw0rd!")
	member := map[string]any{"id": "u1", "email": "a@b.co", "tenant_id": "t1", "linearbits_member": true}
	u, err := mapRawUserToModel(member, "Demo-Passw0rd!", ResolveDevSeedUserPassword(), true)
	if err != nil {
		t.Fatal(err)
	}
	if u.PasswordHash != "" || !u.LinearBitsMember {
		t.Fatalf("member account got password hash %q (member=%v)", u.PasswordHash, u.LinearBitsMember)
	}
	if err := ValidateUsersJSON([]map[string]any{member}); err != nil {
		t.Fatalf("member row refused: %v", err)
	}
	for _, extra := range []map[string]any{{"password": "x"}, {"seed_role": "tenant_demo"}} {
		row := map[string]any{"id": "u2", "email": "c@d.co", "tenant_id": "t1", "linearbits_member": true}
		for k, v := range extra {
			row[k] = v
		}
		if err := ValidateUsersJSON([]map[string]any{row}); err == nil {
			t.Errorf("member row with %v accepted", extra)
		}
	}
	t.Setenv("APP_ENV", "production")
	if err := validateDeployGradePasswords([]map[string]any{member}, "", ""); err != nil {
		t.Fatalf("deploy-grade seeding asks a member account for a password: %v", err)
	}
}

// A bundle is skipped only once its import is recorded as finished: a tenant
// row left by an import that stopped part way does not count.
func TestCompletedBundlesNeedTheImportMarker(t *testing.T) {
	bundles := []sharedTenantBundle{
		{name: "LIVE", tenantIDs: []string{"t-live"}},
		{name: "PARTIAL", tenantIDs: []string{"t-partial"}},
		{name: "NEW", tenantIDs: []string{"t-new"}},
	}
	marked := map[string]bool{sharedTenantMarkerMode("LIVE"): true, "development": true, "t-partial": true}
	got := completedBundles(bundles, marked)
	if len(got) != 1 || got[0].name != "LIVE" {
		t.Fatalf("skipped bundles = %v, want only the one with an import marker", got)
	}
	if got := completedBundles(bundles, nil); len(got) != 0 {
		t.Fatalf("a database without markers skips %v", got)
	}
	if sharedTenantMarkerMode("LIVE") == sharedTenantMarkerMode("LIVE2") || !strings.HasPrefix(sharedTenantMarkerMode("X"), "tenant_bundle_imported:") {
		t.Fatal("marker modes must name their bundle")
	}
}

func TestSkippedSharedBundleLoadsNoRows(t *testing.T) {
	root := isolatedSeedDir(t)
	for rel, body := range map[string]string{
		"production/modules.json":                           `[{"id":"m1"}]`,
		"tenants/REAL/tenant/tenants.json":                  `[{"id":"t1"}]`,
		"tenants/REAL/companies/SHOP/catalog/products.json": `[{"id":"p1"}]`,
		"tenants/REAL/auth/users.json":                      `[{"id":"u1","email":"a@b.co","tenant_id":"t1","linearbits_member":true}]`,
	} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bundles, err := listSharedTenantBundles(root)
	if err != nil || len(bundles) != 1 || len(bundles[0].tenantIDs) != 1 || bundles[0].tenantIDs[0] != "t1" {
		t.Fatalf("bundles = %v, %v", bundles, err)
	}
	skip := map[string]bool{bundles[0].name: true}
	if rows, err := loadMergedRecords(root, ProductionSeedProfile, "catalog/products.json", true, skip); err == nil || len(rows) != 0 {
		t.Fatalf("a skipped bundle loaded %v (err %v)", rows, err)
	}
	if users, err := loadAuthRecords(root, ProductionSeedProfile, "users.json", true, skip); err != nil || len(users) != 0 {
		t.Fatalf("a skipped bundle loaded users %v (err %v)", users, err)
	}
	if rows, err := loadMergedRecords(root, ProductionSeedProfile, "catalog/products.json", true, nil); err != nil || len(rows) != 1 {
		t.Fatalf("an absent tenant's bundle must load: %v, %v", rows, err)
	}
	if skip, err := importedSharedTenants(context.Background(), nil, root, DefaultSeedProfile); err != nil || skip != nil {
		t.Fatalf("the development profile skipped %v (err %v)", skip, err)
	}
}

func TestIsSecretRefreshKeyMatchesAnyFormat(t *testing.T) {
	for key, want := range map[string]bool{
		"smtp_password": true, "apiKey": true, "accessToken": true, "clientSecret": true, "pos_pin_hash": true,
		"current_session": true, "webhook-secret": true, "PRIVATE_KEY": true,
		"password_min_length": false, "session_timeout": false, "require_pin_for": false, "tokens_used": false,
		"secret_santa_enabled": false, "barcode": false,
	} {
		if got := isSecretRefreshKey(key); got != want {
			t.Errorf("isSecretRefreshKey(%q) = %v, want %v", key, got, want)
		}
	}
}

func TestFinishRefreshRowBlanksSecretSettings(t *testing.T) {
	doc := mustRefreshDoc(t, `[
  {"id": "s1", "setting_key": "smtp_password", "setting_value": "hunter2"},
  {"id": "s2", "setting_key": "password_min_length", "setting_value": 8},
  {"id": "s3", "setting_key": "gateway", "setting_value": "c2VjcmV0", "is_encrypted": true},
  {"id": "s4", "config": {"apiKey": "k", "nested": [{"accessToken": "t", "mode": "live"}]}}
]`)
	for _, row := range doc.rows {
		finishRefreshRow(row, refreshPolicyFor("system_settings", RefreshOptions{}))
	}
	got := string(doc.render())
	for _, leaked := range []string{"hunter2", "c2VjcmV0", `"k"`, `"t"`} {
		if strings.Contains(got, leaked) {
			t.Errorf("secret %s survived:\n%s", leaked, got)
		}
	}
	if doc.rows[1].values["setting_value"] == nil || !strings.Contains(got, `"mode":"live"`) {
		t.Fatalf("a setting that is not a credential was blanked:\n%s", got)
	}
}

func TestUpdateRefreshRowEmptiesAndRestores(t *testing.T) {
	row := func() *refreshRow {
		return mustRefreshDoc(t, `[{"id":"a","brand_id":"b1","deleted_at":"2026-01-05T00:00:00Z","note":"x","updated_at":"2026-01-01T00:00:00Z"}]`).rows[0]
	}
	src := sourceRows(t, `[{"id":"a","brand_id":null,"deleted_at":null,"note":"","updated_at":"2026-02-01T00:00:00Z"}]`)[0]
	newer := row()
	updateRefreshRow(newer, src, refreshPolicyFor("products", RefreshOptions{}))
	if newer.values["deleted_at"] != nil || newer.values["brand_id"] != "b1" || newer.values["note"] != "x" {
		t.Fatalf("newer source row: %v (a restore applies, other empties do not)", newer.values)
	}
	wins := row()
	updateRefreshRow(wins, src, refreshPolicyFor("products", RefreshOptions{SourceWins: true}))
	if wins.values["brand_id"] != nil || wins.values["note"] != "" || wins.values["deleted_at"] != nil {
		t.Fatalf("--source-wins must apply cleared values: %v", wins.values)
	}
	touched := row()
	stamp := sourceRows(t, `[{"id":"a","brand_id":"b1","deleted_at":"2026-01-05T00:00:00Z","note":"x","updated_at":"2026-03-01T00:00:00Z"}]`)[0]
	updateRefreshRow(touched, stamp, refreshPolicyFor("products", RefreshOptions{}))
	if touched.changed {
		t.Fatal("a row whose only difference is updated_at was rewritten")
	}
}

func TestRefreshDropsSoftDeletedRows(t *testing.T) {
	file := "[\n  {\"id\":\"p1\",\"deleted_at\":null},\n  {\"id\":\"p2\",\"deleted_at\":null},\n  {\"id\":\"p3\",\"deleted_at\":null}\n]\n"
	products := mergeRefreshRows(mustRefreshDoc(t, file), []string{"id", "deleted_at"},
		sourceRows(t, `[{"id":"p1","deleted_at":null}]`),
		map[string]any{"p2": "2026-02-01T00:00:00Z", "p3": "2026-02-01T00:00:00Z"}, refreshPolicyFor("products", RefreshOptions{}))
	users := mergeRefreshRows(mustRefreshDoc(t, "[\n  {\"id\":\"u1\"}\n]\n"), []string{"id"}, nil,
		map[string]any{"u1": "2026-02-01T00:00:00Z"}, refreshPolicyFor("workspace_members", RefreshOptions{}))
	lines := mergeRefreshRows(mustRefreshDoc(t, "[\n  {\"id\":\"l1\",\"product_id\":\"p2\",\"created_by_id\":\"u1\"}\n]\n"),
		[]string{"id", "product_id", "created_by_id"}, sourceRows(t, `[{"id":"l1","product_id":"p2","created_by_id":"u1"}]`), nil,
		refreshPolicyFor("sale_items", RefreshOptions{}))
	known := map[string]bool{"p1": true, "p2": true, "p3": true, "u1": true}
	static := refreshHeld{keys: map[string]bool{}, byTable: map[string]map[string]bool{}}
	closeRefreshReferences([]*mergedRefreshFile{products, users, lines}, known, static, map[string]int{}, nil)
	if products.result.Removed != 1 || products.result.Retained != 1 {
		t.Fatalf("products = %+v: an unreferenced soft-deleted row goes, a referenced one stays", products.result)
	}
	for _, row := range products.doc.rows {
		if row.values["id"] == "p2" && row.values["deleted_at"] != "2026-02-01T00:00:00Z" {
			t.Fatalf("a retained soft-deleted row must stay soft-deleted: %v", row.values)
		}
	}
	if len(users.doc.rows) != 0 || users.result.Removed != 1 {
		t.Fatalf("users = %+v: a soft-deleted account is never kept, even while referenced", users.result)
	}
}

func TestCloseRefreshReferencesRefusesMissingParents(t *testing.T) {
	sales := mergeRefreshRows(mustRefreshDoc(t, "[\n  {\"id\":\"s1\"}\n]\n"), []string{"id"}, sourceRows(t, `[{"id":"s1"}]`), nil,
		refreshPolicyFor("sales", RefreshOptions{}))
	items := mergeRefreshRows(mustRefreshDoc(t, "[\n  {\"id\":\"i1\",\"sale_id\":\"s1\"}\n]\n"), []string{"id", "sale_id"},
		sourceRows(t, `[{"id":"i1","sale_id":"s1"},{"id":"i2","sale_id":"s-missing"},{"id":"i3","sale_id":"s1"}]`), nil,
		refreshPolicyFor("sale_items", RefreshOptions{}))
	sales.result.Table, items.result.Table = "sales", "sale_items"
	fks := map[string][]RefreshForeignKey{"sale_items": {{Table: "sale_items", Column: "sale_id", RefTable: "sales"}}}
	static := refreshHeld{keys: map[string]bool{}, byTable: map[string]map[string]bool{}}
	closeRefreshReferences([]*mergedRefreshFile{sales, items}, map[string]bool{}, static, map[string]int{}, fks)
	if items.result.Added != 1 || items.result.Unmapped != 1 {
		t.Fatalf("sale_items = %+v: a new line of a sale no profile loads must be left out", items.result)
	}
}

func TestBundleAccountEmails(t *testing.T) {
	domains := map[string]bool{"linearbits.com": true}
	for email, want := range map[string]bool{
		"mai@linearbits.com": true, "test.cashier@linearbits.com": false, "QA+1@linearbits.com": false,
		"demo.manager@linearbits.com": false, "owner@other-shop.example.test": false, "x@shop.example.com": false, "x@example.com": false,
	} {
		if got := isBundleAccountEmail(email, domains, true); got != want {
			t.Errorf("isBundleAccountEmail(%q) = %v, want %v", email, got, want)
		}
	}
}

// Production seeds the LinearBits bundle's accounts, which sign in through
// LinearBits by email: none may be a test fixture or sit on a domain nobody
// reviewed, or whoever registered that mailbox would get its roles.
func TestSharedBundleUsersAreReviewedStaff(t *testing.T) {
	root := requireLinearBitsSeedBundle(t, DefaultSeedProfile)
	bundles, err := listSharedTenantBundles(root)
	if err != nil {
		t.Fatalf("shared bundles = %v, %v", bundles, err)
	}
	for _, bundle := range bundles {
		dir := bundle.dir
		domains, listed, err := readBundleEmailDomains(dir)
		if err != nil || !listed || len(domains) == 0 {
			t.Fatalf("%s: %s must list the reviewed email domains (%v)", bundle.label, refreshEmailDomainsFile, err)
		}
		paths, _ := filepath.Glob(filepath.Join(dir, "auth", "users.json"))
		more, _ := filepath.Glob(filepath.Join(dir, "companies", "*", "auth", "users.json"))
		for _, path := range append(paths, more...) {
			rows, err := readRefreshRows(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, u := range rows {
				email := strVal(u["email"])
				if !isBundleAccountEmail(email, domains, listed) {
					_, domain, _ := strings.Cut(normalizeEmail(email), "@")
					t.Errorf("%s: user %v is a fixture or on unreviewed domain %q: keep it in development/tenants/%s", path, u["id"], domain, bundle.name)
				}
				if !isLinearBitsMemberRecord(u) {
					t.Errorf("%s: user %v must be a LinearBits member account", path, u["id"])
				}
			}
		}
	}
	devUsers, err := loadAllUsers(root, DefaultSeedProfile)
	if err != nil {
		t.Fatal(err)
	}
	var companyAdmin map[string]any
	for _, u := range devUsers {
		if normalizeEmail(strVal(u["email"])) == platformseed.DevCompanyAdminEmail {
			companyAdmin = u
		}
	}
	if companyAdmin == nil || isLinearBitsMemberRecord(companyAdmin) {
		t.Fatalf("the development company admin %s (live smoke login) must be a development-only account with the dev password", platformseed.DevCompanyAdminEmail)
	}
	prodUsers, err := loadAllUsers(root, ProductionSeedProfile)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range prodUsers {
		if isFixtureEmail(strVal(u["email"])) {
			t.Errorf("production seeds fixture account %v", u["id"])
		}
	}
}

// bundleRefreshSource is a database seeded from a bundle: the bundle's own
// rows, scoped the way RefreshScope selects them.
type bundleRefreshSource struct {
	rows  map[string][]map[string]any // table -> rows, one per key
	roles []map[string]any
}

func newBundleRefreshSource(t *testing.T, bundleDir string) *bundleRefreshSource {
	t.Helper()
	steps := map[string]string{}
	for _, step := range allSeedSteps() {
		steps[step.FileName] = step.TableName
	}
	src := &bundleRefreshSource{rows: map[string][]map[string]any{}}
	seen := map[string]bool{}
	err := filepath.WalkDir(bundleDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".json" {
			return err
		}
		rel, _ := filepath.Rel(bundleDir, path)
		table := refreshTableFor(refreshScopeRel("tenants/X/"+filepath.ToSlash(rel)), steps)
		if table == "" {
			return nil
		}
		rows, err := readRefreshRows(path)
		if err != nil {
			return err
		}
		for _, row := range rows {
			key := table + "\x00" + strVal(row["id"]) + strVal(row["gift_card_id"])
			if seen[key] {
				continue
			}
			seen[key] = true
			if table == "workspace_members" {
				row["created_at"], row["updated_at"] = row["created_date"], row["updated_date"]
			}
			src.rows[table] = append(src.rows[table], row)
			if table == "user_roles" {
				src.roles = append(src.roles, row)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func (s *bundleRefreshSource) TableColumns(_ context.Context, table string) ([]string, error) {
	if _, ok := s.rows[table]; !ok {
		return nil, nil
	}
	return []string{"id", "tenant_id", "company_id"}, nil
}

func (s *bundleRefreshSource) ScopeRows(_ context.Context, scope RefreshScope) ([]map[string]any, error) {
	var out []map[string]any
	if scope.Table == "workspace_members" {
		holders := map[string]bool{}
		for _, r := range s.roles {
			if strVal(r["tenant_id"]) == scope.TenantID && strVal(r["company_id"]) == scope.CompanyID && r["deleted_at"] == nil {
				holders[seedUserRoleMemberID(r)] = true
			}
		}
		for _, u := range s.rows["workspace_members"] {
			if holders[strVal(u["id"])] && strVal(u["tenant_id"]) == scope.TenantID {
				out = append(out, u)
			}
		}
		return out, nil
	}
	for _, row := range s.rows[scope.Table] {
		switch {
		case scope.Table == "tenants":
		case scope.CompanyID != "":
			if strVal(row["company_id"]) != scope.CompanyID {
				continue
			}
		default:
			if strVal(row["tenant_id"]) != scope.TenantID || (scope.TenantLevel && strVal(row["company_id"]) != "") {
				continue
			}
		}
		out = append(out, row)
	}
	return out, nil
}

// Refreshing the bundle from a database seeded from it changes nothing.
func TestRefreshRoundTripsTheLinearBitsBundle(t *testing.T) {
	seedRoot := filepath.Join("..", "..", "..", "db", "seed")
	dataRoot := filepath.Join(seedRoot, "data")
	bundleDir := filepath.Join(dataRoot, SharedTenantsDir, "LINEARBITS")
	privateData := privateSeedDataDir(dataRoot)
	if _, err := os.Stat(bundleDir); os.IsNotExist(err) {
		if privateData == "" {
			t.Skip("LINEARBITS shared bundle omitted (e.g. OSS source export)")
		}
		bundleDir = filepath.Join(privateData, SharedTenantsDir, "LINEARBITS")
		if _, err := os.Stat(bundleDir); os.IsNotExist(err) {
			t.Skip("LINEARBITS shared bundle omitted (e.g. OSS source export)")
		}
	}
	tmp := t.TempDir()
	copyTree := func(srcRoot, dstRoot string) error {
		return filepath.WalkDir(srcRoot, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(srcRoot, path)
			if d.IsDir() {
				return os.MkdirAll(filepath.Join(dstRoot, rel), 0o755)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(dstRoot, rel), data, 0o644)
		})
	}
	if err := copyTree(seedRoot, tmp); err != nil {
		t.Fatal(err)
	}
	if privateData != "" {
		if err := copyTree(privateData, filepath.Join(tmp, "data")); err != nil {
			t.Fatal(err)
		}
	}
	// The temporary tree already contains the overlay. Reopening it would validate each fixture twice.
	t.Setenv("SEED_PRIVATE_DATA_DIR", "")
	t.Setenv("SEED_DATA_DIR", filepath.Join(tmp, "data"))
	bundle := filepath.Join(tmp, "data", SharedTenantsDir, "LINEARBITS")
	results, err := RefreshTenantBundle(context.Background(), newBundleRefreshSource(t, bundle), bundle, RefreshOptions{Validate: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range results {
		if r.Updated+r.Added+r.Removed != 0 {
			t.Errorf("%s: %+v", r.File, r)
		}
	}
	err = filepath.WalkDir(bundleDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(bundleDir, path)
		want, _ := os.ReadFile(path)
		got, _ := os.ReadFile(filepath.Join(bundle, rel))
		if string(got) != string(want) {
			t.Errorf("round trip rewrote %s", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
