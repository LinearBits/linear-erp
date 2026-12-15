//go:build integration

package repository

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// platformTemplateFixture is the template store over the integration database
// with a logic key of its own: platform templates are not tenant rows, so the
// key is what keeps the test apart from the seeded catalog. Its rows are
// removed when the test ends.
type platformTemplateFixture struct {
	t        *testing.T
	store    *TemplateStore
	pool     *pgxpool.Pool
	logicKey string
	ctx      context.Context
}

func newPlatformTemplateFixture(t *testing.T) *platformTemplateFixture {
	t.Helper()
	base, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	ctx := tenant.BypassContext(base)
	pool := testutil.OpenIntegrationPool(t, ctx)
	f := &platformTemplateFixture{t: t, store: NewTemplateStore(pool), pool: pool, logicKey: "itest." + uuid.NewString(), ctx: ctx}
	t.Cleanup(func() {
		_, _ = pool.Exec(tenant.BypassContext(context.Background()), `DELETE FROM platform_logic_templates WHERE logic_key = $1`, f.logicKey)
	})
	return f
}

// template builds a template of the fixture's logic key; variant "" is the default.
func (f *platformTemplateFixture) template(variant string) *types.PlatformLogicTemplate {
	return &types.PlatformLogicTemplate{
		ID: uuid.NewString(), LogicKey: f.logicKey, VariantKey: variant, Name: "Template",
		Representation: "table", Version: 1, Status: "published", TableContent: []byte(`{"nodes":[]}`),
	}
}

