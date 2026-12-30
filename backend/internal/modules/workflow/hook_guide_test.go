package workflow

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"

	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const orderUpdated = "record.salesorder.update"

// deskFields are the fields of the records the rule desk knows.
func deskFields(_ context.Context, entity string) ([]recordfields.Field, error) {
	switch strings.ToLower(entity) {
	case strings.ToLower(probeEntity), "salesorder", "sales_order":
		return []recordfields.Field{
			{Name: "name", Label: "Name", Kind: recordfields.Text},
			{Name: "cost", Label: "Cost", Kind: recordfields.Number},
			{Name: "status", Label: "Status", Kind: recordfields.Text},
			{Name: "customer_id", Label: "Customer", Kind: recordfields.Record, Record: "Customer"},
		}, nil
	case "customer":
		return []recordfields.Field{{Name: "tier", Label: "Tier", Kind: recordfields.Text}}, nil
	case "comment":
		return []recordfields.Field{{Name: "content", Label: "Content", Kind: recordfields.Text}}, nil
	case "department":
		return []recordfields.Field{{Name: "is_active", Label: "Active", Kind: recordfields.YesNo}}, nil
	}
	return nil, nil
}

// ruleDesk is a company with the given rules live, whose manager sees every
// record and whose rep sees neither what a probe or an order costs nor any
// customer.
func ruleDesk(t *testing.T, rules map[string]json.RawMessage) (*Service, *[]logicsvc.LogicExecution) {
	t.Helper()
	registerSaleRecords()
	authz := probeAuthz()
	for _, may := range []string{
		"manager:customer:view", "manager:salesorder:view", "rep:salesorder:view", "manager:salesorder:edit",
	} {
		authz.grants[may] = true
	}
	usePolicyAuthz(t, authz)
	fixture := newAdapterFixture(t, authz)
	fixture.repo.Seed(probeEntity,
		map[string]any{"id": "p-1", "tenant_id": unitTenant, "company_id": unitCompany, "name": "Lamp", "cost": 90, "status": "open", "customer_id": "c-1", "created_by": "rep"},
		map[string]any{"id": "p-2", "tenant_id": unitTenant, "company_id": unitCompany, "name": "Desk", "cost": 10, "created_by": "somebody"},
	)
	fixture.repo.Seed("SalesOrder", map[string]any{"id": "so-1", "tenant_id": unitTenant, "company_id": unitCompany, "created_by": "rep"})
	fixture.repo.Seed("Customer", map[string]any{"id": "c-1", "tenant_id": unitTenant, "company_id": unitCompany, "tier": "gold"})

	svc, kept := companyWithRules(t, rules)
	svc.erp = fixture.adapter
	svc.judge = rulehooks.New(rulehooks.Config{Records: fixture.repo, Fields: deskFields})
	svc.judge.Use(svc.hooks)
	return svc, kept
}

func deskCtx(role string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: unitTenant, CompanyID: unitCompany, UserID: role, Role: role})
}

func TestRuleGuideOffersWhatThePersonMaySee(t *testing.T) {
	svc, _ := ruleDesk(t, nil)
	for role, sees := range map[string]bool{"manager": true, "rep": false} {
		guide, err := svc.RuleGuide(deskCtx(role), probeUpdated)
		if err != nil {
			t.Fatalf("%s: %v", role, err)
		}
		for _, name := range []string{"cost", "before.cost", "customer.tier"} {
			if guide.CanRead(name) != sees {
				t.Errorf("%s: a rule can read %q = %v, want %v", role, name, !sees, sees)
			}
		}
		if guide.CanAnswer("set.cost") != sees {
			t.Errorf("%s: a rule can fill in the cost = %v, want %v", role, !sees, sees)
		}
		if guide.StatusField != "status" {
			t.Errorf("%s: the guide keeps the status in %q", role, guide.StatusField)
		}
		if !guide.CanRead("name") || !guide.CanRead("user.role") || !guide.CanAnswer("set.name") || !guide.CanAnswer("allowed") {
			t.Errorf("%s: the guide leaves out what everybody may see: %+v", role, guide)
		}
	}
	for _, key := range []string{"action.launchRocket", "record.workflowadapterprobe.exploded", "custom.shipping", "sales.credit_check", ""} {
		svc.erpFunctions = func() *functions.Registry { return functions.NewRegistry() }
		if _, err := svc.RuleGuide(deskCtx("manager"), key); !errors.Is(err, errNotFound) {
			t.Errorf("%q: err = %v, want not found: no rule stands there", key, err)
		}
	}
}

