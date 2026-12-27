package lifecycle

import (
	"maps"
	"slices"
	"strings"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	workflowtypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func standardGraph(t *testing.T, logicKey string) workflowtypes.WorkflowGraph {
	t.Helper()
	graph, ok := workflowbundle.PlatformDefaultGraph(logicKey)
	if !ok {
		t.Fatalf("%s has no standard steps", logicKey)
	}
	return *graph
}

// without is a graph as a canvas saves it once a step is deleted: the ways to
// and from the step are gone with it when tidy, and hang loose otherwise.
func without(graph workflowtypes.WorkflowGraph, stepType string, tidy bool) workflowtypes.WorkflowGraph {
	gone := ""
	for _, node := range graph.Nodes {
		if node.Type == stepType {
			gone = node.ID
		}
	}
	graph.Nodes = slices.DeleteFunc(slices.Clone(graph.Nodes), func(n workflowtypes.Node) bool { return n.ID == gone })
	if tidy {
		graph.Edges = slices.DeleteFunc(slices.Clone(graph.Edges), func(e workflowtypes.Edge) bool { return e.Source == gone || e.Target == gone })
	}
	return graph
}

// Every step of a rule says what it does, and either what happens without it or
// why it cannot be left out.
func TestStepWords_CoverTheStandardStepsOfEveryRule(t *testing.T) {
	stepped := map[string]bool{}
	for _, entry := range workflowcatalog.LogicCatalog() {
		graph, ok := workflowbundle.PlatformDefaultGraph(entry.Key)
		if !ok {
			continue
		}
		stepped[entry.Key] = true
		types := map[string]bool{}
		for _, node := range graph.Nodes {
			types[node.Type] = true
			words, standard := ruleSteps[entry.Key][node.Type]
			switch {
			case !standard:
				t.Errorf("%s: the step %q has no words: add them to ruleSteps", entry.Key, node.Type)
			case words.title == "" || words.what == "":
				t.Errorf("%s: the step %q says no title or not what it does", entry.Key, node.Type)
			case (words.without == "") == (words.needed == ""):
				t.Errorf("%s: the step %q says either what happens without it or why it is needed", entry.Key, node.Type)
			}
			if allowed := AllowedNodeTypesForLogic(entry.Key); allowed != nil && !allowed[node.Type] {
				t.Errorf("%s: its own step %q is not allowed in it", entry.Key, node.Type)
			}
		}
		for stepType := range ruleSteps[entry.Key] {
			if !types[stepType] {
				t.Errorf("%s: words for %q, which is no step of it", entry.Key, stepType)
			}
		}
		if allowed := AllowedNodeTypesForLogic(entry.Key); allowed != nil {
			for stepType := range allowed {
				_, added := addedSteps[strings.TrimPrefix(stepType, "logic:")]
				if !types[stepType] && !added {
					t.Errorf("%s: a company may add the step %q, which has no words: add them to addedSteps", entry.Key, stepType)
				}
			}
		}
	}
	for key := range ruleSteps {
		if !stepped[key] {
			t.Errorf("words for the steps of %s, which has none", key)
		}
	}
}

func TestCompleteSteps_JoinsTheWaysOfAnOptionalStepAndKeepsTheOthers(t *testing.T) {
	for key, words := range ruleSteps {
		standard := standardGraph(t, key)
		for stepType, about := range words {
			graph, err := CompleteSteps(key, without(standard, stepType, false), standard)
			if about.needed != "" {
				if want := "The step “" + about.title + "” cannot be left out: " + about.needed; !apperr.IsClientStatus(err) || apperr.ClientMessage(err) != want {
					t.Errorf("%s without %q: err = %v, want %q", key, stepType, err, want)
				}
				continue
			}
			if err != nil {
				t.Errorf("%s without the optional step %q is refused: %v", key, stepType, err)
				continue
			}
			order, err := workflowtypes.TopoSort(graph.Nodes, graph.Edges)
			if err != nil || len(order) != len(standard.Nodes)-1 {
				t.Errorf("%s without %q runs %v (%v)", key, stepType, order, err)
			}
			if len(graph.Edges) != len(graph.Nodes)-1 {
				t.Errorf("%s without %q: %d steps are joined by %d ways", key, stepType, len(graph.Nodes), len(graph.Edges))
			}
		}
	}
}

func TestCompleteSteps_RefusesAStepNothingLeadsToOrFrom(t *testing.T) {
	loose := without(standardGraph(t, "pricing.resolve"), "pricing-apply-price-list", true)
	const want = "The step “Variant price” is not joined to the steps before and after it. Join it, or go back to the standard steps"
	if _, err := CompleteSteps("pricing.resolve", loose, loose); err == nil || apperr.ClientMessage(err) != want {
		t.Errorf("err = %v, want %q", err, want)
	}
	if got := StepProblem("pricing.resolve", loose); got != want {
		t.Errorf("the check before publishing says %q, want %q", got, want)
	}
	table := workflowtypes.WorkflowGraph{Nodes: []workflowtypes.Node{{ID: "a", Type: "decision-table"}}}
	for _, key := range []string{"sales.credit_check", "custom.shipping"} {
		if got, err := CompleteSteps(key, table, table); err != nil || len(got.Nodes) != 1 {
			t.Errorf("%s has no steps around its table and must be left as it is: %v, %v", key, got, err)
		}
	}
}

// Some of the ERP's own templates run a rule without its table. The company
// that took one can still change its other steps, and is told what is missing.
func TestCompleteSteps_ARuleThatAlreadyRunsWithoutAStepCanBeEdited(t *testing.T) {
	bare := without(standardGraph(t, "pricing.resolve"), stepTable, false)
	bare.Edges = joinWays(bare.Nodes, bare.Edges)
	if _, err := CompleteSteps("pricing.resolve", without(bare, "pricing-resolve-variant", false), bare); err != nil {
		t.Errorf("steps that never had the table are refused: %v", err)
	}
	for name, now := range map[string]workflowtypes.WorkflowGraph{"the standard steps": standardGraph(t, "pricing.resolve"), "no steps yet": {}} {
		if _, err := CompleteSteps("pricing.resolve", bare, now); err == nil {
			t.Errorf("the table was taken out of %s", name)
		}
	}
	if got, want := StepProblem("pricing.resolve", bare), "The step “The table” is missing: without it none of your rows count"; got != want {
		t.Errorf("problem = %q, want %q", got, want)
	}
	if got := StepProblem("pricing.resolve", standardGraph(t, "pricing.resolve")); got != "" {
		t.Errorf("the standard steps have the problem %q", got)
	}
}

func describe(key string, graph workflowtypes.WorkflowGraph) *workflowbundle.Bundle {
	bundle := &workflowbundle.Bundle{Key: key, Graph: graph, Tables: []decisiontable.DecisionTable{{ID: "own-table"}}}
	DescribeSteps(bundle)
	return bundle
}

func stepTypes(steps []workflowbundle.Step) []string {
	types := make([]string, len(steps))
	for i, step := range steps {
		types[i] = step.Type
	}
	return types
}

func TestDescribeSteps_NamesThemInTheOrderTheyRun(t *testing.T) {
	graph := standardGraph(t, "pricing.resolve")
	slices.Reverse(graph.Nodes)
	for i := range graph.Nodes {
		graph.Nodes[i].ID, graph.Nodes[i].Name = "n-"+graph.Nodes[i].ID, "Renamed"
		if graph.Nodes[i].Type == stepTable {
			graph.Nodes[i].Metadata = map[string]string{"tableId": "own-table", "tableKey": "pricing.qty_breaks"}
		}
	}
	for i := range graph.Edges {
		graph.Edges[i].ID, graph.Edges[i].Source, graph.Edges[i].Target = "e", "n-"+graph.Edges[i].Source, "n-"+graph.Edges[i].Target
	}

	bundle := describe("pricing.resolve", graph)

	if want := []string{
		"logic-input", "pricing-get-product-base", "pricing-resolve-variant", "pricing-apply-price-list",
		"decision-table", "pricing-apply-customer-discount", "pricing-min-price-guard", "logic-output",
	}; !slices.Equal(stepTypes(bundle.Steps), want) {
		t.Fatalf("steps = %v, want %v", stepTypes(bundle.Steps), want)
	}
	var optional []string
	for _, step := range bundle.Steps {
		if step.Optional {
			optional = append(optional, step.Type)
		}
		if step.Optional == (step.Without == "") {
			t.Errorf("%s: optional = %v, without = %q", step.Type, step.Optional, step.Without)
		}
		if (step.Table == "own-table") != (step.Type == stepTable) {
			t.Errorf("%s asks the table %q", step.Type, step.Table)
		}
	}
	if want := []string{"pricing-resolve-variant", "pricing-apply-price-list", "pricing-apply-customer-discount"}; !slices.Equal(optional, want) {
		t.Errorf("optional = %v, want %v", optional, want)
	}
	if bundle.StandardSteps == nil || !*bundle.StandardSteps || len(bundle.MissingSteps) != 0 {
		t.Errorf("new ids, names and an own table are still the standard steps, got %v, missing %v", bundle.StandardSteps, bundle.MissingSteps)
	}
}

func TestDescribeSteps_SaysWhatTheStandardStepsHaveMore(t *testing.T) {
	older, err := CompleteSteps("pricing.resolve", without(standardGraph(t, "pricing.resolve"), "pricing-apply-customer-discount", false), workflowtypes.WorkflowGraph{})
	if err != nil {
		t.Fatal(err)
	}
	bundle := describe("pricing.resolve", older)
	if bundle.StandardSteps == nil || *bundle.StandardSteps {
		t.Error("steps without the customer's discount are not the standard ones")
	}
	if len(bundle.MissingSteps) != 1 || bundle.MissingSteps[0].Type != "pricing-apply-customer-discount" || bundle.MissingSteps[0].Without == "" {
		t.Errorf("missing = %+v, want the customer's discount and what happens without it", bundle.MissingSteps)
	}

	changed := standardGraph(t, "approval.route")
	for i, node := range changed.Nodes {
		if node.Type == stepWait {
			changed.Nodes[i].Metadata = maps.Clone(node.Metadata)
			changed.Nodes[i].Metadata["skipWhen"] = "amount < 100"
		}
	}
	bundle = describe("approval.route", changed)
	if *bundle.StandardSteps || len(bundle.MissingSteps) != 0 {
		t.Errorf("a step set up otherwise: standard = %v, missing = %v, want false and none", *bundle.StandardSteps, bundle.MissingSteps)
	}

	added := standardGraph(t, "pricing.resolve")
	added.Nodes = append(added.Nodes, workflowtypes.Node{ID: "break", Type: "pricing-apply-qty-break"}, workflowtypes.Node{ID: "note", Type: "sticky-note"})
	bundle = describe("pricing.resolve", added)
	own := slices.IndexFunc(bundle.Steps, func(step workflowbundle.Step) bool { return step.Type == "pricing-apply-qty-break" })
	if *bundle.StandardSteps || own < 0 || !bundle.Steps[own].Optional || bundle.Steps[own].Title != "Quantity break" {
		t.Errorf("a step the company added: standard = %v, steps = %+v", *bundle.StandardSteps, bundle.Steps)
	}

	if table := describe("sales.credit_check", workflowtypes.WorkflowGraph{}); table.Steps != nil || table.StandardSteps != nil {
		t.Errorf("a rule that is its table has no steps, got %+v, %v", table.Steps, table.StandardSteps)
	}
}

func TestStandardSteps_KeepTheCompanysTable(t *testing.T) {
	graph, err := StandardSteps("pricing.resolve", "own-table", []string{"pricing-apply-customer-discount", "pricing-resolve-variant"})
	if err != nil {
		t.Fatal(err)
	}
	if TableAsked(graph) != "own-table" {
		t.Errorf("the steps ask %q, want the company's own table", TableAsked(graph))
	}
	bundle := describe("pricing.resolve", graph)
	if len(bundle.Steps) != 6 || len(bundle.MissingSteps) != 2 {
		t.Errorf("steps = %v, missing = %v", stepTypes(bundle.Steps), stepTypes(bundle.MissingSteps))
	}
	if again := standardGraph(t, "pricing.resolve"); TableAsked(again) != "" || len(again.Nodes) != 8 {
		t.Error("the ERP's own steps were changed on the way")
	}

	for name, call := range map[string]struct {
		key      string
		leaveOut []string
		want     string
	}{
		"a rule without steps": {"sales.credit_check", nil, "This rule has no steps around its table"},
		"no such step":         {"pricing.resolve", []string{"loyalty-finalize"}, `This rule has no standard step "loyalty-finalize" to leave out`},
		"a step it needs":      {"pricing.resolve", []string{"pricing-min-price-guard"}, "The step “Final price” cannot be left out: without it the rule answers no price"},
	} {
		if _, err := StandardSteps(call.key, "own-table", call.leaveOut); err == nil || apperr.ClientMessage(err) != call.want {
			t.Errorf("%s: err = %v, want %q", name, err, call.want)
		}
	}
}
