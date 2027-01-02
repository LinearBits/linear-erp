package entityaccess_test

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

const (
	probe         = "EntityAccessProbe"
	readOnlyProbe = "EntityAccessReadOnlyProbe"
)

func registerProbes() {
	// In lower case, as many modules declare their record types.
	entityregistry.Register(entityregistry.EntityDefinition{Name: strings.ToLower(probe), TableName: "entity_access_probes"})
	entityregistry.Register(entityregistry.EntityDefinition{Name: readOnlyProbe, TableName: "entity_access_ro_probes", ReadOnly: true})
	entitypolicy.Register(probe, entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true, ListMaxPageSize: 25})
	entitypolicy.Register(readOnlyProbe, entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})
	entitypolicy.RegisterEntitySupport(probe, entitypolicy.SupportImplemented)
	entitypolicy.RegisterEntitySupport(readOnlyProbe, entitypolicy.SupportImplemented)
}

// grants is an authorization port that allows the listed "resource:action"
// pairs and puts every row in scope.
type grants struct {
	plugincaps.AuthorizationPort
	allowed map[string]bool
}

func (g grants) CheckPermission(_ context.Context, resource, action string) error {
	if g.allowed[entitypolicy.NormalizeEntity(resource)+":"+action] {
		return nil
	}
	return apperr.Forbidden("denied")
}

func (grants) PassesDataScope(context.Context, string, map[string]any) bool { return true }

func (grants) StripReadRestrictedFields(_ context.Context, _ string, row map[string]any) map[string]any {
	return row
}

func (grants) StripUnpermittedFields(_ context.Context, _ string, data map[string]any, _ string) map[string]any {
	return data
}

func (grants) ApplyDataScopeToFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	return filters
}

func staff() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "manager"})
}

func TestAuthorizeRunsEveryRouteGate(t *testing.T) {
	registerProbes()
	key := entitypolicy.NormalizeEntity(probe)
	roKey := entitypolicy.NormalizeEntity(readOnlyProbe)
	auth := grants{allowed: map[string]bool{
		key + ":view": true, key + ":edit": true,
		roKey + ":view": true, roKey + ":edit": true,
	}}

	if err := entityaccess.Authorize(staff(), auth, probe, plugincaps.ActionEdit); err != nil {
		t.Fatalf("a granted edit must pass: %v", err)
	}
	if err := entityaccess.Authorize(staff(), auth, "NoSuchEntityAnywhere", plugincaps.ActionView); !apperr.IsNotFound(err) {
		t.Fatalf("an unregistered entity is unknown, got %v", err)
	}
	if err := entityaccess.Authorize(staff(), auth, probe, plugincaps.ActionDelete); !apperr.IsForbidden(err) {
		t.Fatalf("a missing permission is forbidden, got %v", err)
	}
	if err := entityaccess.Authorize(staff(), auth, readOnlyProbe, plugincaps.ActionView); err != nil {
		t.Fatalf("a read-only entity is readable: %v", err)
	}
	if err := entityaccess.Authorize(staff(), auth, readOnlyProbe, plugincaps.ActionEdit); apperr.HTTPStatus(err) != 405 {
		t.Fatalf("a generic write of a read-only entity is refused with 405, got %v", err)
	}

	noTenant := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", Role: "manager"})
	if err := entityaccess.Authorize(noTenant, auth, probe, plugincaps.ActionView); !apperr.IsForbidden(err) {
		t.Fatalf("a caller without a tenant is refused, got %v", err)
	}
	noCompany := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "manager"})
	if err := entityaccess.Authorize(noCompany, auth, probe, plugincaps.ActionView); err == nil {
		t.Fatal("a company-scoped entity needs a company in scope")
	}
}

func TestPageSize(t *testing.T) {
	registerProbes()
	for requested, want := range map[int]int{0: pagination.DefaultPageSize, -5: pagination.DefaultPageSize, 10: 10, 25: 25, 5000: 25} {
		if got := entityaccess.PageSize(probe, requested); got != want {
			t.Fatalf("PageSize(%d) = %d, want %d", requested, got, want)
		}
	}
}

func TestResolverPrefersRegisteredServicesAndCachesTheFallback(t *testing.T) {
	registry := crud.NewServiceRegistry()
	port := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	resolver := entityaccess.NewResolver(registry, port, nil, nil, testutil.BusOutbox{}, testutil.NoOpTxManager{})

	const calls = 16
	found := make(chan crud.Service, calls)
	var wg sync.WaitGroup
	for range calls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			found <- resolver.Service("Entity_Access-Probe")
		}()
	}
	wg.Wait()
	close(found)
	first := <-found
	for svc := range found {
		if svc != first {
			t.Fatal("concurrent lookups of one entity must return the same fallback service")
		}
	}
	if resolver.Service("entityaccessprobe") != first {
		t.Fatal("spellings of one entity name must share a fallback service")
	}

	registered := crud.NewCRUDService(crud.EntityConfigFor(readOnlyProbe, "probes"), port, nil, nil, testutil.BusOutbox{}, testutil.NoOpTxManager{})
	registry.Register(readOnlyProbe, registered)
	if got := resolver.Service(readOnlyProbe); got != crud.Service(registered) {
		t.Fatal("a registered service must win over the generic fallback")
	}
}

