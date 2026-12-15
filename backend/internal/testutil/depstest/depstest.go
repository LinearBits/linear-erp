// Package depstest builds the pluginkit.ServiceDeps a module unit test runs
// against. Production boot sets every ServiceDeps field, and modules rely on
// that; New sets each one to a test double so a test only overrides what it
// exercises. It lives outside internal/testutil so packages that
// internal/platform/pluginkit depends on can keep importing testutil.
package depstest

import (
	"context"
	"reflect"
	"sync"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// New returns ServiceDeps over crud with: the test configuration, the wall
// clock, the hardened egress client, a fresh capability registry, a no-op
// transaction manager, an event bus with an outbox that delivers to it at
// once, an audit writer that discards, a company-access checker that allows
// every company, an entity CRUD binder that records bindings, and every
// plugin enabled. Register capability fakes on deps.Registry after building
// the service under test: production registers capabilities after every
// module is built.
func New(crud plugincaps.CRUDPort) pluginkit.ServiceDeps {
	bus := events.NewBus()
	return pluginkit.ServiceDeps{
		Config:        testutil.Config(),
		Clock:         pluginkit.SystemClock{},
		EgressPort:    pluginkit.NewSafeEgress(0),
		TxMgr:         testutil.NoOpTxManager{},
		EventBus:      bus,
		Outbox:        testutil.BusOutbox{Bus: bus},
		Audit:         DiscardAudit{},
		Registry:      pluginkit.NewServiceRegistry(),
		CRUD:          crud,
		EntityCRUD:    &Binder{},
		CompanyAccess: AllowCompanyAccess{},
		PluginEnabled: AllPluginsEnabled,
	}
}

// Complete returns deps with every unset field set as New(deps.CRUD) sets it;
// an unset CRUD is an empty in-memory entity store. When deps sets EventBus
// but not Outbox, the outbox publishes to that bus; when it sets DB but not
// ReadPool, reads use DB, as they do at boot without a read replica.
func Complete(deps pluginkit.ServiceDeps) pluginkit.ServiceDeps {
	if deps.ReadPool == nil && deps.DB != nil {
		deps.ReadPool = deps.DB
	}
	if deps.CRUD == nil {
		deps.CRUD = crud.NewCRUDPort(testutil.NewMockEntityRepository())
	}
	if deps.Outbox == nil && deps.EventBus != nil {
		deps.Outbox = testutil.BusOutbox{Bus: deps.EventBus}
	}
	defaults := reflect.ValueOf(New(deps.CRUD))
	out := reflect.ValueOf(&deps).Elem()
	for i := range out.NumField() {
		if field := out.Field(i); field.CanSet() && field.IsZero() {
			field.Set(defaults.Field(i))
		}
	}
	return deps
}

// Stored returns Complete deps over an in-memory entity store holding rows of
// entity, with an entity CRUD service for entity registered in the default
// CRUD registry for the duration of t. A lifecycle function run on these deps
// loads, locks and persists a row by id as it does against the database.
func Stored(t testing.TB, entity string, rows ...map[string]any) (pluginkit.ServiceDeps, *testutil.MockEntityRepository) {
	t.Helper()
	repo := testutil.NewMockEntityRepository()
	repo.Seed(entity, rows...)
	deps := Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)})
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	crud.Register(entity, crud.NewEntityService(entity, "test", deps))
	return deps, repo
}

// DiscardAudit is an audit.Writer that records nothing.
type DiscardAudit struct{}

func (DiscardAudit) WriteEntry(context.Context, audit.Entry)                       {}
func (DiscardAudit) Write(context.Context, string, string, string, map[string]any) {}
func (DiscardAudit) WriteCreate(context.Context, string, string, map[string]any)   {}
func (DiscardAudit) WriteUpdate(context.Context, string, string, map[string]any, map[string]any) {
}
func (DiscardAudit) WriteDelete(context.Context, string, string, map[string]any) {}

var _ audit.Writer = DiscardAudit{}

// AllowCompanyAccess grants every user access to every company.
type AllowCompanyAccess struct{}

// CheckUserCompanyAccess always allows.
func (AllowCompanyAccess) CheckUserCompanyAccess(context.Context, string, string, string) (bool, error) {
	return true, nil
}

// AllPluginsEnabled reports every plugin enabled for every tenant.
func AllPluginsEnabled(context.Context, string, string) (bool, error) { return true, nil }

// Binder is a pluginkit.EntityCRUDBinder that records the bound services.
type Binder struct {
	mu       sync.Mutex
	Services map[string]any
}

// Register records service under entityName.
func (b *Binder) Register(entityName string, service any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.Services == nil {
		b.Services = map[string]any{}
	}
	b.Services[entityName] = service
}