func TestRecordFieldsLeavesOutWhatThePersonMayNotSee(t *testing.T) {
	svc, _ := ruleDesk(t, nil)
	names := func(role, entity string) []string {
		t.Helper()
		fields, err := svc.RecordFields(deskCtx(role), entity)
		if err != nil {
			t.Fatalf("%s: %v", role, err)
		}
		out := []string{}
		for _, field := range fields {
			out = append(out, field.Name)
		}
		return out
	}
	if got := names("manager", "sales_order"); !slices.Equal(got, []string{"name", "cost", "status", "customer_id"}) {
		t.Errorf("manager sees %v", got)
	}
	if got := names("rep", "SalesOrder"); !slices.Equal(got, []string{"name", "status", "customer_id"}) {
		t.Errorf("rep sees %v, want everything but the cost", got)
	}
	if got := names("rep", "Customer"); len(got) != 0 {
		t.Errorf("rep sees %v of a record they may not open", got)
	}
	if _, err := svc.RecordFields(deskCtx("manager"), "Spaceship"); !errors.Is(err, errNotFound) {
		t.Errorf("a type the ERP does not have: err = %v, want not found", err)
	}
}

// Trying a rule answers what a change would meet, without the change.
func TestTryRuleSaysWhatAChangeWouldMeet(t *testing.T) {
	svc, kept := ruleDesk(t, nil)
	rule := ruleTable(t, []string{"customer.tier", "cost", "before.name"}, []string{"allowed", "message", "require_role", "set.name"},
		[]string{`"gold"`, "> 100", "", "false", `"Too dear"`, "", ""},
		[]string{"", "< 20", "", "", `"Ask a manager."`, `"manager"`, ""},
		[]string{"", "", `"Lamp"`, "", "", "", `"Checked lamp"`},
	)
	try := func(role, record string, changes map[string]any) (*RuleTrial, error) {
		return svc.TryRule(deskCtx(role), probeUpdated, TryRuleRequest{RecordID: record, Changes: changes, Content: rule})
	}

	refused, err := try("manager", "p-1", map[string]any{"cost": 200})
	if err != nil || refused.Allowed || !refused.Answered || refused.Message != "Too dear" {
		t.Fatalf("trial = %+v, %v, want the change refused with the rule's words", refused, err)
	}
	filled, err := try("manager", "p-1", map[string]any{"cost": 50})
	if err != nil || !filled.Allowed || filled.Fills["name"] != "Checked lamp" {
		t.Fatalf("trial = %+v, %v, want the change allowed and the name filled in", filled, err)
	}
	needs, err := try("manager", "p-2", nil)
	if err != nil || !needs.Allowed || !slices.Equal(needs.Roles, []string{"manager"}) {
		t.Fatalf("trial = %+v, %v, want the role the change needs, held by the person", needs, err)
	}
	silent, err := svc.TryRule(deskCtx("manager"), probeUpdated, TryRuleRequest{
		RecordID: "p-2", Content: ruleTable(t, []string{"cost"}, []string{"allowed"}, []string{"> 1000", "false"}),
	})
	if err != nil || !silent.Allowed || silent.Answered {
		t.Fatalf("trial = %+v, %v, want a rule with nothing to say to let the change through", silent, err)
	}
	if len(*kept) != 0 {
		t.Fatalf("%d trials are kept as decisions of the company", len(*kept))
	}
}

// Whoever tries a rule reads no more by it than they could by opening the
// record.
func TestTryRuleReadsAsThePersonWhoTries(t *testing.T) {
	svc, _ := ruleDesk(t, nil)
	try := func(record, reads string) (*RuleTrial, error) {
		return svc.TryRule(deskCtx("rep"), probeUpdated, TryRuleRequest{
			RecordID: record, Content: ruleTable(t, []string{reads}, []string{"allowed"}, []string{"", "true"}),
		})
	}
	trial, err := try("p-1", "cost")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(trial)
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if token == float64(90) || token == "90" {
			t.Fatalf("the trial tells a rep what they may not see: %s", raw)
		}
	}
	if _, err := try("p-1", "customer.tier"); !apperr.IsForbidden(err) || !strings.Contains(apperr.ClientMessage(err), "Ask somebody") {
		t.Fatalf("err = %v, want a rule about the customer closed to a rep who may open none", err)
	}
	if _, err := try("p-2", "name"); err == nil {
		t.Fatal("a rep tried a rule on a record they may not open")
	}
}

