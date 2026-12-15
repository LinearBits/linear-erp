package knowledge

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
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

	for _, entity := range []string{"Document", "DocumentVersion", "KbBookmark"} {
		registered := isolated.Get(entity)
		if registered == nil {
			t.Fatalf("%s generic CRUD service was not registered", entity)
		}
		configured, ok := registered.(interface{ Config() crud.EntityConfig })
		if !ok {
			t.Fatalf("%s CRUD service does not expose entity config", entity)
		}
		if got := configured.Config().Module; got != "knowledge" {
			t.Fatalf("%s module = %q, want knowledge", entity, got)
		}
	}
}

func TestManifestOwnsItsEntitiesAndIsSwitchable(t *testing.T) {
	if err := knowledgeManifest.Validate(); err != nil {
		t.Fatalf("manifest invalid: %v", err)
	}
	if knowledgeManifest.Core || !knowledgeManifest.EnabledByDefault || !knowledgeManifest.MountAtRoot {
		t.Fatalf("knowledge must be a switchable, default-on suite module at the API root: %+v", knowledgeManifest)
	}
	want := map[string]string{"document": "documents", "documentversion": "document_versions", "kbbookmark": "kb_bookmarks"}
	for _, entity := range knowledgeManifest.Entities {
		if table, ok := want[entity.Name]; ok {
			if entity.Table != table {
				t.Fatalf("%s table = %q, want %q", entity.Name, entity.Table, table)
			}
			delete(want, entity.Name)
		}
	}
	if len(want) > 0 {
		t.Fatalf("knowledge manifest is missing entities %v", want)
	}
}
