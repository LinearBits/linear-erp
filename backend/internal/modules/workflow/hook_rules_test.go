package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	probeCreated = "record.workflowadapterprobe.create"
	probeUpdated = "record.workflowadapterprobe.update"
)

// ruleTable is a table that asks about the fields of asks and answers with
// those of answers. The cells of a row are in the same order.
func ruleTable(t *testing.T, asks, answers []string, rows ...[]string) json.RawMessage {
	t.Helper()
	columns := func(prefix string, fields []string) []map[string]any {
		out := []map[string]any{}
		for i, field := range fields {
			out = append(out, map[string]any{"id": fmt.Sprint(prefix, i), "field": field, "name": field, "type": "expression"})
		}
		return out
	}
	rules := []map[string]any{}
	for i, cells := range rows {
		row := map[string]any{"_id": fmt.Sprintf("r%d", i+1)}
		for c, cell := range cells {
			if c < len(asks) {
				row[fmt.Sprint("i", c)] = cell
			} else {
				row[fmt.Sprint("o", c-len(asks))] = cell
			}
		}
		rules = append(rules, row)
	}
	raw, err := json.Marshal(map[string]any{
		"nodes": []map[string]any{
			{"id": "in", "type": "inputNode", "name": "Request"},
			{"id": "table", "type": "decisionTableNode", "name": "Rules", "content": map[string]any{
				"hitPolicy": "first", "inputs": columns("i", asks), "outputs": columns("o", answers), "rules": rules,
			}},
			{"id": "out", "type": "outputNode", "name": "Response"},
		},
		"edges": []map[string]any{
			{"id": "e1", "type": "edge", "sourceId": "in", "targetId": "table"},
			{"id": "e2", "type": "edge", "sourceId": "table", "targetId": "out"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// registerSaleRecords registers the orders and customers of the ERP, which the
// modules that own them do in a server.
func registerSaleRecords() {
	for name, table := range map[string]string{
		"SalesOrder": "sales_orders", "Customer": "customers", "Comment": "comments", "Department": "departments",
	} {
		entityregistry.Register(entityregistry.EntityDefinition{Name: name, TableName: table})
		entitypolicy.RegisterEntitySupport(name, entitypolicy.SupportImplemented)
	}
}

// decisionLog is the store of rule runs of a unit service.
type decisionLog struct {
	logicRepoAdapter
	kept *[]logicsvc.LogicExecution
}

func (l decisionLog) CreateLogicExecution(_ context.Context, run *logicsvc.LogicExecution) error {
	*l.kept = append(*l.kept, *run)
	return nil
}

func (l decisionLog) ListRecordDecisions(_ context.Context, entityType, entityID string, _ int) ([]logicsvc.LogicExecution, error) {
	var out []logicsvc.LogicExecution
	for _, run := range slices.Backward(*l.kept) {
		if run.EntityType == entityType && run.EntityID == entityID {
			out = append(out, run)
		}
	}
	return out, nil
}

// companyWithRules is a service whose company has the given rules live, by
// their keys, and the runs it keeps.
func companyWithRules(t *testing.T, rules map[string]json.RawMessage) (*Service, *[]logicsvc.LogicExecution) {
	t.Helper()
	registerProbeEntities(t)
	store := liveRevisions{byKey: map[string]*coderevision.Revision{}}
	for logicKey, table := range rules {
		store.byKey[logicKey] = publishedLogicRevision(t, "rev-"+logicKey, logicKey, workflowbundle.RevisionContent{
			Tables: []workflowbundle.RevisionTable{{ID: "table-" + logicKey, Name: "House rule", Content: table}},
		})
	}
	svc := newUnitService()
	hooks := newLogicHooks(svc)
	hooks.Revisions = store
	kept := &[]logicsvc.LogicExecution{}
	svc.logic = logicsvc.NewService(decisionLog{logicRepoAdapter{repo: svc.repo}, kept}, hooks)
	svc.hooks = newHookRules(svc)
	t.Cleanup(svc.hooks.close)
	return svc, kept
}

func TestDescribeHookRuleNamesWhatTheRuleTouches(t *testing.T) {
	table := ruleTable(t, []string{"customer.tier", "total", ""}, []string{"allowed", "set.notes"},
		[]string{`"gold"`, "> 100", "total > 5 and before.status == 'draft'", "true", `"checked"`},
		[]string{`"silver"`, "", "", "false", `owner_ref`},
	)
	rule, err := describeHookRule(probeCreated, "  Gold customers  ", table)
	if err != nil {
		t.Fatal(err)
	}
	if rule.Key != probeCreated || rule.Title != "Gold customers" || rule.Open {
		t.Fatalf("rule = %+v, want its key and its own name", rule)
	}
	reads := slices.Sorted(slices.Values(rule.Reads))
	if want := []string{"before.status", "customer.tier", "owner_ref", "total"}; !slices.Equal(reads, want) {
		t.Fatalf("reads = %v, want each name once: %v", rule.Reads, want)
	}
	if !slices.Equal(rule.Sets, []string{"notes"}) {
		t.Fatalf("sets = %v, want the field it fills in", rule.Sets)
	}

	unnamed, err := describeHookRule(probeCreated, " ", table)
	if err != nil || !strings.HasPrefix(unnamed.Title, "When ") {
		t.Fatalf("a table without a name is called %q (%v), want the place it stands at", unnamed.Title, err)
	}
	if _, err := describeHookRule(probeCreated, "Broken", []byte(`{"nodes":`)); err == nil {
		t.Fatal("a document nobody can read was described without an error")
	}
}

func TestLiveRulesCountInACompanyWithTheModuleOn(t *testing.T) {
	svc, _ := companyWithRules(t, map[string]json.RawMessage{
		probeCreated:         ruleTable(t, nil, []string{"allowed"}, []string{"true"}),
		"sales.credit_check": ruleTable(t, nil, []string{"approved"}, []string{"true"}),
	})
	live, err := svc.hooks.Live(unitCompanyCtx())
	if err != nil || !slices.Equal(slices.Collect(maps.Keys(live)), []string{probeCreated}) {
		t.Fatalf("live = %v, %v, want the rule on the record alone", live, err)
	}

	for _, scope := range []tenant.Scope{{}, {TenantID: unitTenant}, {CompanyID: unitCompany}} {
		if live, err := svc.hooks.Live(tenant.WithScope(t.Context(), scope)); err != nil || len(live) != 0 {
			t.Errorf("scope %+v: live = %v, %v, want no rules: they belong to a company", scope, live, err)
		}
	}

	var asked []string
	svc.pluginEnabled = func(_ context.Context, tenantID, pluginID string) (bool, error) {
		asked = append(asked, tenantID+"/"+pluginID)
		return false, nil
	}
	if live, err := svc.hooks.Live(unitCompanyCtx()); err != nil || len(live) != 0 {
		t.Fatalf("live = %v, %v in a workspace that turned workflows off", live, err)
	}
	if !slices.Equal(asked, []string{unitTenant + "/" + workflowPluginID}) {
		t.Fatalf("asked about %v, want the workflow module of the workspace", asked)
	}
	svc.pluginEnabled = func(context.Context, string, string) (bool, error) { return false, errors.New("connection reset") }
	if live, err := svc.hooks.Live(unitCompanyCtx()); err == nil {
		t.Fatalf("live = %v without an error while nobody knows whether the module is on", live)
	}
}

func TestRunKeepsTheDecisionWithItsRecord(t *testing.T) {
	svc, kept := companyWithRules(t, map[string]json.RawMessage{
		probeCreated: ruleTable(t, []string{"total"}, []string{"allowed", "message", "set.notes"},
			[]string{"> 100", "false", `"Too much"`, ""}, []string{"> 10", "", "", `"large"`}),
	})
	ctx, decisions := logicinvoke.WithDecisions(unitCompanyCtx())
	ask := func(total int, again bool) map[string]any {
		t.Helper()
		output, err := svc.hooks.Run(ctx, probeCreated, rulehooks.Question{
			Facts: map[string]any{"total": total}, About: rulehooks.RecordRef{Entity: "workflowadapterprobe", ID: "p-1"}, Again: again,
		})
		if err != nil {
			t.Fatalf("total %d: %v", total, err)
		}
		return output
	}

	if output := ask(200, false); output["allowed"] != false || output["message"] != "Too much" {
		t.Fatalf("output = %v, want the refusal", output)
	}
	if len(*kept) != 1 || (*kept)[0].EntityType != "workflowadapterprobe" || (*kept)[0].EntityID != "p-1" || (*kept)[0].LogicKey != probeCreated {
		t.Fatalf("kept %+v, want the run with the record it is about", *kept)
	}
	if listed := decisions.List(); len(listed) != 1 || listed[0].Key != probeCreated || listed[0].Source != string(logicinvoke.SourceCompany) || listed[0].Revision != 1 {
		t.Fatalf("decisions of the save = %+v, want the company's rule in its live version", listed)
	}

	// A record a rule filled in is asked about once more. Only a refusal is
	// news then.
	ask(20, true)
	if len(*kept) != 1 || len(decisions.List()) != 1 {
		t.Fatalf("a second look without an objection was kept: %d runs, %d decisions", len(*kept), len(decisions.List()))
	}
	ask(200, true)
	if len(*kept) != 2 {
		t.Fatalf("%d runs are kept, want the refusal of the second look with them", len(*kept))
	}

	// No row matches: the rule has nothing to say, which is no failure.
	if output := ask(1, false); len(rulehooks.Answer(output)) != 0 {
		t.Fatalf("output = %v, want none", output)
	}
	if last := (*kept)[len(*kept)-1]; last.Status != "success" || last.Error != "" {
		t.Fatalf("a rule that has nothing to say is kept as %q (%s), want a success", last.Status, last.Error)
	}
}

// An import tries every line and takes it back before it brings the lines in,
// and a save can fail after the rule let it through: neither is a decision
// about a record.
func TestWhatARuleLetsThroughIsKeptWithTheChange(t *testing.T) {
	svc, kept := companyWithRules(t, map[string]json.RawMessage{
		probeCreated: ruleTable(t, []string{"total"}, []string{"allowed"}, []string{"> 100", "false"}, []string{"", "true"}),
	})
	ask := func(ctx context.Context, total int) {
		t.Helper()
		if _, err := svc.hooks.Run(ctx, probeCreated, rulehooks.Question{Facts: map[string]any{"total": total}}); err != nil {
			t.Fatal(err)
		}
	}
	saving, saved := db.ContextWithCommitHooks(unitCompanyCtx())
	ask(saving, 5)
	if len(*kept) != 0 {
		t.Fatalf("%d runs are kept of a change nobody saved yet", len(*kept))
	}
	ask(saving, 200)
	if len(*kept) != 1 {
		t.Fatalf("%d runs are kept, want the refusal although nothing will be saved", len(*kept))
	}
	saved.Run()
	if len(*kept) != 2 {
		t.Fatalf("%d runs are kept, want the one behind the saved change too", len(*kept))
	}
	ask(unitCompanyCtx(), 5)
	if len(*kept) != 3 {
		t.Fatalf("%d runs are kept, want that of an action, which has no transaction yet", len(*kept))
	}
}

func TestARuleThatIsOffHasNoObjection(t *testing.T) {
	svc, kept := companyWithRules(t, nil)
	if _, err := svc.hooks.Describe(unitCompanyCtx(), probeCreated); !errors.Is(err, rulehooks.ErrOff) {
		t.Fatalf("describe err = %v, want the rule taken as turned off", err)
	}
	if _, err := svc.hooks.Run(unitCompanyCtx(), probeCreated, rulehooks.Question{}); !errors.Is(err, rulehooks.ErrOff) {
		t.Fatalf("run err = %v, want the rule taken as turned off", err)
	}
	if len(*kept) != 0 {
		t.Fatalf("%d runs of a rule that is off are kept", len(*kept))
	}
}

func TestARuleThatFailsIsNotTurnedOff(t *testing.T) {
	broken := json.RawMessage(`{"nodes":[
		{"id":"in","type":"inputNode","name":"Request"},
		{"id":"calc","type":"expressionNode","name":"Calculate","content":{"expressions":[{"id":"x","key":"allowed","value":"total +"}]}},
		{"id":"out","type":"outputNode","name":"Response"}],
		"edges":[{"id":"e1","type":"edge","sourceId":"in","targetId":"calc"},{"id":"e2","type":"edge","sourceId":"calc","targetId":"out"}]}`)
	svc, kept := companyWithRules(t, map[string]json.RawMessage{probeCreated: broken})
	output, err := svc.hooks.Run(unitCompanyCtx(), probeCreated, rulehooks.Question{Facts: map[string]any{"total": 1}, About: rulehooks.RecordRef{Entity: "workflowadapterprobe", ID: "p-1"}})
	if err == nil || errors.Is(err, rulehooks.ErrOff) {
		t.Fatalf("output = %v, err = %v, want the failure of the rule", output, err)
	}
	if len(*kept) != 1 || (*kept)[0].Status == "success" || (*kept)[0].Error == "" {
		t.Fatalf("kept %+v, want the failed run with its reason", *kept)
	}
}

func TestHookPlaceKnowsWhatTheERPHas(t *testing.T) {
	registerProbeEntities(t)
	registerSaleRecords()
	svc := newUnitService()
	if place, ok := svc.hookPlace(rulehooks.Action("voidSale")); !ok || place.Entity != "" {
		t.Fatalf("before the functions are known: %+v, %v, want the action taken as it is", place, ok)
	}
	registry := functions.NewRegistry()
	registry.RegisterFunc("closeProbe", func(context.Context, json.RawMessage) (any, error) { return nil, nil },
		functions.WithPermission(probeEntity, "edit"))
	svc.erpFunctions = func() *functions.Registry { return registry }

	if place, ok := svc.hookPlace(rulehooks.Action("closeProbe")); !ok || place.Entity != probeEntity {
		t.Fatalf("closeProbe: %+v, %v, want the record its permission is for", place, ok)
	}
	if place, ok := svc.hookPlace(rulehooks.Action("voidSale")); ok {
		t.Fatalf("an action nobody registered has the place %+v", place)
	}
	for _, tc := range []struct {
		hook rulehooks.Hook
		want string
	}{
		{rulehooks.Record("SalesOrder", rulehooks.Create), "SalesOrder"},
		{rulehooks.Record(probeEntity, rulehooks.Update), rulehooks.RecordName(probeEntity)},
		{rulehooks.Record(probeReadOnlyEntity, rulehooks.Update), ""},
		{rulehooks.Record("Spaceship", rulehooks.Create), ""},
	} {
		place, ok := svc.hookPlace(tc.hook)
		if ok != (tc.want != "") || place.Entity != tc.want {
			t.Errorf("%s: %+v, %v, want %q", tc.hook.Key(), place, ok, tc.want)
		}
	}
}
