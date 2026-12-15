package workflow

import (
	"encoding/json"
	"testing"

	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	"github.com/LinearBits/linear-erp/internal/platform/industrypacks"
)

// Every workflow and business rule bundle of the industry packs names a
// built-in template the gallery offers, for the rule the bundle says.
func TestIndustryPackBundlesNameBuiltInTemplates(t *testing.T) {
	kinds := map[string]bool{}
	for _, k := range (&WorkflowModule{}).PackBundleKinds() {
		kinds[k] = true
	}
	for _, b := range industrypacks.All().Bundles {
		switch b.Kind {
		case industrypacks.KindWorkflow:
			if builtinTemplateByID(b.Template) == nil {
				t.Errorf("%s: no built-in workflow template %q", b.ID, b.Template)
			}
		case industrypacks.KindLogic:
			found := false
			for _, v := range logicTemplateVariants {
				if v.id == b.Template {
					found = v.logicKey == b.LogicKey
				}
			}
			if !found {
				t.Errorf("%s: %q is not a built-in %s template", b.ID, b.Template, b.LogicKey)
			}
			bundle, err := embeddedLogicVariantBundle(logicTemplateVariantByID(t, b.Template))
			if err != nil || len(bundle.Tables) == 0 {
				t.Errorf("%s: template %q has no tables to compare a company rule with: %v", b.ID, b.Template, err)
			}
		default:
			continue
		}
		if !kinds[b.Kind] {
			t.Errorf("%s: workflow does not install %s bundles", b.ID, b.Kind)
		}
	}
}

// A pack's rule works for the app its key names and a workflow for the app
// its template is filed under, so turning that app off skips the bundle.
func TestPackBundleApp(t *testing.T) {
	m := &WorkflowModule{}
	for id, want := range map[string]string{
		"logic.promotions.stack":        "promotions",
		"logic.pos.checkout.validate":   "pos",
		"logic.sales.discount.approval": "sales",
		"wf.low.stock.reorder":          "inventory",
		"wf.customer.onboarding":        "customers",
	} {
		b, ok := industrypacks.All().Bundle(id)
		if !ok {
			t.Fatalf("the packs have no bundle %s", id)
		}
		if got := m.PackBundleApp(b); got != want {
			t.Errorf("PackBundleApp(%s) = %q, want %q", id, got, want)
		}
	}
}

func logicTemplateVariantByID(t *testing.T, id string) logicTemplateVariant {
	t.Helper()
	for _, v := range logicTemplateVariants {
		if v.id == id {
			return v
		}
	}
	return logicTemplateVariant{id: id}
}

func TestSameDecisionTables(t *testing.T) {
	table := func(content string) decisiontable.DecisionTable {
		return decisiontable.DecisionTable{Content: json.RawMessage(content)}
	}
	a := []decisiontable.DecisionTable{table(`{"rules": [1, 2], "hitPolicy": "first"}`)}
	if !sameDecisionTables(a, []decisiontable.DecisionTable{table(`{"hitPolicy":"first","rules":[1,2]}`)}) {
		t.Fatal("the same content in another layout must match")
	}
	if sameDecisionTables(a, []decisiontable.DecisionTable{table(`{"hitPolicy":"collect","rules":[1,2]}`)}) {
		t.Fatal("different content must not match")
	}
	if sameDecisionTables(nil, nil) || sameDecisionTables(a, append(a, a...)) {
		t.Fatal("no tables, or a different number of tables, must not match")
	}
}
