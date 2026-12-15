package app

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/suites"
	"github.com/LinearBits/linear-erp/internal/suites/profile"
)

func TestMountsPluginRoutesAtAPIRoot_workflow(t *testing.T) {
	manifest := pluginkit.Manifest{ID: "workflow", MountAtRoot: true, Core: false}
	if !mountsPluginRoutesAtAPIRoot(manifest) {
		t.Fatal("workflow must mount at /api/v1 root; frontend calls /api/v1/workflow/*")
	}
}

func TestWorkflowManifest_MountAtRoot(t *testing.T) {
	if !profile.HasSuite(suites.SuiteAutomation) {
		return
	}
	for _, m := range pluginkit.All() {
		if m.ID != "workflow" {
			continue
		}
		if !m.MountAtRoot {
			t.Fatal("workflow manifest must set MountAtRoot so routes serve at /api/v1/workflow/*")
		}
		return
	}
	t.Fatal("workflow manifest not registered")
}

func TestMountsPluginRoutesAtAPIRoot_namespacedByDefault(t *testing.T) {
	manifest := pluginkit.Manifest{ID: "manufacturing", MountAtRoot: false, Core: false}
	if mountsPluginRoutesAtAPIRoot(manifest) {
		t.Fatal("non-whitelisted plugins should stay under /api/v1/plugins/{id}")
	}
}
