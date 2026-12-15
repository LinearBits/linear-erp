package collaboration

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/collaboration/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestRegisterCRUDServicesBindsGuardedEntities(t *testing.T) {
	previous := crud.DefaultRegistry()
	isolated := crud.NewServiceRegistry()
	crud.SetDefaultRegistryForTest(isolated)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })

	deps := depstest.Complete(pluginkit.ServiceDeps{Config: testutil.Config()})
	deps.EntityCRUD = isolated.Binder()
	RegisterCRUDServices(deps)

	for _, entity := range []string{"Task", "TaskTemplate", "Comment"} {
		registered := isolated.Get(entity)
		if registered == nil {
			t.Fatalf("%s generic CRUD service was not registered", entity)
		}
		configured, ok := registered.(interface{ Config() crud.EntityConfig })
		if !ok {
			t.Fatalf("%s CRUD service does not expose entity config", entity)
		}
		if got := configured.Config().Module; got != "collaboration" {
			t.Fatalf("%s module = %q, want collaboration", entity, got)
		}
	}
}

func TestManifestOwnsItsEntitiesAndIsSwitchable(t *testing.T) {
	if err := collaborationManifest.Validate(); err != nil {
		t.Fatalf("manifest invalid: %v", err)
	}
	if collaborationManifest.Core || !collaborationManifest.EnabledByDefault || !collaborationManifest.MountAtRoot {
		t.Fatalf("collaboration must be a switchable, default-on suite module at the API root: %+v", collaborationManifest)
	}
	want := map[string]string{"task": "tasks", "tasktemplate": "task_templates", "comment": "comments"}
	for _, entity := range collaborationManifest.Entities {
		if table, ok := want[entity.Name]; ok {
			if entity.Table != table {
				t.Fatalf("%s table = %q, want %q", entity.Name, entity.Table, table)
			}
			delete(want, entity.Name)
		}
	}
	if len(want) > 0 {
		t.Fatalf("collaboration manifest is missing entities %v", want)
	}
}

// The member lookups follow the flow each serves, not users:view: the @ list
// needs comment:create, the assignee picker task:assign. Both only read.
func TestMemberLookupsFollowTheRightOfTheFlowTheyServe(t *testing.T) {
	registry := functions.NewRegistry()
	(&Module{members: service.NewMemberDirectory(pluginkit.ServiceDeps{})}).RegisterFunctions(registry)
	for name, want := range map[string]functions.Permission{
		"listMentionableMembers": {Resource: "comment", Action: "create"},
		"listAssignableMembers":  {Resource: "task", Action: "assign"},
	} {
		got, ok := registry.GetPermission(name)
		if !ok || got != want {
			t.Errorf("%s permission = %+v (registered %v), want %+v", name, got, ok, want)
		}
		if !registry.IsReadOnly(name) {
			t.Errorf("%s must be registered read-only", name)
		}
	}
}
