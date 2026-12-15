//go:build !erp_custom

package app

import (
	"bytes"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/erp"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// The workflow ERP nodes reach the ERP through a catalog of what its modules
// declare at boot: the entity types the entity API serves and the lifecycle
// functions registered over them (nodes/erp/erp_catalog.gen.go). Inside the
// workflow module that catalog is only tested against stubs; these tests
// generate it from the ERP as the composition root wires it and hold the
// nodes to it.

// workflowERPCatalogPath is the generated catalog, relative to backend/.
const workflowERPCatalogPath = "internal/modules/workflow/nodes/erp/erp_catalog.gen.go"

// updateWorkflowERPCatalogEnv, when set to 1, makes
// TestWorkflowERPCatalogIsCurrent rewrite the catalog. It is the variable the
// workflow fixtures use, so one command regenerates everything derived from
// the backend.
const updateWorkflowERPCatalogEnv = "UPDATE_REGISTRY_FIXTURE"

const regenerateWorkflowERPCatalog = "UPDATE_REGISTRY_FIXTURE=1 go test ./internal/platform/app/ -run TestWorkflowERPCatalogIsCurrent && " +
	"UPDATE_REGISTRY_FIXTURE=1 go test ./internal/modules/workflow/nodes/nodereg/ -run TestStudioContractFixture"

// workflowERPEntity is one entity type of the catalog.
type workflowERPEntity struct {
	Type, Module string
	ReadOnly     bool
}

// entityTypeSpelling is the spelling of an entity type that record events
// carry and the studio shows: the EntityName of the CRUD service its module
// registers (PurchaseOrder), else the manifest name when a module declared it
// in PascalCase, else the singular of the table name in PascalCase
// (cost_centers is CostCenter) when that names the same entity. A manifest
// name nothing better spells stays as it is.
func entityTypeSpelling(def entityregistry.EntityDefinition, service crud.Service) string {
	if configured, ok := service.(interface{ Config() crud.EntityConfig }); ok {
		if spelled := strings.TrimSpace(configured.Config().EntityName); spelled != "" {
			return spelled
		}
	}
	if def.CanonicalName != strings.ToLower(def.CanonicalName) {
		return def.CanonicalName
	}
	singular := strings.TrimSpace(def.TableName)
	switch {
	case strings.HasSuffix(singular, "ies"):
		singular = strings.TrimSuffix(singular, "ies") + "y"
	case strings.HasSuffix(singular, "sses") || strings.HasSuffix(singular, "xes") || strings.HasSuffix(singular, "ches") || strings.HasSuffix(singular, "shes"):
		singular = strings.TrimSuffix(singular, "es")
	case strings.HasSuffix(singular, "s") && !strings.HasSuffix(singular, "ss"):
		singular = strings.TrimSuffix(singular, "s")
	}
	var spelled strings.Builder
	for _, word := range strings.Split(singular, "_") {
		if word != "" {
			spelled.WriteString(strings.ToUpper(word[:1]) + word[1:])
		}
	}
	if entitypolicy.NormalizeEntity(spelled.String()) == def.Name {
		return spelled.String()
	}
	return def.CanonicalName
}

// workflowERPCatalog reads the booted ERP: every entity type the entity API
// serves, in the spelling record events carry, with the plugin that declares
// it, and every lifecycle function, its entity resolved to that spelling.
func workflowERPCatalog(t *testing.T, registry *functions.Registry) ([]workflowERPEntity, []functions.LifecycleFunction) {
	t.Helper()
	moduleOf := map[string]string{}
	for _, manifest := range pluginkit.All() {
		for _, entity := range manifest.Entities {
			moduleOf[entitypolicy.NormalizeEntity(entity.Name)] = manifest.ID
		}
	}
	services := crud.DefaultRegistry()
	canonical := map[string]string{}
	var entities []workflowERPEntity
	for _, def := range entityregistry.GetAPIEntities() {
		name := entityTypeSpelling(def, services.Get(def.Name))
		module := moduleOf[def.Name]
		if module == "" {
			module, _ = services.ModuleOwner(def.Name)
		}
		if module == "" {
			t.Errorf("entity %s is served by the entity API but no plugin manifest or CRUD service declares it", name)
		}
		entities = append(entities, workflowERPEntity{Type: name, Module: module, ReadOnly: def.ReadOnly})
		canonical[def.Name] = name
	}
	slices.SortFunc(entities, func(a, b workflowERPEntity) int { return strings.Compare(a.Type, b.Type) })

	lifecycles := registry.LifecycleFunctions()
	for i := range lifecycles {
		name, ok := canonical[entitypolicy.NormalizeEntity(lifecycles[i].Entity)]
		if !ok {
			t.Errorf("lifecycle function %s moves %s, which the entity API does not serve", lifecycles[i].Name, lifecycles[i].Entity)
			continue
		}
		lifecycles[i].Entity = name
	}
	return entities, lifecycles
}

// renderWorkflowERPCatalog writes the catalog as Go source.
func renderWorkflowERPCatalog(entities []workflowERPEntity, lifecycles []functions.LifecycleFunction) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("// Code generated by TestWorkflowERPCatalogIsCurrent (internal/platform/app); DO NOT EDIT.\n")
	buf.WriteString("//\n")
	buf.WriteString("// The ERP as its modules declare it at boot: the entity types the entity API\n")
	buf.WriteString("// serves and the lifecycle functions registered over them. Regenerate after a\n")
	buf.WriteString("// module adds, renames or removes an entity or a lifecycle function (then the\n")
	buf.WriteString("// studio fixture, which this catalog feeds):\n")
	buf.WriteString("//\n")
	buf.WriteString("//\tUPDATE_REGISTRY_FIXTURE=1 go test ./internal/platform/app/ -run TestWorkflowERPCatalogIsCurrent\n")
	buf.WriteString("//\tUPDATE_REGISTRY_FIXTURE=1 go test ./internal/modules/workflow/nodes/nodereg/ -run TestStudioContractFixture\n")
	buf.WriteString("\npackage erp\n\n")
	buf.WriteString("var erpEntities = []erpEntity{\n")
	for _, entity := range entities {
		fmt.Fprintf(&buf, "\t{Type: %q, Module: %q", entity.Type, entity.Module)
		if entity.ReadOnly {
			buf.WriteString(", ReadOnly: true")
		}
		buf.WriteString("},\n")
	}
	buf.WriteString("}\n\nvar erpLifecycles = []erpLifecycle{\n")
	for _, lifecycle := range lifecycles {
		fmt.Fprintf(&buf, "\t{Function: %q, Entity: %q", lifecycle.Name, lifecycle.Entity)
		if lifecycle.Verb != "" {
			fmt.Fprintf(&buf, ", Verb: %q", lifecycle.Verb)
		}
		fmt.Fprintf(&buf, ", IDKey: %q", lifecycle.IDKey)
		if lifecycle.ReasonKey != "" {
			fmt.Fprintf(&buf, ", ReasonKey: %q", lifecycle.ReasonKey)
		}
		if lifecycle.ReasonRequired {
			buf.WriteString(", ReasonRequired: true")
		}
		if lifecycle.ActionKey != "" {
			fmt.Fprintf(&buf, ", ActionKey: %q, Actions: []string{", lifecycle.ActionKey)
			for i, action := range lifecycle.Actions {
				if i > 0 {
					buf.WriteString(", ")
				}
				fmt.Fprintf(&buf, "%q", action)
			}
			buf.WriteString("}")
		}
		buf.WriteString("},\n")
	}
	buf.WriteString("}\n")
	return format.Source(buf.Bytes())
}