func TestDeleteGuardsImportedRecords(t *testing.T) {
	registerProbes()
	repo := testutil.NewMockEntityRepository()
	repo.Seed(probe,
		map[string]any{"id": "plain", "tenant_id": "t1", "company_id": "c1"},
		map[string]any{"id": "imported", "tenant_id": "t1", "company_id": "c1", "import_batch_id": "batch-7"},
	)
	port := crud.NewCRUDPort(repo)
	resolver := entityaccess.NewResolver(crud.NewServiceRegistry(), port, nil, nil, testutil.BusOutbox{}, testutil.NoOpTxManager{})
	key := entitypolicy.NormalizeEntity(probe)

	withoutImportRight := entityaccess.New(port, testutil.NoOpTxManager{}, grants{allowed: map[string]bool{key + ":delete": true}}, resolver)
	if err := withoutImportRight.Delete(staff(), probe, "imported"); !apperr.IsForbidden(err) {
		t.Fatalf("deleting an imported record needs importhistory:delete, got %v", err)
	}
	if err := withoutImportRight.Delete(staff(), probe, "plain"); err != nil {
		t.Fatalf("a record no import created is not guarded: %v", err)
	}

	withImportRight := entityaccess.New(port, testutil.NoOpTxManager{}, grants{allowed: map[string]bool{
		key + ":delete": true, "importhistory:delete": true,
	}}, resolver)
	if err := withImportRight.Delete(staff(), probe, "imported"); err != nil {
		t.Fatalf("importhistory:delete allows it: %v", err)
	}
}

// countsOnRequest is a repository that, like the Postgres one, counts a list
// only when its filters ask for the total.
type countsOnRequest struct{ *testutil.MockEntityRepository }

func (r countsOnRequest) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	rows, total, err := r.MockEntityRepository.List(ctx, entity, filters, limit, offset)
	if !pagination.WantsTotal(filters) {
		total = 0
	}
	return rows, total, err
}

// List promises the total with the page: a workflow "find records" step
// reports it, and the caller's filters cannot ask for it themselves.
func TestListReturnsTheTotal(t *testing.T) {
	registerProbes()
	repo := testutil.NewMockEntityRepository()
	repo.Seed(probe,
		map[string]any{"id": "a", "tenant_id": "t1", "company_id": "c1", "status": "open"},
		map[string]any{"id": "b", "tenant_id": "t1", "company_id": "c1", "status": "open"},
		map[string]any{"id": "c", "tenant_id": "t1", "company_id": "c1", "status": "open"},
	)
	port := crud.NewCRUDPort(countsOnRequest{repo})
	resolver := entityaccess.NewResolver(crud.NewServiceRegistry(), port, nil, nil, testutil.BusOutbox{}, testutil.NoOpTxManager{})
	svc := entityaccess.New(port, testutil.NoOpTxManager{}, grants{}, resolver)

	rows, total, err := svc.List(staff(), probe, map[string]any{"status": "open"}, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || total != 3 {
		t.Fatalf("page of %d rows with total %d, want 2 rows of 3", len(rows), total)
	}
	if _, _, err := svc.List(staff(), probe, map[string]any{"include_total": true}, 2, 0); !apperr.IsBadRequest(err) {
		t.Fatalf("include_total is not a client filter, got %v", err)
	}
}

// asksFor records the filters a list reached the repository with.
type asksFor struct {
	*testutil.MockEntityRepository
	filters map[string]any
}

func (r *asksFor) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	r.filters = maps.Clone(filters)
	delete(filters, "__full_row")
	return r.MockEntityRepository.List(ctx, entity, filters, limit, offset)
}