// rows counts the fixture's template rows, live or deleted.
func (f *platformTemplateFixture) rows() int {
	f.t.Helper()
	var n int
	if err := f.pool.QueryRow(f.ctx, `SELECT COUNT(*) FROM platform_logic_templates WHERE logic_key = $1`, f.logicKey).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

// The default template of a logic key has a NULL variant, which the table's
// unique key treats as distinct from every other NULL: updating it used to
// fail on the primary key and creating it twice used to store two defaults.
func TestPlatformLogicTemplates_OneLiveTemplatePerKeyAndVariant_Integration(t *testing.T) {
	f := newPlatformTemplateFixture(t)
	def := f.template("")
	if err := f.store.CreatePlatformLogicTemplate(f.ctx, def); err != nil {
		t.Fatal(err)
	}
	if err := f.store.CreatePlatformLogicTemplate(f.ctx, f.template("")); apperr.ToCode(err) != apperr.CodeConflict {
		t.Fatalf("a second default template must be a conflict, got %v", err)
	}
	if n := f.rows(); n != 1 {
		t.Fatalf("rows=%d, want the one default", n)
	}

	def.Name, def.Version, def.Tags = "Renamed", 2, []string{"pricing"}
	if err := f.store.UpdatePlatformLogicTemplate(f.ctx, def); err != nil {
		t.Fatalf("update the default template: %v", err)
	}
	got, err := f.store.GetPlatformLogicTemplate(f.ctx, def.ID)
	if err != nil || got.Name != "Renamed" || got.Version != 2 || got.VariantKey != "" || len(got.Tags) != 1 {
		t.Fatalf("updated default: %+v err=%v", got, err)
	}

	variantKey := "variant:" + f.logicKey + ".simple"
	variant := f.template(variantKey)
	if err := f.store.CreatePlatformLogicTemplate(f.ctx, variant); err != nil {
		t.Fatal(err)
	}
	if err := f.store.CreatePlatformLogicTemplate(f.ctx, f.template(variantKey)); apperr.ToCode(err) != apperr.CodeConflict {
		t.Fatalf("a second template of the variant must be a conflict, got %v", err)
	}
	if byKey, err := f.store.GetPlatformLogicTemplateByKey(f.ctx, f.logicKey, ""); err != nil || byKey.ID != def.ID {
		t.Fatalf("the default is found by its key: %+v err=%v", byKey, err)
	}
	if byVariant, err := f.store.GetPlatformLogicTemplateByVariantKey(f.ctx, variantKey); err != nil || byVariant.ID != variant.ID {
		t.Fatalf("the variant is found by its key: %+v err=%v", byVariant, err)
	}

	missing := f.template("")
	if err := f.store.UpdatePlatformLogicTemplate(f.ctx, missing); !errors.Is(err, NotFound()) {
		t.Fatalf("updating a template that does not exist: %v", err)
	}
}

// A deleted template keeps its row, and with it the unique key, so creating
// the template again brings that row back instead of failing on the key.
func TestPlatformLogicTemplates_CreateAfterDeleteRevivesTheRow_Integration(t *testing.T) {
	f := newPlatformTemplateFixture(t)
	for _, variantKey := range []string{"", "variant:" + f.logicKey + ".simple"} {
		first := f.template(variantKey)
		if err := f.store.CreatePlatformLogicTemplate(f.ctx, first); err != nil {
			t.Fatal(err)
		}
		if err := f.store.DeletePlatformLogicTemplate(f.ctx, first.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.store.GetPlatformLogicTemplate(f.ctx, first.ID); !errors.Is(err, NotFound()) {
			t.Fatalf("variant %q: a deleted template is not found: %v", variantKey, err)
		}
		again := f.template(variantKey)
		again.Name = "Back"
		if err := f.store.CreatePlatformLogicTemplate(f.ctx, again); err != nil || again.ID != first.ID {
			t.Fatalf("variant %q: create after delete: id=%s want %s err=%v", variantKey, again.ID, first.ID, err)
		}
		if got, err := f.store.GetPlatformLogicTemplate(f.ctx, first.ID); err != nil || got.Name != "Back" {
			t.Fatalf("variant %q: revived template: %+v err=%v", variantKey, got, err)
		}
	}
	if n := f.rows(); n != 2 {
		t.Fatalf("rows=%d, want one per variant", n)
	}
}

func TestPlatformLogicTemplates_ConcurrentCreatesStoreOneDefault_Integration(t *testing.T) {
	f := newPlatformTemplateFixture(t)
	const writers = 16
	results := make([]error, writers)
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = f.store.CreatePlatformLogicTemplate(f.ctx, f.template(""))
		}()
	}
	wg.Wait()

	stored, conflicts := 0, 0
	for _, err := range results {
		switch {
		case err == nil:
			stored++
		case apperr.ToCode(err) == apperr.CodeConflict:
			conflicts++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	if stored != 1 || conflicts != writers-1 || f.rows() != 1 {
		t.Fatalf("stored=%d conflicts=%d rows=%d", stored, conflicts, f.rows())
	}
}

// The seeded platform starters carry readable ids ("plt-wf-<key>"), not UUIDs.
// Reading or deleting one by its id used to be refused with "id must be a
// valid UUID", so the platform console could not open, change, submit or
// delete a seeded starter and no tenant could fork one.
func TestPlatformWorkflowTemplates_AddressedByTheirStoredID_Integration(t *testing.T) {
	base, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	ctx := tenant.BypassContext(base)
	pool := testutil.OpenIntegrationPool(t, ctx)
	store := NewTemplateStore(pool)

	key := "itest-" + uuid.NewString()
	t.Cleanup(func() {
		_, _ = pool.Exec(tenant.BypassContext(context.Background()), `DELETE FROM platform_workflow_templates WHERE template_key = $1`, key)
	})
	tpl := &types.PlatformWorkflowTemplate{
		ID: "plt-wf-" + key, TemplateKey: key, Name: "Starter", Version: 1, Status: "published",
		Data: []byte(`{"nodes":[],"edges":[]}`),
	}
	if err := store.UpsertPlatformWorkflowTemplate(ctx, tpl); err != nil {
		t.Fatal(err)
	}

	got, err := store.GetPlatformWorkflowTemplate(ctx, tpl.ID)
	if err != nil || got.TemplateKey != key {
		t.Fatalf("read a starter by its seeded id: %+v err=%v", got, err)
	}
	if err := store.DeletePlatformWorkflowTemplate(ctx, tpl.ID); err != nil {
		t.Fatalf("delete a starter by its seeded id: %v", err)
	}
	if _, err := store.GetPlatformWorkflowTemplate(ctx, tpl.ID); !errors.Is(err, NotFound()) {
		t.Fatalf("a deleted starter is not found: %v", err)
	}
	if err := store.DeletePlatformWorkflowTemplate(ctx, tpl.ID); !errors.Is(err, NotFound()) {
		t.Fatalf("deleting a starter twice: %v", err)
	}
	if _, err := store.GetPlatformWorkflowTemplate(ctx, " "); !apperr.IsBadRequest(err) {
		t.Fatalf("a blank id is a bad request: %v", err)
	}
}

// Forking a platform starter the tenant already forked updates the tenant's
// row, which keeps its id. The template handed back used to carry the id the
// second fork was called with, which names no row.
func TestUpsertTenantWorkflowTemplate_ReportsTheStoredRow_Integration(t *testing.T) {
	base, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	ctx := tenant.BypassContext(base)
	pool := testutil.OpenIntegrationPool(t, ctx)
	var tenantID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM tenants LIMIT 1`).Scan(&tenantID); err != nil {
		t.Skipf("no tenant in integration DB: %v", err)
	}
	store := NewTemplateStore(pool)

	key := "itest-" + uuid.NewString()
	t.Cleanup(func() {
		_, _ = pool.Exec(tenant.BypassContext(context.Background()), `DELETE FROM tenant_workflow_templates WHERE template_key = $1`, key)
	})
	fork := func(name string) *types.TenantWorkflowTemplate {
		return &types.TenantWorkflowTemplate{
			PlatformWorkflowTemplate: types.PlatformWorkflowTemplate{
				ID: uuid.NewString(), TemplateKey: key, Name: name, Version: 1, Status: "published",
				Data: []byte(`{"nodes":[],"edges":[]}`),
			},
			TenantID: tenantID,
		}
	}
	first := fork("First")
	if err := store.UpsertTenantWorkflowTemplate(ctx, first); err != nil {
		t.Fatal(err)
	}
	again := fork("Again")
	again.CreatedAt = first.CreatedAt.Add(time.Hour)
	if err := store.UpsertTenantWorkflowTemplate(ctx, again); err != nil {
		t.Fatal(err)
	}
	if again.ID != first.ID || !again.CreatedAt.Equal(first.CreatedAt) {
		t.Fatalf("the second fork reports id=%s created=%s, want the stored row id=%s created=%s",
			again.ID, again.CreatedAt, first.ID, first.CreatedAt)
	}
	stored, err := store.GetTenantWorkflowTemplateByKey(ctx, tenantID, key)
	if err != nil || stored.ID != first.ID || stored.Name != "Again" {
		t.Fatalf("stored fork: %+v err=%v", stored, err)
	}
}

// A template saved without schemas of its own must read back without them: a
// rule shows the catalog's input and output schemas unless its template
// carries some. Absent schemas used to be stored as "{}", an empty schema of
// the template's own, so pinning a platform rule as the tenant default, or
// saving a seeded platform template, blanked the rule's fields in the editor.
func TestLogicTemplates_AbsentSchemasStayAbsent_Integration(t *testing.T) {
	f := newPlatformTemplateFixture(t)
	tpl := f.template("")
	if err := f.store.CreatePlatformLogicTemplate(f.ctx, tpl); err != nil {
		t.Fatal(err)
	}
	got, err := f.store.GetPlatformLogicTemplate(f.ctx, tpl.ID)
	if err != nil || len(got.InputSchema) != 0 || len(got.OutputSchema) != 0 {
		t.Fatalf("created without schemas: input=%q output=%q err=%v", got.InputSchema, got.OutputSchema, err)
	}

	tpl.Name = "Renamed"
	if err := f.store.UpdatePlatformLogicTemplate(f.ctx, tpl); err != nil {
		t.Fatal(err)
	}
	got, err = f.store.GetPlatformLogicTemplate(f.ctx, tpl.ID)
	if err != nil || len(got.InputSchema) != 0 || len(got.OutputSchema) != 0 {
		t.Fatalf("updated without schemas: input=%q output=%q err=%v", got.InputSchema, got.OutputSchema, err)
	}

	tpl.InputSchema = []byte(`{"type":"object"}`)
	if err := f.store.UpdatePlatformLogicTemplate(f.ctx, tpl); err != nil {
		t.Fatal(err)
	}
	got, err = f.store.GetPlatformLogicTemplate(f.ctx, tpl.ID)
	if err != nil || !strings.Contains(string(got.InputSchema), "object") || len(got.OutputSchema) != 0 {
		t.Fatalf("a schema of the template's own is kept: input=%q output=%q err=%v", got.InputSchema, got.OutputSchema, err)
	}

	var tenantID string
	if err := f.pool.QueryRow(f.ctx, `SELECT id::text FROM tenants LIMIT 1`).Scan(&tenantID); err != nil {
		t.Skipf("no tenant in integration DB: %v", err)
	}
	t.Cleanup(func() {
		_, _ = f.pool.Exec(tenant.BypassContext(context.Background()), `DELETE FROM tenant_logic_templates WHERE logic_key = $1`, f.logicKey)
	})
	fork := &types.TenantLogicTemplate{PlatformLogicTemplate: *f.template(""), TenantID: tenantID}
	if err := f.store.UpsertTenantLogicTemplate(f.ctx, fork); err != nil {
		t.Fatal(err)
	}
	forked, err := f.store.GetTenantLogicTemplateByKey(f.ctx, tenantID, f.logicKey, "")
	if err != nil || len(forked.InputSchema) != 0 || len(forked.OutputSchema) != 0 {
		t.Fatalf("forked without schemas: input=%q output=%q err=%v", forked.InputSchema, forked.OutputSchema, err)
	}
}