// backendRoot is three directories above this package (backend/internal/platform/app).
func backendRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test source file")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "..")
}

// TestWorkflowERPCatalogIsCurrent keeps nodes/erp/erp_catalog.gen.go in step
// with the modules: a module that adds an entity or a lifecycle function
// regenerates it, and the workflow nodes reach the new record or verb.
func TestWorkflowERPCatalogIsCurrent(t *testing.T) {
	registry := bootFunctionRegistryForTest(t)
	entities, lifecycles := workflowERPCatalog(t, registry)
	want, err := renderWorkflowERPCatalog(entities, lifecycles)
	if err != nil {
		t.Fatalf("render the catalog: %v", err)
	}
	path := filepath.Join(backendRoot(t), filepath.FromSlash(workflowERPCatalogPath))
	if os.Getenv(updateWorkflowERPCatalogEnv) == "1" {
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatalf("write the catalog: %v", err)
		}
		t.Logf("wrote %s", workflowERPCatalogPath)
		return
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v; regenerate it with %s", workflowERPCatalogPath, err, regenerateWorkflowERPCatalog)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s is out of date with the ERP's modules: %s\nRegenerate it with %s",
			workflowERPCatalogPath, firstDifferentLine(got, want), regenerateWorkflowERPCatalog)
	}
}

func firstDifferentLine(stored, current []byte) string {
	storedLines := strings.Split(string(stored), "\n")
	currentLines := strings.Split(string(current), "\n")
	for i := 0; i < len(storedLines) && i < len(currentLines); i++ {
		if storedLines[i] != currentLines[i] {
			return fmt.Sprintf("line %d is %q in the file and %q in the ERP", i+1, strings.TrimSpace(storedLines[i]), strings.TrimSpace(currentLines[i]))
		}
	}
	return fmt.Sprintf("the file has %d lines and the ERP needs %d", len(storedLines), len(currentLines))
}