func TestTryRuleSaysWhatIsMissing(t *testing.T) {
	svc, _ := ruleDesk(t, nil)
	rule := ruleTable(t, []string{"cost"}, []string{"allowed"}, []string{"", "maybe"})
	for _, tc := range []struct {
		name, key string
		req       TryRuleRequest
		says      string
	}{
		{"an edit of no record", probeUpdated, TryRuleRequest{Content: rule}, "choose a record"},
		{"a rule nobody can read", probeUpdated, TryRuleRequest{RecordID: "p-1", Content: json.RawMessage(`{"nodes": 7}`)}, "cannot be read"},
	} {
		if _, err := svc.TryRule(deskCtx("manager"), tc.key, tc.req); err == nil || !strings.Contains(apperr.ClientMessage(err), tc.says) {
			t.Errorf("%s: err = %v, want it to say %q", tc.name, err, tc.says)
		}
	}
	if _, err := svc.TryRule(deskCtx("manager"), "action.launchRocket.now", TryRuleRequest{Content: rule}); !errors.Is(err, errNotFound) {
		t.Errorf("a place the ERP does not have: err = %v, want not found", err)
	}

	// A new record needs none to be tried on.
	fresh, err := svc.TryRule(deskCtx("manager"), probeCreated, TryRuleRequest{
		Changes: map[string]any{"cost": 500},
		Content: ruleTable(t, []string{"cost"}, []string{"allowed", "message"}, []string{"> 100", "false", `"Too dear"`}),
	})
	if err != nil || fresh.Allowed || fresh.Message != "Too dear" {
		t.Fatalf("trial of a new record = %+v, %v", fresh, err)
	}
}

// The live rule would not let the change through while its answer cannot be
// understood, and the trial says so.
func TestTryRuleStopsWhereTheLiveRuleWould(t *testing.T) {
	svc, _ := ruleDesk(t, nil)
	trial, err := svc.TryRule(deskCtx("manager"), probeUpdated, TryRuleRequest{
		RecordID: "p-1", Content: ruleTable(t, []string{"cost"}, []string{"allowed"}, []string{"", `"maybe"`}),
	})
	if err != nil || trial.Allowed || trial.Message == "" {
		t.Fatalf("trial = %+v, %v, want an answer nobody can understand to stop the change", trial, err)
	}
}

func keepRun(kept *[]logicsvc.LogicExecution, key, record, input, output string) {
	*kept = append(*kept, logicsvc.LogicExecution{
		ID: "run-" + key, LogicKey: key, EntityType: rulehooks.RecordName("SalesOrder"), EntityID: record, Status: "success",
		Input: json.RawMessage(input), Output: json.RawMessage(output), Trace: json.RawMessage(`{"steps":[1]}`),
	})
}

