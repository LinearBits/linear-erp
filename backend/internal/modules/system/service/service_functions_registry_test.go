package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestRegisterFunctions_DoesNotAdvertiseUnsupportedOperations(t *testing.T) {
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{Config: testutil.Config()}), nil, nil)
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc)

	for _, name := range []string{"generateBackup", "fixEmployeeRoles", "health", "validateEntityData", "listIntegrityScans", "createPrivateApp"} {
		if reg.Has(name) {
			t.Fatalf("unsupported function %q must not be registered", name)
		}
	}
}

func TestRegisterFunctions_RegistersExpectedNames(t *testing.T) {
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(&stubSystemRepo{}),
		Config: testutil.Config(), Registry: func() pluginkit.ServiceRegistry {
			r := pluginkit.NewServiceRegistry()
			return r
		}()}), nil, nil)
	reg := functions.NewRegistry()
	RegisterFunctions(reg, svc)

	for _, name := range []string{
		"documentLocking", "provisionNewTenant",
	} {
		if !reg.Has(name) {
			t.Fatalf("missing registered function %q", name)
		}
	}
}

// Locking an article is part of editing it: the lock asks for the permission a
// save of the article asks for (the Document entity route checks document:edit),
// and an article is the only record it locks.
func TestDocumentLockingNeedsTheArticleEditPermission(t *testing.T) {
	reg := functions.NewRegistry()
	RegisterFunctions(reg, NewService(depstest.Complete(pluginkit.ServiceDeps{Config: testutil.Config()}), nil, nil))
	p, ok := reg.GetPermission("documentLocking")
	if !ok || p.AllowAll || p.Resource != entitypolicy.NormalizeEntity("Document") || p.Action != plugincaps.ActionEdit {
		t.Fatalf("documentLocking permission = %+v, want document:edit", p)
	}
	if len(entitypolicy.ParentPermissionResources("Document")) != 0 {
		t.Fatal("an article save is also granted by a parent resource; the lock must accept it too")
	}
	other := types.DocumentLockRequest{Action: types.DocumentLockActionLock, DocumentID: "x", DocumentType: "Task"}
	if err := other.Validate(); err == nil {
		t.Fatal("another record type is lockable; documentLocking must check that type's own edit permission")
	}
}
