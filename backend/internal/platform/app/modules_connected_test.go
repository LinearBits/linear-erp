//go:build !erp_custom

package app

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/erp"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// unconnected are the modules a company's rules and workflows have nothing to
// do with, and why.
var unconnected = map[string]string{
	"ai":            "answers with what the person who asks may see, and changes nothing by itself",
	"apikeys":       "a key is announced to workflows without being a record of the entity API",
	"billing":       "the plans of the platform, not of a company",
	"coderevision":  "keeps the versions of rules and workflows",
	"observability": "measures the server",
	"platformadmin": "the platform's own work on workspaces",
	"pos_session":   "the pos module declares the actions of a till session",
	"returns":       "the sales module declares the return and its actions",
	"workflow":      "holds the rules and the workflows",
}

// Every module is reached by the company's own rules and workflows: a rule can
// stand before what it writes or does, or a workflow starts when it does.
func TestEveryModuleIsConnected(t *testing.T) {
	registry := bootFunctionRegistryForTest(t)
	starts := map[string]bool{}
	for _, entity := range erp.RecordTriggerEntityTypes() {
		starts[entitypolicy.NormalizeEntity(entity)] = true
	}
	for _, manifest := range pluginkit.All() {
		reached := false
		for _, entity := range manifest.Entities {
			reached = reached || starts[entitypolicy.NormalizeEntity(entity.Name)] || len(rulehooks.MomentsOf(entity.Name)) > 0
		}
		for _, name := range manifest.Functions {
			permission, _ := registry.GetPermission(name)
			reached = reached || permission.Action != "view" && rulehooks.OpenAction(name)
		}
		if why, listed := unconnected[manifest.ID]; listed == reached {
			t.Errorf("%s: a rule or a workflow reaches it: %v; the list says %q", manifest.ID, reached, why)
		}
	}
}