func TestRecordDecisionsAreForWhoMayOpenTheRecord(t *testing.T) {
	svc, kept := ruleDesk(t, map[string]json.RawMessage{
		orderUpdated: ruleTable(t, []string{"cost"}, []string{"set.cost"}, []string{"", "5"}),
	})
	keepRun(kept, "record.salesorder.create", "so-1", `{}`, `{"allowed":true,"message":""}`)
	keepRun(kept, orderUpdated, "so-1", `{}`, `{"set":{"cost":5,"name":"Lamp"}}`)
	keepRun(kept, orderUpdated, "so-2", `{}`, `{"allowed":false}`)

	all, err := svc.ListRecordDecisions(deskCtx("manager"), "SalesOrder", "so-1", 10)
	if err != nil || len(all) != 2 {
		t.Fatalf("decisions = %+v, %v, want the two about the order", all, err)
	}
	if all[0].Title != "House rule" || !strings.HasPrefix(all[0].When, "When ") || !strings.HasPrefix(all[1].Title, "When ") {
		t.Fatalf("decisions = %+v, want the live rule by its name and the one that is off by its place", all)
	}
	if all[0].Answers != nil {
		t.Errorf("a rule on a record answers %+v beside what it filled in", all[0].Answers)
	}
	if fills := rulehooks.Filled(all[0].Output); fills["cost"] == nil || fills["name"] != "Lamp" {
		t.Fatalf("a manager reads that the rule filled in %v", fills)
	}
	some, err := svc.ListRecordDecisions(deskCtx("rep"), "salesorder", " so-1 ", 10)
	if err != nil || len(some) != 2 {
		t.Fatalf("decisions = %+v, %v", some, err)
	}
	if fills := rulehooks.Filled(some[0].Output); fills["name"] != "Lamp" || len(fills) != 1 {
		t.Fatalf("a rep reads that the rule filled in %v, want the name without the cost", fills)
	}
	for what, ask := range map[string]func() ([]RecordDecision, error){
		"a person who may not open orders": func() ([]RecordDecision, error) {
			return svc.ListRecordDecisions(deskCtx("viewer"), "SalesOrder", "so-1", 10)
		},
		"an order that is not there": func() ([]RecordDecision, error) {
			return svc.ListRecordDecisions(deskCtx("manager"), "SalesOrder", "so-2", 10)
		},
		"a type the ERP does not have": func() ([]RecordDecision, error) {
			return svc.ListRecordDecisions(deskCtx("manager"), "Spaceship", "so-1", 10)
		},
		"no record": func() ([]RecordDecision, error) {
			return svc.ListRecordDecisions(deskCtx("manager"), "SalesOrder", " ", 10)
		},
	} {
		if decisions, err := ask(); err == nil {
			t.Errorf("%s: decisions = %+v without an error", what, decisions)
		}
	}
}

// What a built-in rule decided is answered under the names people read, in the
// order the rule has them, without what it left open and what the reader may
// not see.
func TestRecordDecisionsOfABuiltInRule(t *testing.T) {
	svc, kept := ruleDesk(t, nil)
	svc.erp.authz.(policyAuthz).hidden["rep"] = []string{"limit_remaining"}
	const logicKey = "sales.credit_check"
	keepRun(kept, logicKey, "so-1", `{"order_total":9}`, `{"rejection_reason":"","limit_remaining":0,"approved":true}`)
	keepRun(kept, logicKey, "so-1", `{"order_total":900}`, `{"rejection_reason":"Over the limit","limit_remaining":-12.5,"approved":false,"note":"house"}`)

	answered := func(role string) [][]string {
		t.Helper()
		decisions, err := svc.ListRecordDecisions(deskCtx(role), "SalesOrder", "so-1", 10)
		if err != nil || len(decisions) != 2 {
			t.Fatalf("%s: decisions = %+v, %v", role, decisions, err)
		}
		entry := LogicCatalogEntryByKey(logicKey)
		var out [][]string
		for _, decision := range decisions {
			if decision.Title != entry.Title || decision.When != entry.Hook.When || decision.Output != nil {
				t.Errorf("%s: decision = %+v, want the rule by its name, when it is asked, and titled answers only", role, decision)
			}
			var fields []string
			for _, answer := range decision.Answers {
				if answer.Title == "" || answer.Title == answer.Field {
					t.Errorf("%s: the answer %q has no name people read", role, answer.Field)
				}
				fields = append(fields, fmt.Sprint(answer.Field, "=", answer.Value))
			}
			out = append(out, fields)
		}
		return out
	}
	if got, want := answered("manager"), [][]string{
		{"approved=false", "limit_remaining=-12.5", "rejection_reason=Over the limit"}, {"approved=true", "limit_remaining=0"},
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("a manager reads %v, want %v", got, want)
	}
	if got, want := answered("rep"), [][]string{
		{"approved=false", "rejection_reason=Over the limit"}, {"approved=true"},
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("a rep reads %v, want %v", got, want)
	}
}