// The repository lists the big entities with a lean column set unless asked
// for whole rows. A workflow that listed invoices and then read their lines or
// currency got null, while the same node reading one invoice by id had them.
func TestListAsksForWholeRows(t *testing.T) {
	const probe = "EntityAccessFullRowProbe"
	repo := &asksFor{MockEntityRepository: testutil.NewMockEntityRepository()}
	repo.Seed(probe, map[string]any{"id": "a", "tenant_id": "t1", "company_id": "c1", "status": "open"})
	port := crud.NewCRUDPort(repo)
	resolver := entityaccess.NewResolver(crud.NewServiceRegistry(), port, nil, nil, testutil.BusOutbox{}, testutil.NoOpTxManager{})
	svc := entityaccess.New(port, testutil.NoOpTxManager{}, grants{}, resolver)

	rows, _, err := svc.List(staff(), probe, map[string]any{"status": "open"}, 10, 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows=%v err=%v, want the one open record", rows, err)
	}
	if full, _ := repo.filters["__full_row"].(bool); !full {
		t.Fatalf("the repository was asked with %v, want __full_row", repo.filters)
	}
}

// The tenants table has no tenant_id for the repository to scope a read by id
// with: the entity API reaches only the caller's own tenant row.
func TestTenantRowIsReachableOnlyByItsOwnTenant(t *testing.T) {
	entityregistry.Register(entityregistry.EntityDefinition{Name: "Tenant", TableName: "tenants"})
	entitypolicy.Register("tenant", entitypolicy.Behavior{Archivable: true})
	entitypolicy.RegisterEntitySupport("tenant", entitypolicy.SupportImplemented)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("tenant", map[string]any{"id": "t1", "name": "Own"}, map[string]any{"id": "t2", "name": "Other"})
	port := crud.NewCRUDPort(repo)
	resolver := entityaccess.NewResolver(crud.NewServiceRegistry(), port, nil, nil, testutil.BusOutbox{}, testutil.NoOpTxManager{})
	svc := entityaccess.New(port, testutil.NoOpTxManager{}, grants{}, resolver)

	if row, err := svc.Get(staff(), "Tenant", "t1"); err != nil || row["name"] != "Own" {
		t.Fatalf("a caller reads its own tenant: %v %v", row, err)
	}
	if _, err := svc.Get(staff(), "Tenant", "t2"); !apperr.IsForbidden(err) {
		t.Fatalf("another tenant's row is out of scope, got %v", err)
	}
	if _, err := svc.Update(staff(), "Tenant", "t2", map[string]any{"name": "Taken"}); !apperr.IsForbidden(err) {
		t.Fatalf("another tenant's row cannot be updated, got %v", err)
	}
	operator := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "op", Role: "platform_admin"})
	if _, err := svc.Get(operator, "Tenant", "t2"); err != nil {
		t.Fatalf("a platform operator reaches every tenant: %v", err)
	}
}

// wildcard is an authorization port that, like the tenant_admin and
// company_admin roles, grants every action on every resource.
type wildcard struct{ grants }

func (wildcard) CheckPermission(context.Context, string, string) error { return nil }

// The platform's logic and workflow templates are shared by every tenant and
// live in tables with no tenant column: a tenant's wildcard grant does not
// reach them through the generic entity API, a platform operator's does.
func TestPlatformTemplatesAreForPlatformOperatorsOnly(t *testing.T) {
	tenantAdmin := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "tenant_admin"})
	operator := tenant.WithScope(context.Background(), tenant.Scope{UserID: "op", Role: "platform_admin"})
	for _, entity := range []string{"PlatformLogicTemplate", "platformworkflowtemplate"} {
		for _, action := range []string{plugincaps.ActionView, plugincaps.ActionCreate, plugincaps.ActionEdit, plugincaps.ActionDelete} {
			if err := entityaccess.CheckPermission(tenantAdmin, wildcard{}, entity, action); !apperr.IsForbidden(err) {
				t.Errorf("a tenant admin must not %s %s, got %v", action, entity, err)
			}
			if err := entityaccess.CheckPermission(operator, wildcard{}, entity, action); err != nil {
				t.Errorf("a platform operator may %s %s: %v", action, entity, err)
			}
		}
	}
}

// A private workflow is hidden from users it is not shared with, and a run's
// parameters are masked, by the workflow module's own API. The generic entity
// API applies neither rule: GET /entities/Workflow/{id} returned the graph of
// another user's private workflow to anyone holding workflow:view, and PUT
// stored a graph without validating it or syncing its triggers.
func TestWorkflowsAreNotServedByTheGenericEntityAPI(t *testing.T) {
	tenantAdmin := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "tenant_admin"})
	// TenantLogicTemplate: companies without a published rule of their own run
	// the tenant's template, so a generic write to it would go live unapproved.
	for _, entity := range []string{"Workflow", "WorkflowExecution", "TenantLogicTemplate"} {
		for _, action := range []string{plugincaps.ActionView, plugincaps.ActionCreate, plugincaps.ActionEdit, plugincaps.ActionDelete} {
			if err := entityaccess.CheckPermission(tenantAdmin, wildcard{}, entity, action); !apperr.IsForbidden(err) {
				t.Errorf("a tenant user must not %s %s through the generic entity API, got %v", action, entity, err)
			}
		}
	}
}

