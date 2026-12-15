package workflow

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The probe entities exist only in these tests: a writable lifecycle entity
// with a narrow filter allowlist and page cap, and a read-only one.
const (
	probeEntity         = "WorkflowAdapterProbe"
	probeReadOnlyEntity = "WorkflowAdapterReadOnlyProbe"
	probePageCap        = 3
)

func registerProbeEntities(t *testing.T) {
	t.Helper()
	entityregistry.Register(entityregistry.EntityDefinition{Name: probeEntity, TableName: "workflow_adapter_probes"})
	entityregistry.Register(entityregistry.EntityDefinition{Name: probeReadOnlyEntity, TableName: "workflow_adapter_ro_probes", ReadOnly: true})
	entitypolicy.Register(probeEntity, entitypolicy.Behavior{
		TenantScoped: true, CompanyScoped: true,
		AllowedFilterFields: entitypolicy.MergeDefaultFilterFields("owner_ref"),
		ListMaxPageSize:     probePageCap,
	})
	entitypolicy.Register(probeReadOnlyEntity, entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})
	entitypolicy.RegisterEntitySupport(probeEntity, entitypolicy.SupportImplemented)
	entitypolicy.RegisterEntitySupport(probeReadOnlyEntity, entitypolicy.SupportImplemented)
}

// policyAuthz is an authorization port with explicit rules: which role holds
// which permission, which roles see only the rows they created, which fields
// a role may neither read nor write, and which role each user holds.
type policyAuthz struct {
	plugincaps.AuthorizationPort
	grants  map[string]bool     // "role:resource:action"
	ownOnly map[string]bool     // role → sees only rows with created_by = the user
	hidden  map[string][]string // role → fields it may not read or write
	roles   map[string]string   // user id → role
}

func (a policyAuthz) CheckPermission(ctx context.Context, resource, action string) error {
	role := tenant.FromContext(ctx).Role
	if a.grants[role+":"+strings.ToLower(resource)+":"+action] {
		return nil
	}
	return apperr.Forbidden("denied")
}

func (a policyAuthz) ContextForUser(ctx context.Context, req plugincaps.AuthorizeRequest) (context.Context, error) {
	role, ok := a.roles[req.UserID]
	if !ok {
		return nil, apperr.Forbidden("user has no active role in this tenant/company")
	}
	return tenant.WithScope(ctx, tenant.Scope{
		TenantID: req.TenantID, CompanyID: req.CompanyID, UserID: req.UserID, Role: role,
	}), nil
}

func (a policyAuthz) PassesDataScope(ctx context.Context, _ string, row map[string]any) bool {
	scope := tenant.FromContext(ctx)
	return !a.ownOnly[scope.Role] || row["created_by"] == scope.UserID
}

func (a policyAuthz) ApplyDataScopeToFilters(ctx context.Context, _ string, filters map[string]any) map[string]any {
	scope := tenant.FromContext(ctx)
	if a.ownOnly[scope.Role] {
		filters["created_by"] = scope.UserID
	}
	return filters
}

func (a policyAuthz) strip(ctx context.Context, row map[string]any) map[string]any {
	out := make(map[string]any, len(row))
	for k, v := range row {
		out[k] = v
	}
	for _, field := range a.hidden[tenant.FromContext(ctx).Role] {
		delete(out, field)
	}
	return out
}

func (a policyAuthz) StripUnpermittedFields(ctx context.Context, _ string, data map[string]any, _ string) map[string]any {
	return a.strip(ctx, data)
}

func (a policyAuthz) StripReadRestrictedFields(ctx context.Context, _ string, row map[string]any) map[string]any {
	return a.strip(ctx, row)
}

type adapterFixture struct {
	adapter *erpAdapter
	repo    *testutil.MockEntityRepository
	// locked records every row lock the adapter took, as "entity:id".
	locked *[]string
}

// lockRecordingPort records ListForUpdate calls on top of a CRUD port.
type lockRecordingPort struct {
	plugincaps.CRUDPort
	locked *[]string
}

