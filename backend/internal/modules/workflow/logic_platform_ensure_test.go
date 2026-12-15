package workflow

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	workflowservice "github.com/LinearBits/linear-erp/internal/modules/workflow/service"
	"github.com/LinearBits/linear-erp/internal/platform/logic"
)

// The boot upsert carries every rule and every variant the binary ships, with
// content the engine accepts and ids that never move between databases.
func TestPlatformLogicTemplateRows_CoverTheCatalogAndTheVariants(t *testing.T) {
	rows, err := platformLogicTemplateRows()
	if err != nil {
		t.Fatal(err)
	}
	defaults := map[string]bool{}
	variants := map[string]bool{}
	ids := map[string]string{}
	zen := logic.NewZen()
	for _, row := range rows {
		if other, dup := ids[row.ID]; dup {
			t.Fatalf("rows %s and %s/%s share id %s", other, row.LogicKey, row.VariantKey, row.ID)
		}
		ids[row.ID] = row.LogicKey + "/" + row.VariantKey
		if row.Status != "published" || row.Name == "" {
			t.Errorf("%s/%s: status %q, name %q", row.LogicKey, row.VariantKey, row.Status, row.Name)
		}
		if string(row.TableContent) != "{}" {
			if err := zen.ValidateJDM(row.TableContent); err != nil {
				t.Errorf("%s/%s: table: %v", row.LogicKey, row.VariantKey, err)
			}
		}
		if !json.Valid(row.GraphData) {
			t.Errorf("%s/%s: graph is not JSON", row.LogicKey, row.VariantKey)
		}
		if row.VariantKey == "" {
			defaults[row.LogicKey] = true
			if string(row.TableContent) == "{}" {
				t.Errorf("%s: default row without a table", row.LogicKey)
			}
			if catalogUsesGraph(row.LogicKey) && string(row.GraphData) == "{}" {
				t.Errorf("%s: runs a graph but its default row has none", row.LogicKey)
			}
		} else {
			variants[row.VariantKey] = true
			if string(row.TableContent) == "{}" && string(row.GraphData) == "{}" {
				t.Errorf("%s: variant row without content", row.VariantKey)
			}
		}
	}
	for _, entry := range LogicCatalog() {
		if !defaults[entry.Key] {
			t.Errorf("%s: no default row", entry.Key)
		}
	}
	for _, variant := range logicTemplateVariants {
		if !variants[variant.id] {
			t.Errorf("%s: no variant row", variant.id)
		}
	}
	if len(rows) != len(LogicCatalog())+len(logicTemplateVariants) {
		t.Fatalf("%d rows for %d rules and %d variants", len(rows), len(LogicCatalog()), len(logicTemplateVariants))
	}
}

func TestPlatformLogicTemplateRowID_IsStable(t *testing.T) {
	if got := platformLogicTemplateRowID("approval.route"); got != "dc58972c-aa52-5258-b7ab-eede7e7e1af7" {
		t.Fatalf("approval.route row id = %s, want the id the seed gave it", got)
	}
	derived := platformLogicTemplateRowID("variant:approval.route.purchase_order_strict")
	if derived == "" || derived != platformLogicTemplateRowID("variant:approval.route.purchase_order_strict") {
		t.Fatal("a derived row id must be stable")
	}
	if derived == platformLogicTemplateRowID("approval.route") {
		t.Fatal("a variant and its rule's default must not share an id")
	}
}

// The variant list has one source: scripts/backend/generate_logic_seed_pack.py
// generates logic_template_variants.gen.go and mirrors the list into the seed
// manifest. The two must not drift apart.
func TestLogicTemplateVariants_MatchTheGeneratorManifest(t *testing.T) {
	raw, err := os.ReadFile(repoPath(t, "db/seed/manifests/logic-workflow-stub-manifest.json"))
	if err != nil {
		t.Skipf("the seed manifest is not part of this checkout: %v", err)
	}
	var manifest struct {
		Variants []struct {
			ID          string   `json:"id"`
			LogicKey    string   `json:"logic_key"`
			Name        string   `json:"name"`
			Description string   `json:"description"`
			Tags        []string `json:"tags"`
			TableFile   string   `json:"table_file"`
			TableName   string   `json:"table_name"`
			GraphFile   string   `json:"graph_file"`
		} `json:"logic_template_variants"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	want := make([]logicTemplateVariant, 0, len(manifest.Variants))
	for _, v := range manifest.Variants {
		variant := logicTemplateVariant{id: v.ID, logicKey: v.LogicKey, name: v.Name, description: v.Description, tags: v.Tags}
		if v.TableFile != "" {
			variant.tableFile, variant.tableName = filepath.ToSlash(filepath.Join("logic_templates", v.TableFile)), v.TableName
		}
		if v.GraphFile != "" {
			variant.graphFile = filepath.ToSlash(filepath.Join("logic_templates", v.GraphFile))
		}
		want = append(want, variant)
	}
	if !reflect.DeepEqual(logicTemplateVariants, want) {
		t.Fatalf("logic_template_variants.gen.go differs from the manifest: run scripts/backend/generate_logic_seed_pack.py\n got %+v\nwant %+v", logicTemplateVariants, want)
	}
}

// An operator cannot change a row the boot upsert owns: the change would be
// undone at the next start. A row the operator created is theirs.
func TestBuiltInPlatformRulesRefuseOperatorWrites(t *testing.T) {
	for _, key := range []string{"pricing.resolve", "hr.leave.policy", "variant:pricing.qty.aggressive"} {
		if err := refuseBuiltInPlatformRule(platformLogicTemplateRowID(key)); err == nil {
			t.Fatalf("the built-in row of %s must refuse an operator's write", key)
		}
	}
	if err := refuseBuiltInPlatformRule("0b0f6a3c-1c1f-4c58-9a6f-1d2f3a4b5c6d"); err != nil {
		t.Fatalf("a row the operator created must stay editable, got %v", err)
	}
	svc := &Service{}
	if _, err := svc.UpdatePlatformLogicTemplate(context.Background(), platformLogicTemplateRowID("pricing.resolve"), workflowservice.UpsertPlatformLogicTemplateRequest{}); err == nil {
		t.Fatal("PUT on a built-in rule must be refused before anything is written")
	}
	if err := svc.DeletePlatformLogicTemplate(context.Background(), platformLogicTemplateRowID("pricing.resolve")); err == nil {
		t.Fatal("DELETE on a built-in rule must be refused")
	}
}
