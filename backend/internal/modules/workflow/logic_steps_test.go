package workflow

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	"github.com/LinearBits/linear-erp/internal/platform/features"
)

// The bundle of a rule says about it what the catalog says, so that a screen
// reads both the same way.
func TestRuleBundleSaysWhatTheCatalogSays(t *testing.T) {
	entries, err := newUnitService().ListLogicCatalog(unitCompanyCtx())
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		bundle := &workflowbundle.Bundle{Key: entry.Key, InputSchema: entry.InputSchema, OutputSchema: entry.OutputSchema}
		if graph, ok := platformDefaultGraph(entry.Key); ok {
			bundle.Graph = *graph
		}
		describeRule(unitCompanyCtx(), bundle)
		if bundle.Hook == nil || entry.Hook == nil || bundle.Hook.When != entry.Hook.When || bundle.Hook.When == "" {
			t.Errorf("%s: asked %+v in the bundle and %+v in the catalog", entry.Key, bundle.Hook, entry.Hook)
		}
		if string(bundle.TableInputSchema) != string(entry.TableInputSchema) || string(bundle.TableOutputSchema) != string(entry.TableOutputSchema) || len(entry.TableInputSchema) == 0 {
			t.Errorf("%s: the bundle and the catalog say its table reads or answers different things", entry.Key)
		}
		if bundle.Example != entry.Example || (bundle.Switch == nil) != (entry.Switch == nil) {
			t.Errorf("%s: example %v and %v, switch %v and %v", entry.Key, bundle.Example, entry.Example, bundle.Switch, entry.Switch)
		}
		if stepped := len(bundle.Graph.Nodes) > 0; (len(bundle.Steps) > 0) != stepped || (bundle.StandardSteps != nil && *bundle.StandardSteps) != stepped {
			t.Errorf("%s: steps = %+v, standard = %v", entry.Key, bundle.Steps, bundle.StandardSteps)
		}
	}
	own := &workflowbundle.Bundle{Key: orderUpdated}
	describeRule(unitCompanyCtx(), own)
	if own.Hook == nil || !strings.HasPrefix(own.Hook.When, "When ") || own.Steps != nil {
		t.Errorf("a rule on a record is asked %+v and has the steps %+v", own.Hook, own.Steps)
	}
}

func TestPricingTableReadsAndAnswersWhatItsStepsHandOn(t *testing.T) {
	bundle := &workflowbundle.Bundle{Key: "pricing.resolve"}
	describeRule(unitCompanyCtx(), bundle)
	reads, _ := schemaFields(bundle.TableInputSchema)
	for _, name := range []string{"base_price", "cost", "product", "list_price", "quantity"} {
		if !slices.Contains(reads, name) {
			t.Errorf("the table reads %q, which its schema leaves out: %v", name, reads)
		}
	}
	answers, _ := schemaFields(bundle.TableOutputSchema)
	for _, name := range []string{"unit_price", "line_total", "price_source", "customer_discount"} {
		if !slices.Contains(answers, name) {
			t.Errorf("the table answers %q, which its schema leaves out: %v", name, answers)
		}
	}
	if slices.Contains(answers, "final_price") {
		t.Error("the table is offered the final price, which is worked out after it")
	}
}

// A column nobody reads is reported, and does not stop a company that has one
// from publishing.
func TestTableLint_AMistypedColumnOfARuleWithStepsIsAWarning(t *testing.T) {
	for logicKey, columns := range map[string]struct{ asks, answers string }{
		"pricing.resolve":         {"quantitty", "unit_prise"}, //nolint:misspell // intentional typo for lint test
		"promotions.apply":        {"cart_totl", "max_total_discount_pc"},
		"loyalty.calculate":       {"amuont", "multiplyer"}, //nolint:misspell // intentional typo for lint test
		"pos.session.close":       {"variannce", "variance_acton"},
		"pricing.min_price_guard": {"final_prise", "min_prise"},
		"approval.route":          {"amoount", "primary_aprover_role"},
	} {
		table := ruleTable(t, []string{columns.asks}, []string{columns.answers}, []string{"> 1", "2"})
		issues := lintLogicTables(LogicCatalogEntryByKey(logicKey), &workflowbundle.Bundle{
			Tables: []decisiontable.DecisionTable{{ID: "t", Content: table}},
		})
		for _, column := range []string{columns.asks, columns.answers} {
			at := slices.IndexFunc(issues, func(issue decisiontable.LintIssue) bool { return strings.Contains(issue.Message, `"`+column+`"`) })
			if at < 0 || issues[at].Severity != decisiontable.SeverityWarning || !strings.Contains(issues[at].Message, "Did you mean") {
				t.Errorf("%s: %q: issues = %+v, want a warning with the name that was meant", logicKey, column, issues)
			}
		}
	}
}

type savedFlags map[string]bool

func (f savedFlags) IsEnabled(_ context.Context, flag string) bool {
	on, set := f.Saved(context.Background(), flag)
	return on && set
}

func (f savedFlags) Saved(_ context.Context, flag string) (on, set bool) {
	if on, set = f[flag]; set {
		return on, true
	}
	return features.DefaultCompanyFlags[flag], false
}

// A switch nobody set lets the company's own rule count and keeps only the
// ERP's example out; a switch somebody set decides. The answer tells the two
// apart.
func TestRuleSwitchTellsWhetherSomebodySetIt(t *testing.T) {
	features.RegisterCompanyFlags(savedFlags{pricingRulesFlag: false})
	t.Cleanup(func() { features.RegisterCompanyFlags(nil) })
	for logicKey, want := range map[string]string{
		"pricing.resolve":    `{"flag":"pricing_rules","on":false,"set":true}`,
		"promotions.apply":   `{"flag":"promotion_rules","on":true,"set":false}`,
		"loyalty.calculate":  `{"flag":"loyalty_rules","on":false,"set":false}`,
		"sales.credit_check": `null`,
	} {
		if raw, _ := json.Marshal(ruleSwitch(unitCompanyCtx(), logicKey)); string(raw) != want {
			t.Errorf("%s: switch = %s, want %s", logicKey, raw, want)
		}
	}
}