func (p lockRecordingPort) ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	ids, _ := filters["id"].(map[string]any)
	for _, id := range ids["$in"].([]any) {
		*p.locked = append(*p.locked, entity+":"+id.(string))
	}
	return p.CRUDPort.ListForUpdate(ctx, entity, filters, limit, offset)
}

func newAdapterFixture(t *testing.T, authz plugincaps.AuthorizationPort) adapterFixture {
	t.Helper()
	registerProbeEntities(t)
	repo := testutil.NewMockEntityRepository()
	locked := &[]string{}
	port := lockRecordingPort{CRUDPort: crud.NewCRUDPort(repo), locked: locked}
	services := entityaccess.NewResolver(crud.NewServiceRegistry(), port, nil, nil, testutil.BusOutbox{}, testutil.NoOpTxManager{})
	return adapterFixture{
		adapter: &erpAdapter{
			authz:     authz,
			access:    entityaccess.New(port, testutil.NoOpTxManager{}, authz, services),
			functions: func() *functions.Registry { return nil },
			owners:    func() pluginOwners { return pluginOwners{} },
		},
		repo:   repo,
		locked: locked,
	}
}

func probeAuthz() policyAuthz {
	resource := strings.ToLower(probeEntity)
	readOnly := strings.ToLower(probeReadOnlyEntity)
	return policyAuthz{
		grants: map[string]bool{
			"manager:" + resource + ":view": true, "manager:" + resource + ":create": true,
			"manager:" + resource + ":edit": true, "manager:" + resource + ":delete": true,
			"manager:" + readOnly + ":view": true, "manager:" + readOnly + ":edit": true,
			"rep:" + resource + ":view": true, "rep:" + resource + ":edit": true,
			"viewer:" + resource + ":view": true,
		},
		ownOnly: map[string]bool{"rep": true},
		hidden:  map[string][]string{"rep": {"cost"}},
		roles:   map[string]string{"owner-manager": "manager", "owner-rep": "rep"},
	}
}

func userCtx(userID, role string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: userID, Role: role})
}

// ownerCtx is an automated run (no signed-in user) acting for a workflow owner.
func ownerCtx(ownerID string) context.Context {
	system := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	return nodes.WithActingUser(system, ownerID)
}

func seedProbes(repo *testutil.MockEntityRepository) {
	repo.Seed(probeEntity,
		map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "created_by": "owner-rep", "name": "mine", "cost": 5.0},
		map[string]any{"id": "p2", "tenant_id": "t1", "company_id": "c1", "created_by": "someone-else", "name": "theirs", "cost": 9.0},
		map[string]any{"id": "p3", "tenant_id": "t1", "company_id": "c1", "created_by": "owner-rep", "name": "mine too", "cost": 7.0},
		map[string]any{"id": "p4", "tenant_id": "t1", "company_id": "c1", "created_by": "owner-rep", "name": "mine three", "cost": 1.0},
		map[string]any{"id": "p5", "tenant_id": "t1", "company_id": "c1", "created_by": "owner-rep", "name": "mine four", "cost": 2.0},
	)
}

func TestERPAdapterRefusesRunWithoutPrincipal(t *testing.T) {
	f := newAdapterFixture(t, probeAuthz())
	seedProbes(f.repo)
	system := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if _, err := f.adapter.Get(system, probeEntity, "p1"); !apperr.IsForbidden(err) {
		t.Fatalf("a run with no user and no owner must be refused, got %v", err)
	}
	if _, err := f.adapter.Get(ownerCtx("removed-user"), probeEntity, "p1"); !apperr.IsForbidden(err) {
		t.Fatalf("an owner without a role must not fall back to system access, got %v", err)
	}
}