// scopedToOwnStore passes rows of the caller's own store only.
type scopedToOwnStore struct{ grants }

func (scopedToOwnStore) PassesDataScope(_ context.Context, _ string, row map[string]any) bool {
	store, ok := row["store_id"]
	return !ok || store == "s1"
}

// A revision copies the revised record: the caller reads it only where they
// may view that entity and the record falls in their data scope.
func TestRevisionRowsFollowTheRevisedRecordsAccess(t *testing.T) {
	auth := scopedToOwnStore{grants{allowed: map[string]bool{"entityrevisions:view": true, "product:view": true}}}
	svc := entityaccess.New(nil, nil, auth, nil)
	ctx := staff()
	rows := []map[string]any{
		{"id": "r1", "entity_name": "Product", "new_data": map[string]any{"id": "p1", "store_id": "s1"}},
		{"id": "r2", "entity_name": "Product", "previous_data": map[string]any{"id": "p2", "store_id": "s2"}},
		{"id": "r3", "entity_name": "Employee", "new_data": map[string]any{"id": "e1", "salary": 9000}},
	}
	for _, name := range []string{"EntityRevisions", "entity_revision", " ENTITY-REVISIONS "} {
		t.Run(name, func(t *testing.T) {
			got := svc.ReadableRows(ctx, name, rows)
			if len(got) != 1 || got[0]["id"] != "r1" {
				t.Fatalf("readable revisions = %v, want only r1", got)
			}
		})
	}
}

// hides is an authorization port that hides one field.
type hides struct {
	grants
	field string
}

func (h hides) StripReadRestrictedFields(_ context.Context, _ string, row map[string]any) map[string]any {
	row = maps.Clone(row)
	delete(row, h.field)
	return row
}

func TestShowsFieldsNoticesAHiddenAmount(t *testing.T) {
	row := map[string]any{"total": 114.0, "tax_exempt": true, "city": "Cairo", "note": " ", "tax": nil}
	for field, shown := range map[string]bool{"total": false, "tax_exempt": false, "city": false, "note": true, "tax": true, "other": true} {
		port := crud.NewCRUDPort(testutil.NewMockEntityRepository())
		svc := entityaccess.New(port, testutil.NoOpTxManager{}, hides{field: field}, nil)
		if got := svc.ShowsFields(staff(), "Invoice", row, []string{"total", "tax_exempt", "city", "note", "tax"}); got != shown {
			t.Errorf("hiding %s: shown %v, want %v", field, got, shown)
		}
	}
}

// trail keeps what the audit trail is told.
type trail struct {
	audit.NullWriter
	kept []string
}

func (t *trail) WriteCreate(_ context.Context, entity, id string, _ map[string]any) {
	t.kept = append(t.kept, "create "+entity+" "+id)
}

func (t *trail) WriteUpdate(_ context.Context, entity, id string, _, _ map[string]any) {
	t.kept = append(t.kept, "update "+entity+" "+id)
}

func (t *trail) WriteDelete(_ context.Context, entity, id string, _ map[string]any) {
	t.kept = append(t.kept, "delete "+entity+" "+id)
}

type announced struct {
	testutil.BusOutbox
	types []string
}

func (o *announced) Enqueue(_ context.Context, event events.Event) error {
	entity, _ := event.Payload["entity_type"].(string)
	o.types = append(o.types, entity)
	return nil
}

// A record type whose module registered no service is changed through the
// generic one. The audit trail, the events and the company's rules must know
// of it as of any other, by its own name and not by the caller's spelling.
func TestARecordWithoutAServiceOfItsOwnLeavesATrail(t *testing.T) {
	registerProbes()
	repo := testutil.NewMockEntityRepository()
	repo.Seed(probe, map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "status": "open"})
	written, outbox := &trail{}, &announced{}
	registry := crud.NewServiceRegistry()
	registry.SetAudit(written)
	service := entityaccess.NewResolver(registry, crud.NewCRUDPort(repo), nil, nil, outbox, testutil.NoOpTxManager{}).Service("entity_access_probe")

	if _, err := service.Create(staff(), map[string]any{"id": "p2", "status": "open"}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Update(staff(), "p1", map[string]any{"status": "closed"}); err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(staff(), "p1"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"create " + probe + " p2", "update " + probe + " p1", "delete " + probe + " p1"}; !slices.Equal(written.kept, want) {
		t.Errorf("the audit trail has %v, want %v", written.kept, want)
	}
	if want := []string{probe, probe, probe}; !slices.Equal(outbox.types, want) {
		t.Errorf("the events are about %v, want %v", outbox.types, want)
	}
}