// TestWorkflowERPNodeEntityTypesExistInTheERP: the entity nodes accept every
// entity type a module declares for the entity API, and exactly those; they
// offer writes exactly for the types the ERP does not mark read-only, less
// the types this package denies writing with a reason. Which single writes a
// service's hooks refuse is not visible from here; nodes/erp records those
// per type.
func TestWorkflowERPNodeEntityTypesExistInTheERP(t *testing.T) {
	registry := entityregistry.NewRegistry()
	entitywire.ManifestEntitiesInto(pluginkit.All(), registry)

	accepted := map[string]bool{}
	for _, info := range erp.EntityTypes() {
		accepted[entitypolicy.NormalizeEntity(info.Type)] = true
		def, ok := registry.Get(info.Type)
		if !ok {
			t.Errorf("workflow entity nodes accept %s, which no module declares", info.Type)
			continue
		}
		if def.Internal {
			t.Errorf("workflow entity nodes accept %s, which the entity API does not serve", info.Type)
		}
		if !info.Readable {
			t.Errorf("%s is accepted but not readable", info.Type)
		}
		if info.Module == "" {
			t.Errorf("%s names no module", info.Type)
		}
		writable := info.Creatable || info.Updatable || info.Deletable
		_, denied := erp.WriteDenial(info.Type)
		if (def.ReadOnly || denied) && writable {
			t.Errorf("%s is read-only in the ERP or denied to workflows, but workflow entity nodes offer to write it: %+v", info.Type, info)
		}
		if !def.ReadOnly && !denied && !writable {
			t.Errorf("%s is writable in the ERP, but workflow entity nodes offer no write: %+v", info.Type, info)
		}
	}
	for _, def := range registry.GetAPIEntities() {
		if !accepted[def.Name] {
			t.Errorf("the entity API serves %s, but workflow entity nodes do not accept it; regenerate the catalog with %s", def.CanonicalName, regenerateWorkflowERPCatalog)
		}
	}
	triggers := erp.RecordTriggerEntityTypes()
	for _, entityType := range triggers {
		if !accepted[entitypolicy.NormalizeEntity(entityType)] {
			t.Errorf("the record trigger offers %s, which entity nodes do not accept", entityType)
		}
	}
	for entityType := range erp.RecordActions() {
		if !accepted[entitypolicy.NormalizeEntity(entityType)] {
			t.Errorf("erp-record-action offers actions for %s, which entity nodes do not accept", entityType)
		}
	}
}

// TestWorkflowERPRecordActionsCoverTheERP: every lifecycle function a module
// registers is a verb of its entity type, and every approval record type with
// a registered outcome has its approve and reject verbs, so a workflow can
// move every record the ERP's own actions move.
func TestWorkflowERPRecordActionsCoverTheERP(t *testing.T) {
	registry := bootFunctionRegistryForTest(t)
	_, lifecycles := workflowERPCatalog(t, registry)
	offered := erp.RecordActions()
	verbs := func(entityType string) []string {
		var out []string
		for _, info := range offered[entityType] {
			out = append(out, info.Action)
		}
		return out
	}
	for _, lifecycle := range lifecycles {
		want := lifecycle.Actions
		if lifecycle.ActionKey == "" {
			want = []string{lifecycle.Verb}
		}
		for _, verb := range want {
			if !slices.Contains(verbs(lifecycle.Entity), verb) {
				t.Errorf("%s registers lifecycle function %s, but erp-record-action offers no %q on %s", lifecycle.Entity, lifecycle.Name, verb, lifecycle.Entity)
			}
		}
	}
	decided := erp.ApprovalDecisionRecordTypes()
	for _, recordType := range approvalchain.RecordTypes {
		entityType, ok := decided[recordType]
		if !ok {
			t.Errorf("approval record type %s has a chain but erp-record-action decides no request of it", recordType)
			continue
		}
		if !approvalchain.HasOutcome(recordType) {
			t.Errorf("approval record type %s is decided by erp-record-action, but no module registers its outcome", recordType)
		}
		if len(verbs(entityType)) < 2 {
			t.Errorf("%s (%s) must offer an approve and a reject verb, got %v", entityType, recordType, verbs(entityType))
		}
	}
	for recordType := range decided {
		if !slices.Contains(approvalchain.RecordTypes, recordType) {
			t.Errorf("erp-record-action decides requests of %s, which is not an approval record type", recordType)
		}
	}
}

// TestWorkflowERPNodeFunctionsAreRegisteredWithPolicies: the workflow adapter
// refuses a function that is not registered or declares no permission policy,
// so a node naming one would fail on every run.
func TestWorkflowERPNodeFunctionsAreRegisteredWithPolicies(t *testing.T) {
	registered := bootFunctionRegistryForTest(t)
	for _, function := range erp.Functions() {
		if !registered.Has(function) {
			t.Errorf("a workflow ERP node calls %s, which no module registers", function)
			continue
		}
		policy, ok := registered.GetPermission(function)
		if !ok || (!policy.AllowAll && (policy.Resource == "" || policy.Action == "")) {
			t.Errorf("a workflow ERP node calls %s, which declares no permission policy: %+v", function, policy)
		}
	}
}