func TestERPAdapterChecksEntityPermissionOfThePrincipal(t *testing.T) {
	f := newAdapterFixture(t, probeAuthz())
	seedProbes(f.repo)
	if _, err := f.adapter.Get(userCtx("u-viewer", "viewer"), probeEntity, "p1"); err != nil {
		t.Fatalf("a viewer may read: %v", err)
	}
	_, err := f.adapter.Update(userCtx("u-viewer", "viewer"), probeEntity, "p1", map[string]any{"name": "x"})
	if !apperr.IsForbidden(err) || !strings.Contains(err.Error(), "workflow run") {
		t.Fatalf("a viewer editing through a workflow must be forbidden with the subject named, got %v", err)
	}
	if err := f.adapter.Delete(ownerCtx("owner-rep"), probeEntity, "p1"); !apperr.IsForbidden(err) || !strings.Contains(err.Error(), "workflow owner") {
		t.Fatalf("an owner without delete must be forbidden as the owner, got %v", err)
	}
	if _, err := f.adapter.Get(userCtx("u1", "manager"), "NoSuchWorkflowEntity", "x"); !apperr.IsNotFound(err) {
		t.Fatalf("an entity no module registers must be unknown, got %v", err)
	}
}

func TestERPAdapterAppliesOwnerDataScopeAndFieldPermissions(t *testing.T) {
	f := newAdapterFixture(t, probeAuthz())
	seedProbes(f.repo)
	ctx := ownerCtx("owner-rep")

	if _, err := f.adapter.Get(ctx, probeEntity, "p2"); !apperr.IsForbidden(err) {
		t.Fatalf("a record outside the owner's data scope must be refused, got %v", err)
	}
	mine, err := f.adapter.Get(ctx, probeEntity, "p1")
	if err != nil {
		t.Fatalf("own record: %v", err)
	}
	if _, leaked := mine["cost"]; leaked {
		t.Fatalf("a field the owner may not read must be stripped, got %#v", mine)
	}

	items, total, err := f.adapter.List(ctx, probeEntity, nil, 100, 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if total != 4 {
		t.Fatalf("total must count only the owner's rows, got %d", total)
	}
	if len(items) != probePageCap {
		t.Fatalf("a page must be clamped to the entity maximum %d, got %d rows", probePageCap, len(items))
	}
	for _, item := range items {
		if item["created_by"] != "owner-rep" {
			t.Fatalf("a row outside the data scope leaked: %#v", item)
		}
		if _, leaked := item["cost"]; leaked {
			t.Fatalf("hidden field leaked in a list row: %#v", item)
		}
	}

	if _, err := f.adapter.Update(ctx, probeEntity, "p2", map[string]any{"name": "hijacked"}); !apperr.IsForbidden(err) {
		t.Fatalf("updating a record outside the data scope must be refused, got %v", err)
	}
	if _, err := f.adapter.Update(ctx, probeEntity, "p1", map[string]any{"name": "renamed", "cost": 0.01}); err != nil {
		t.Fatalf("update own record: %v", err)
	}
	stored, _ := f.repo.Get(userCtx("u1", "manager"), probeEntity, "p1")
	if stored["name"] != "renamed" || stored["cost"] != 5.0 {
		t.Fatalf("a field the owner may not write must be dropped from the patch, stored %#v", stored)
	}

	if items, _, err := f.adapter.List(userCtx("u1", "manager"), probeEntity, nil, 2, 0); err != nil || len(items) != 2 {
		t.Fatalf("a manager sees every row within the page: %d rows, err %v", len(items), err)
	}
}

func TestERPAdapterValidatesListFilters(t *testing.T) {
	f := newAdapterFixture(t, probeAuthz())
	seedProbes(f.repo)
	ctx := userCtx("u1", "manager")
	if _, _, err := f.adapter.List(ctx, probeEntity, map[string]any{"cost": 5.0}, 10, 0); apperr.HTTPStatus(err) != 400 {
		t.Fatalf("a filter outside the entity allowlist must be a bad request, got %v", err)
	}
	if _, _, err := f.adapter.List(ctx, probeEntity, map[string]any{"owner_ref": "x", "status": "open"}, 10, 0); err != nil {
		t.Fatalf("allowlisted filters must pass: %v", err)
	}
}

// ForecastModel is a lifecycle entity (its status moves only through its own
// functions), so the generic-write policy reads the stored row and the write
// must hold the row lock the lifecycle functions take.
func TestERPAdapterLocksTheLifecycleRowItWrites(t *testing.T) {
	const lifecycleEntity = "ForecastModel"
	authz := probeAuthz()
	for _, action := range []string{plugincaps.ActionView, plugincaps.ActionEdit, plugincaps.ActionDelete} {
		authz.grants["manager:forecastmodel:"+action] = true
	}
	f := newAdapterFixture(t, authz)
	entityregistry.Register(entityregistry.EntityDefinition{Name: lifecycleEntity, TableName: "forecast_models"})
	entitypolicy.RegisterEntitySupport(lifecycleEntity, entitypolicy.SupportImplemented)
	f.repo.Seed(lifecycleEntity,
		map[string]any{"id": "m1", "tenant_id": "t1", "company_id": "c1", "status": "draft"},
		map[string]any{"id": "m2", "tenant_id": "t1", "company_id": "c1", "status": "draft"},
		map[string]any{"id": "m3", "tenant_id": "t1", "company_id": "c1", "status": "published"},
	)
	ctx := userCtx("u1", "manager")
	if _, err := f.adapter.Update(ctx, lifecycleEntity, "m1", map[string]any{"name": "locked write"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := f.adapter.Delete(ctx, lifecycleEntity, "m2"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	want := lifecycleEntity + ":m1," + lifecycleEntity + ":m2"
	if got := strings.Join(*f.locked, ","); got != want {
		t.Fatalf("update and delete must lock the stored row first, locked %q", got)
	}
	if _, err := f.adapter.Update(ctx, lifecycleEntity, "m1", map[string]any{"status": "published"}); !apperr.IsForbidden(err) {
		t.Fatalf("a lifecycle status must not move through a generic update, got %v", err)
	}
	// A conflict, not a 403: the refusal names the status and the way out.
	if err := f.adapter.Delete(ctx, lifecycleEntity, "m3"); !apperr.IsConflict(err) {
		t.Fatalf("a record a lifecycle function already moved must not be deleted, got %v", err)
	}
}

func TestERPAdapterRefusesWritesToReadOnlyEntities(t *testing.T) {
	f := newAdapterFixture(t, probeAuthz())
	f.repo.Seed(probeReadOnlyEntity, map[string]any{"id": "r1", "tenant_id": "t1", "company_id": "c1"})
	ctx := userCtx("u1", "manager")
	if _, err := f.adapter.Get(ctx, probeReadOnlyEntity, "r1"); err != nil {
		t.Fatalf("a read-only entity is readable: %v", err)
	}
	_, err := f.adapter.Update(ctx, probeReadOnlyEntity, "r1", map[string]any{"name": "x"})
	if apperr.HTTPStatus(err) != 405 {
		t.Fatalf("a generic write of a read-only entity must be refused like the entity API does, got %v", err)
	}
}

func TestERPAdapterGatesDisabledPlugins(t *testing.T) {
	f := newAdapterFixture(t, probeAuthz())
	seedProbes(f.repo)
	f.adapter.owners = func() pluginOwners {
		return pluginOwners{
			entities:  map[string]string{entitypolicy.NormalizeEntity(probeEntity): "probes"},
			functions: map[string]string{"probeReport": "probes"},
		}
	}
	f.adapter.pluginEnabled = func(_ context.Context, tenantID, pluginID string) (bool, error) {
		return !(tenantID == "t1" && pluginID == "probes"), nil
	}
	registry := functions.NewRegistry()
	registry.RegisterFunc("probeReport", func(context.Context, json.RawMessage) (any, error) { return "ran", nil }, functions.WithAllowAll())
	f.adapter.functions = func() *functions.Registry { return registry }

	ctx := userCtx("u1", "manager")
	if _, err := f.adapter.Get(ctx, probeEntity, "p1"); !apperr.IsForbidden(err) || !strings.Contains(err.Error(), "not enabled") {
		t.Fatalf("an entity of a disabled plugin must be refused, got %v", err)
	}
	if _, err := f.adapter.Call(ctx, "probeReport", nil); !apperr.IsForbidden(err) || !strings.Contains(err.Error(), "not enabled") {
		t.Fatalf("a function of a disabled plugin must be refused, got %v", err)
	}
}

func TestERPAdapterCallRunsFunctionsUnderTheirPermission(t *testing.T) {
	authz := probeAuthz()
	authz.grants["manager:probe:approve"] = true
	f := newAdapterFixture(t, authz)

	type approveRequest struct {
		ID string `json:"id"`
	}
	var ranAs tenant.Scope
	registry := functions.NewRegistry()
	functions.RegisterTyped(registry, "approveProbe", func(ctx context.Context, req approveRequest) (map[string]any, error) {
		ranAs = tenant.FromContext(ctx)
		return map[string]any{"id": req.ID, "status": "approved", "lines": 2}, nil
	}, functions.WithPermission("probe", plugincaps.ActionApprove))
	registry.RegisterFunc("undeclaredProbe", func(context.Context, json.RawMessage) (any, error) { return nil, nil })
	registry.RegisterFunc("failingProbe", func(context.Context, json.RawMessage) (any, error) {
		return map[string]any{"success": false, "error": "period is closed"}, nil
	}, functions.WithAllowAll())
	f.adapter.functions = func() *functions.Registry { return registry }

	result, err := f.adapter.Call(ownerCtx("owner-manager"), "approveProbe", map[string]any{"id": "p1"})
	if err != nil {
		t.Fatalf("the owner holds probe:approve: %v", err)
	}
	record, _ := result.(map[string]any)
	if record["status"] != "approved" || record["lines"] != 2.0 {
		t.Fatalf("the result must come back in plain JSON shape, got %#v", result)
	}
	if ranAs.UserID != "owner-manager" || ranAs.Role != "manager" {
		t.Fatalf("the function must run as the workflow owner, ran as %#v", ranAs)
	}

	if _, err := f.adapter.Call(ownerCtx("owner-rep"), "approveProbe", map[string]any{"id": "p1"}); !apperr.IsForbidden(err) {
		t.Fatalf("an owner without the function's permission must be refused, got %v", err)
	}
	if _, err := f.adapter.Call(userCtx("u1", "manager"), "undeclaredProbe", nil); !apperr.IsForbidden(err) {
		t.Fatalf("a function without a permission policy must be refused, got %v", err)
	}
	if _, err := f.adapter.Call(userCtx("u1", "manager"), "noSuchFunction", nil); !apperr.IsNotFound(err) {
		t.Fatalf("an unregistered function must be not found, got %v", err)
	}
	_, err = f.adapter.Call(userCtx("u1", "manager"), "failingProbe", nil)
	if err == nil || !strings.Contains(err.Error(), "period is closed") {
		t.Fatalf("a function that reports its own failure must fail the call with its message, got %v", err)
	}
}

func TestNewERPAdapterNeedsTheEntityInfrastructure(t *testing.T) {
	port := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	for name, deps := range map[string]ServiceDeps{
		"no CRUD port":           {TxMgr: testutil.NoOpTxManager{}, Outbox: testutil.BusOutbox{}},
		"no transaction manager": {CRUD: port, Outbox: testutil.BusOutbox{}},
		"no outbox":              {CRUD: port, TxMgr: testutil.NoOpTxManager{}},
	} {
		if newERPAdapter(deps) != nil {
			t.Fatalf("%s: a half-wired service must leave the ERP nodes unconfigured", name)
		}
	}
	adapter := newERPAdapter(ServiceDeps{CRUD: port, TxMgr: testutil.NoOpTxManager{}, Outbox: testutil.BusOutbox{}})
	if adapter == nil {
		t.Fatal("a fully wired service must get an ERP adapter")
	}
	// Without a function registry the action and report nodes fail clearly.
	if _, err := adapter.Call(userCtx("u1", "manager"), "approveExpense", nil); !apperr.IsNotFound(err) {
		t.Fatalf("want a not-available error, got %v", err)
	}
}