func TestVisibleRunsLeaveOutWhatThePersonMayNotSee(t *testing.T) {
	svc, kept := ruleDesk(t, nil)
	keepRun(kept, orderUpdated, "so-1", `{"name":"Lamp","cost":90,"customer":{"tier":"gold"},"user":{"role":"rep"}}`, `{}`)
	keepRun(kept, orderUpdated, "so-1", `{"name":"Lamp"}`, `{}`)

	shown := svc.visibleRuns(deskCtx("rep"), orderUpdated, slices.Clone(*kept))
	if input := string(shown[0].Input); strings.Contains(input, "cost") || strings.Contains(input, "gold") || !strings.Contains(input, "Lamp") || !strings.Contains(input, "rep") {
		t.Errorf("a rep reads that the rule was given %s", input)
	}
	if shown[0].Trace != nil {
		t.Errorf("the path of the run repeats what was left out: %s", shown[0].Trace)
	}
	if string(shown[1].Input) != `{"name":"Lamp"}` || shown[1].Trace == nil {
		t.Errorf("a run without secrets lost its path: %+v", shown[1])
	}
	whole := svc.visibleRuns(deskCtx("manager"), orderUpdated, slices.Clone(*kept))
	if string(whole[0].Input) != string((*kept)[0].Input) || whole[0].Trace == nil {
		t.Errorf("a manager reads %s", whole[0].Input)
	}
	other := svc.visibleRuns(deskCtx("rep"), "sales.credit_check", slices.Clone(*kept))
	if string(other[0].Input) != string((*kept)[0].Input) {
		t.Errorf("the run of a rule of the catalog was changed: %s", other[0].Input)
	}
}

func TestRulePlacesAreThoseOfTheModulesThatAreOn(t *testing.T) {
	svc, _ := ruleDesk(t, nil)
	registry := functions.NewRegistry()
	noop := func(context.Context, json.RawMessage) (any, error) { return nil, nil }
	registry.RegisterFunc("closeProbe", noop, functions.WithPermission(probeEntity, "edit"))
	registry.RegisterFunc("readProbe", noop, functions.WithPermission(probeEntity, "view"), functions.WithReadOnly())
	svc.erpFunctions = func() *functions.Registry { return registry }
	off := map[string]bool{}
	svc.pluginEnabled = func(_ context.Context, _, pluginID string) (bool, error) { return !off[pluginID], nil }

	places, err := svc.ListRulePlaces(deskCtx("manager"))
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(places.Records, func(place RecordPlace) bool { return place.Type == "SalesOrder" })
	if at < 0 || places.Records[at].Title != "Sales order" || places.Records[at].Module != "sales" {
		t.Fatalf("records = %+v, want the sales order among them", places.Records)
	}
	for _, moment := range places.Records[at].Moments {
		if hook, ok := rulehooks.Parse(moment.Key); !ok || string(hook.Moment) != moment.Moment || moment.When == "" {
			t.Errorf("moment = %+v, want a key a rule can be kept under", moment)
		}
	}
	if len(places.Actions) != 1 || places.Actions[0].Function != "closeProbe" || places.Actions[0].Key != "action.closeProbe" || places.Actions[0].Record != probeEntity {
		t.Fatalf("actions = %+v, want the one that changes something", places.Actions)
	}

	moves := func(record string) bool {
		at := slices.IndexFunc(places.Records, func(place RecordPlace) bool { return place.Type == record })
		return at >= 0 && slices.ContainsFunc(places.Records[at].Moments, func(moment MomentPlace) bool { return moment.Moment == "status" })
	}
	if moves("Comment") || !moves("Department") || !moves("SalesOrder") {
		t.Fatalf("a rule on the status: comment %v, department %v, order %v; want it where there is a status to move",
			moves("Comment"), moves("Department"), moves("SalesOrder"))
	}

	off["sales"] = true
	places, err = svc.ListRulePlaces(deskCtx("manager"))
	if err != nil || slices.ContainsFunc(places.Records, func(place RecordPlace) bool { return place.Module == "sales" }) {
		t.Fatalf("places of a module that is off are offered (%v)", err)
	}
	svc.pluginEnabled = func(context.Context, string, string) (bool, error) { return false, errors.New("connection reset") }
	if places, err := svc.ListRulePlaces(deskCtx("manager")); err == nil {
		t.Fatalf("%d records without an error while nobody knows which modules are on", len(places.Records))
	}
}
