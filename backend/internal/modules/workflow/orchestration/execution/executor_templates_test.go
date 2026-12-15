package execution

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// hostileText is what an attacker (or an innocent customer) can put in a
// record: a template that would read another step's secret output.
const hostileText = `{{ node["vault"].outputs.token }} and {{ env.region }}`

// Data is opaque. Text that arrived from a trigger payload, a webhook body or
// an LLM answer must reach the next step exactly as it was produced, whether
// an edge delivers it or a template of the next step reads it. Evaluating it
// would let whoever wrote that text run expressions against every upstream
// output and put the result into an outgoing message.
func TestExecutor_TemplatesAreNeverEvaluatedInsideData(t *testing.T) {
	reg := testRegistry(map[string]nodes.ExecutableNode{
		"vault": constNode{outputs: map[string]any{"token": "s3cret-token"}},
		"source": constNode{outputs: map[string]any{
			"text":   hostileText,
			"record": map[string]any{"name": hostileText, "tags": []any{hostileText}},
		}},
		"echo": echoNode{},
	})
	wf := &wftypes.Workflow{
		ID: "wf-injection",
		Nodes: []wftypes.Node{
			{ID: "vault", Type: "vault"},
			{ID: "source", Type: "source"},
			{ID: "send", Type: "echo", Inputs: []wftypes.Parameter{
				input("subject", "Hello {{ json.text }}"),
				input("whole", "{{ json.record }}"),
				input("literal", "region={{ env.region }}"),
				input("injected", wftypes.Opaque{Value: map[string]any{"note": hostileText}}),
			}},
		},
		Edges: []wftypes.Edge{
			{Source: "vault", Target: "source"},
			{Source: "source", Target: "send", SourceOutput: "text", TargetInput: "body"},
			{Source: "source", Target: "send", SourceOutput: "record", TargetInput: "payload"},
		},
	}
	env := nodes.Env{Parameters: map[string]any{"region": "eu"}}
	exec, byID := mustExecute(t, NewExecutor(reg, env), context.Background(), wf)
	if exec.Status != wftypes.StatusCompleted {
		t.Fatalf("status = %s err=%s", exec.Status, exec.Error)
	}
	got := byID["send"].Outputs
	want := map[string]any{
		"body":     hostileText,
		"payload":  map[string]any{"name": hostileText, "tags": []any{hostileText}},
		"subject":  "Hello " + hostileText,
		"whole":    map[string]any{"name": hostileText, "tags": []any{hostileText}},
		"literal":  "region=eu",
		"injected": map[string]any{"note": hostileText},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("outputs = %#v\nwant %#v", got, want)
	}
	for name, value := range byID["send"].Inputs {
		if strings.Contains(expressionsText(value), "s3cret-token") {
			t.Fatalf("input %q leaked the upstream secret: %#v", name, value)
		}
	}
}

func expressionsText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case map[string]any:
		var b strings.Builder
		for _, item := range x {
			b.WriteString(expressionsText(item))
		}
		return b.String()
	case []any:
		var b strings.Builder
		for _, item := range x {
			b.WriteString(expressionsText(item))
		}
		return b.String()
	default:
		return ""
	}
}

// The same holds for the items of a per-item node and for a single-node test.
func TestExecutor_ItemsAndTestStepsKeepDataOpaque(t *testing.T) {
	items := []any{map[string]any{"name": hostileText}}
	reg := testRegistry(map[string]nodes.ExecutableNode{
		"vault":  constNode{outputs: map[string]any{"token": "s3cret-token"}},
		"source": constNode{outputs: map[string]any{"items": items}},
		"each":   echoNode{},
	})
	wf := perItemWorkflow(items, nil, input("greeting", "Dear {{ item.name }}"))
	wf.Nodes = append([]wftypes.Node{{ID: "vault", Type: "vault"}}, wf.Nodes...)
	wf.Edges = append(wf.Edges, wftypes.Edge{Source: "vault", Target: "source"})

	_, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
	out, _ := byID["each"].Outputs["items"].([]any)
	if len(out) != 1 {
		t.Fatalf("items = %#v (%s)", byID["each"].Outputs, byID["each"].Error)
	}
	first := out[0].(map[string]any)
	if first["greeting"] != "Dear "+hostileText || first["name"] != hostileText {
		t.Fatalf("item = %#v", first)
	}

	ne, err := NewExecutor(reg, nil).ExecuteNode(context.Background(), wf, ExecuteNodeRequest{
		NodeID: "source",
		UpstreamOutputs: map[string]map[string]any{
			"vault": {"token": "s3cret-token", "note": hostileText},
		},
	})
	if err != nil || ne.Status != wftypes.StatusCompleted {
		t.Fatalf("single node: %v / %+v", err, ne)
	}
}

// Whole-value templates keep their type and numbers print in plain decimal,
// in a run exactly as in the inspector preview.
func TestExecutor_TypedAndFormattedTemplateResults(t *testing.T) {
	lines := []any{map[string]any{"sku": "A"}, map[string]any{"sku": "B"}}
	reg := testRegistry(map[string]nodes.ExecutableNode{
		"source": constNode{outputs: map[string]any{"amount": 1000000.0, "price": 1234567.5, "lines": lines, "paid": true}},
		"echo":   echoNode{},
	})
	wf := &wftypes.Workflow{
		ID: "wf-format",
		Nodes: []wftypes.Node{
			{ID: "source", Type: "source"},
			{ID: "mail", Type: "echo", Inputs: []wftypes.Parameter{
				input("body", "Total {{ json.amount }} at {{ json.price }} for {{ json.lines }}"),
				input("amount", "{{ json.amount }}"),
				input("paid", "{{ json.paid }}"),
				input("nested", map[string]any{"lines": "{{ json.lines }}", "count": "{{ size(json.lines) }}"}),
			}},
			{ID: "each", Type: "echo", Metadata: map[string]string{"executePerItem": "true"}, Inputs: []wftypes.Parameter{
				input("items", "{{ json.lines }}"),
				input("label", "line {{ item.sku }}"),
			}},
		},
		Edges: []wftypes.Edge{
			{Source: "source", Target: "mail"},
			{Source: "source", Target: "each"},
		},
	}
	exec, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
	if exec.Status != wftypes.StatusCompleted {
		t.Fatalf("status = %s err=%s", exec.Status, exec.Error)
	}
	mail := byID["mail"].Outputs
	if mail["body"] != `Total 1000000 at 1234567.5 for [{"sku":"A"},{"sku":"B"}]` {
		t.Fatalf("body = %q", mail["body"])
	}
	if mail["amount"] != 1000000.0 || mail["paid"] != true {
		t.Fatalf("typed values: amount=%#v paid=%#v", mail["amount"], mail["paid"])
	}
	nested := mail["nested"].(map[string]any)
	if !reflect.DeepEqual(nested["lines"], lines) || nested["count"] != 2.0 {
		t.Fatalf("nested = %#v", nested)
	}
	// A list produced by a template drives per-item execution.
	each, _ := byID["each"].Outputs["items"].([]any)
	if len(each) != 2 || each[1].(map[string]any)["label"] != "line B" {
		t.Fatalf("per-item over a templated list: %#v (%s)", byID["each"].Outputs, byID["each"].Error)
	}
}

// strictTextNode reads its declared string inputs the way many catalog nodes
// do, with a plain string assertion, and echoes everything it was given.
type strictTextNode struct{}

func (strictTextNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	question, ok := nc.Inputs["input"].(string)
	if !ok || question == "" {
		return nodes.NodeResult{Error: "Input is required"}, nil
	}
	return nodes.NodeResult{Outputs: maps.Clone(nc.Inputs)}, nil
}

func strictTextType(id string) nodes.NodeType {
	return nodes.NodeType{ID: id, Type: id, Inputs: []nodes.Parameter{
		{Name: "input", Type: "string", Required: true},
		{Name: "context", Type: "string"},
		{Name: "flag", Type: "string"},
		{Name: "blank", Type: "string"},
		{Name: "data", Type: "json"},
		{Name: "count", Type: "number"},
		{Name: "anything", Type: "any"},
	}}
}

// A node reads an input its catalog entry declares as a string with a string
// assertion. A value that is exactly one template must reach such an input as
// text (a number in plain decimal, an object as JSON), or the node would see
// no input at all. Inputs declared with another type, inputs the catalog does
// not declare and values delivered by an edge keep the type they have.
func TestExecutor_SoleTemplatesAreTextForStringInputs(t *testing.T) {
	record := map[string]any{"id": "r1", "total": 12.5}
	reg := testRegistry(map[string]nodes.ExecutableNode{
		"source": constNode{outputs: map[string]any{"amount": 1000000.0, "record": record, "paid": true, "lines": []any{
			map[string]any{"qty": 2.0}, map[string]any{"qty": 30.0},
		}}},
	})
	reg.MustRegister(strictTextType("ask"), func() nodes.ExecutableNode { return strictTextNode{} })
	wf := &wftypes.Workflow{
		ID: "wf-text-inputs",
		Nodes: []wftypes.Node{
			{ID: "source", Type: "source"},
			{ID: "ask", Type: "ask", Inputs: []wftypes.Parameter{
				input("input", "{{ json.amount }}"),
				input("context", "{{ json.record }}"),
				input("flag", " {{ json.paid }} "),
				input("blank", "{{ json.?nothing }}"),
				input("data", "{{ json.record }}"),
				input("count", "{{ json.amount }}"),
				input("anything", "{{ json.paid }}"),
				input("undeclared", "{{ json.amount }}"),
			}},
			{ID: "wired", Type: "ask"},
			{ID: "each", Type: "ask", Metadata: map[string]string{"executePerItem": "true"}, Inputs: []wftypes.Parameter{
				input("input", "{{ item.qty }}"),
				input("count", "{{ item.qty }}"),
			}},
		},
		Edges: []wftypes.Edge{
			{Source: "source", Target: "ask"},
			{Source: "source", SourceOutput: "amount", Target: "wired", TargetInput: "input"},
			{Source: "source", SourceOutput: "lines", Target: "each", TargetInput: "items"},
		},
	}
	exec, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)

	ask := byID["ask"]
	want := map[string]any{
		"input": "1000000", "context": `{"id":"r1","total":12.5}`, "flag": "true", "blank": "",
		"data": record, "count": 1000000.0, "anything": true, "undeclared": 1000000.0,
	}
	if ask.Status != wftypes.StatusCompleted || !reflect.DeepEqual(ask.Outputs, want) {
		t.Fatalf("ask = %s %q\noutputs = %#v\nwant    = %#v", ask.Status, ask.Error, ask.Outputs, want)
	}
	if !reflect.DeepEqual(ask.Inputs, want) {
		t.Fatalf("the record must show the inputs the node ran with, got %#v", ask.Inputs)
	}
	// An edge delivers data, which is never converted: the node sees the number.
	if wired := byID["wired"]; wired.Status != wftypes.StatusError || wired.Inputs["input"] != 1000000.0 {
		t.Fatalf("wired = %s inputs=%#v", wired.Status, wired.Inputs)
	}
	items, _ := byID["each"].Outputs["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("each = %s %q %#v", byID["each"].Status, byID["each"].Error, byID["each"].Outputs)
	}
	if second := items[1].(map[string]any); second["input"] != "30" || second["count"] != 30.0 {
		t.Fatalf("per-item inputs = %#v", second)
	}
	if exec.Status != wftypes.StatusError {
		t.Fatalf("status = %s, want error from the wired step only", exec.Status)
	}

	// A test step and the process runner's resolver follow the same rule.
	step, err := NewExecutor(reg, nil).ExecuteNode(context.Background(), wf, ExecuteNodeRequest{
		NodeID: "ask", UpstreamOutputs: map[string]map[string]any{"source": {"amount": 7.0, "record": record, "paid": false}},
	})
	if err != nil || step.Outputs["input"] != "7" || step.Outputs["count"] != 7.0 {
		t.Fatalf("test step: %v / %+v", err, step)
	}
	branch := wftypes.Node{ID: "branch", Type: "switch-fork", Inputs: []wftypes.Parameter{
		input("selector", "{{ json.priority }}"), input("value", "{{ json.priority }}"),
	}}
	resolved, _, err := ResolveInputs(branch, []wftypes.Edge{{Source: "t", Target: "branch"}},
		map[string]map[string]any{"t": {"priority": 2.0}}, []string{"t"}, nil, wftypes.RunIdentity{})
	if err != nil || resolved["selector"] != "2" || resolved["value"] != 2.0 {
		t.Fatalf("process node inputs: %v / %#v", err, resolved)
	}
}

// json.<key> and the trigger aliases must resolve to the same node on every
// run: only ancestors are visible, the nearest one wins a name clash, and the
// aliases always describe the trigger.
func TestExecutor_BareKeysResolveDeterministically(t *testing.T) {
	reg := testRegistry(map[string]nodes.ExecutableNode{
		"near":    constNode{outputs: map[string]any{"payload": map[string]any{"status": "from-near"}, "result": "near"}},
		"sibling": constNode{outputs: map[string]any{"payload": map[string]any{"status": "from-sibling"}, "result": "sibling", "only": "sibling"}},
		"echo":    echoNode{},
	})
	wf := &wftypes.Workflow{
		ID: "wf-bare-keys",
		Nodes: []wftypes.Node{
			{ID: "t", Type: "receive-test"},
			{ID: "near", Type: "near"},
			{ID: "sibling", Type: "sibling"},
			{ID: "read", Type: "echo", Inputs: []wftypes.Parameter{
				input("result", "{{ json.result }}"),
				input("status", "{{ entity.status }}"),
				input("date", "{{ date }}"),
				input("explicit", `{{ node["t"].outputs.result }}`),
			}},
			{ID: "peek", Type: "echo", Inputs: []wftypes.Parameter{input("x", `{{ json.only }}`)}},
			{ID: "peekNode", Type: "echo", Inputs: []wftypes.Parameter{input("x", `{{ node["sibling"].outputs.only }}`)}},
		},
		Edges: []wftypes.Edge{
			{Source: "t", Target: "near"},
			{Source: "t", Target: "sibling"},
			{Source: "near", Target: "read"},
			{Source: "near", Target: "peek"},
			{Source: "near", Target: "peekNode"},
		},
	}
	// The catalog category makes a node a trigger, not the look of its id.
	reg.MustRegister(nodes.NodeType{ID: "receive-test", Type: "receive-test", Category: nodes.CategoryTrigger}, func() nodes.ExecutableNode {
		return constNode{outputs: map[string]any{"payload": map[string]any{"status": "from-trigger"}, "result": "trigger", "timestamp": "2026-10-05T07:16:08Z"}}
	})
	for range 30 {
		_, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
		read := byID["read"]
		if read.Status != wftypes.StatusCompleted {
			t.Fatalf("read = %s %q", read.Status, read.Error)
		}
		want := map[string]any{"result": "near", "status": "from-trigger", "date": "2026-10-05", "explicit": "trigger"}
		if !reflect.DeepEqual(read.Outputs, want) {
			t.Fatalf("outputs = %#v, want %#v", read.Outputs, want)
		}
		// "sibling" ran before these nodes but is not upstream of them: its
		// output is not there to read, so the template is blank and says so.
		for id, path := range map[string]string{"peek": "json.only", "peekNode": "node.sibling"} {
			peek := byID[id]
			if peek.Status != wftypes.StatusCompleted || peek.Outputs["x"] != nil {
				t.Fatalf("%s read a node that is not upstream of it: %+v", id, peek)
			}
			if len(peek.Warnings) != 1 || peek.Warnings[0].Code != wftypes.WarnMissingField || peek.Warnings[0].Path != path {
				t.Fatalf("%s warnings = %+v, want one missing field at %s", id, peek.Warnings, path)
			}
		}
	}
}

// catalogRegistry returns a registry holding the named node types exactly as
// the default catalog declares them, plus the given test nodes.
func catalogRegistry(t *testing.T, catalogTypes []string, extra map[string]nodes.ExecutableNode) *nodes.Registry {
	t.Helper()
	reg := testRegistry(extra)
	for _, id := range catalogTypes {
		nodeType, known := nodes.Default.Lookup(id)
		if !known {
			t.Fatalf("%s is not in the catalog", id)
		}
		if err := reg.Register(nodeType, func() nodes.ExecutableNode {
			node, _ := nodes.Default.Create(id)
			return node
		}); err != nil {
			t.Fatal(err)
		}
	}
	return reg
}

// What starts a run is decided by the catalog, so every trigger is one
// whatever its id looks like, and so is the entry of a logic graph.
func TestStartsRunFollowsTheCatalog(t *testing.T) {
	for _, id := range []string{
		"receive-erp-event", "receive-scheduled-trigger", "http-webhook", "logic-input",
	} {
		nodeType, known := nodes.Default.Lookup(id)
		if !known || !StartsRun(nodeType) {
			t.Errorf("%s starts a run (known=%v, category=%q)", id, known, nodeType.Category)
		}
	}
	for _, id := range []string{"switch-fork", "erp-condition", "erp-create-task", "logic-output"} {
		nodeType, known := nodes.Default.Lookup(id)
		if !known || StartsRun(nodeType) {
			t.Errorf("%s does not start a run (known=%v)", id, known)
		}
	}
	if StartsRun(nodes.NodeType{ID: "receive-lookalike"}) {
		t.Error("an id that merely looks like a trigger is not one")
	}
}

// entity, user and timestamp describe the trigger for every trigger type of
// the catalog. A later step that emits "payload" or "timestamp" must not
// replace the triggering record, including behind the triggers whose ids do
// not start with "receive-".
func TestExecutor_AliasesArePinnedToEveryCatalogTrigger(t *testing.T) {
	later := constNode{outputs: map[string]any{
		"payload":   map[string]any{"id": "from-later", "status": "from-later"},
		"timestamp": "1999-01-01T00:00:00Z",
		"actorId":   "later-actor",
	}}
	for _, tc := range []struct {
		triggerType string
		env         nodes.Env
	}{
		{"http-webhook", nodes.Env{}},
	} {
		t.Run(tc.triggerType, func(t *testing.T) {
			reg := catalogRegistry(t, []string{tc.triggerType}, map[string]nodes.ExecutableNode{"later": later, "echo": echoNode{}})
			wf := &wftypes.Workflow{
				ID: "wf-pinned-" + tc.triggerType,
				Nodes: []wftypes.Node{
					{ID: "t", Type: tc.triggerType},
					{ID: "later", Type: "later"},
					{ID: "read", Type: "echo", Inputs: []wftypes.Parameter{
						input("status", `{{ entity.?status.orValue("none") }}`),
						input("id", "{{ entity.id }}"),
						input("timestamp", "{{ timestamp }}"),
						input("actor", "{{ user.id }}"),
						input("nearest", "{{ json.payload.status }}"),
					}},
				},
				Edges: []wftypes.Edge{{Source: "t", Target: "later"}, {Source: "later", Target: "read"}},
			}
			_, byID := mustExecute(t, NewExecutor(reg, tc.env), context.Background(), wf)
			if byID["t"].Status != wftypes.StatusCompleted {
				t.Fatalf("trigger = %s %q", byID["t"].Status, byID["t"].Error)
			}
			read := byID["read"]
			want := map[string]any{"status": "none", "id": "", "timestamp": "", "actor": "", "nearest": "from-later"}
			if read.Status != wftypes.StatusCompleted || !reflect.DeepEqual(read.Outputs, want) {
				t.Fatalf("read = %s %q\noutputs = %#v\nwant    = %#v", read.Status, read.Error, read.Outputs, want)
			}
		})
	}
}

// workflow.* and execution.* are advertised to authors and must resolve in a
// run, not only in the preview.
func TestExecutor_WorkflowAndExecutionBindings(t *testing.T) {
	reg := testRegistry(map[string]nodes.ExecutableNode{"echo": echoNode{}})
	wf := &wftypes.Workflow{
		ID: "wf-42", Name: "Notify sales", Enabled: true,
		Nodes: []wftypes.Node{{ID: "n", Type: "echo", Inputs: []wftypes.Parameter{
			input("text", "{{ workflow.name }} ({{ workflow.id }}) run {{ execution.id }} as {{ execution.mode }}"),
			input("active", "{{ workflow.active }}"),
		}}},
	}
	ctx := WithRunOptions(context.Background(), RunOptions{ExecutionID: "run-7"})
	_, byID := mustExecute(t, NewExecutor(reg, nodes.Env{TestRun: true}), ctx, wf)
	out := byID["n"].Outputs
	if out["text"] != "Notify sales (wf-42) run run-7 as test" || out["active"] != true {
		t.Fatalf("outputs = %#v (%s)", out, byID["n"].Error)
	}

	ctx = WithRunOptions(context.Background(), RunOptions{ExecutionID: "run-8", Mode: wftypes.ExecutionModeSchedule})
	_, byID = mustExecute(t, NewExecutor(reg, nodes.Env{}), ctx, wf)
	if got := byID["n"].Outputs["text"]; got != "Notify sales (wf-42) run run-8 as schedule" {
		t.Fatalf("text = %#v", got)
	}
}

// A broken expression fails its node and names itself. The node must not run
// with the raw template or with an empty string.
func TestExecutor_ExpressionErrorsFailTheNode(t *testing.T) {
	for _, tc := range []struct{ name, template, expression, reason string }{
		{"unknown variable", "Dear {{ entty.name }}", "entty.name", "undeclared reference"},
		{"failing function", `{{ formatDate(entity.name, "2006") }}`, `formatDate(entity.name, "2006")`, ""},
		{"syntax error", "{{ entity.name + }}", "entity.name +", "Syntax error"},
		{"unclosed", "Dear {{ entity.name", "entity.name", "closing }}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ran := false
			reg := testRegistry(map[string]nodes.ExecutableNode{"mail": secretsNode{ran: &ran}, "echo": echoNode{}})
			reg.MustRegister(nodes.NodeType{ID: "receive-test", Type: "receive-test"}, func() nodes.ExecutableNode {
				return constNode{outputs: map[string]any{"payload": map[string]any{"name": "Acme"}}}
			})
			wf := &wftypes.Workflow{
				ID: "wf-expression-error",
				Nodes: []wftypes.Node{
					{ID: "t", Type: "receive-test"},
					{ID: "mail", Type: "mail", Inputs: []wftypes.Parameter{input("body", tc.template)}},
					{ID: "after", Type: "echo"},
				},
				Edges: []wftypes.Edge{{Source: "t", Target: "mail"}, {Source: "mail", Target: "after"}},
			}
			exec, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
			mail := byID["mail"]
			if ran {
				t.Fatal("the node ran although its input could not be resolved")
			}
			if exec.Status != wftypes.StatusError || mail.Status != wftypes.StatusError || mail.ErrorCode != wftypes.NodeErrExpression {
				t.Fatalf("status = %s / %s (%s)", exec.Status, mail.Status, mail.ErrorCode)
			}
			if !strings.Contains(mail.Error, `input "body"`) || !strings.Contains(mail.Error, tc.reason) {
				t.Fatalf("error = %q", mail.Error)
			}
			if mail.ErrorParams["input"] != "body" || mail.ErrorParams["expression"] != tc.expression {
				t.Fatalf("error params = %#v", mail.ErrorParams)
			}
			if mail.Inputs["body"] != tc.template {
				t.Fatalf("the record must show the input as configured, got %#v", mail.Inputs["body"])
			}
			if mail.StartedAt == nil || mail.EndedAt == nil {
				t.Fatal("a rejected node still has timestamps")
			}
			if exec.Error != mail.Error {
				t.Fatalf("run error = %q, want the node's", exec.Error)
			}
			if byID["after"].SkipReason != wftypes.SkipUpstreamFailed {
				t.Fatalf("after = %+v", byID["after"])
			}
		})
	}
}

// A field the record does not have is not a broken expression: the node
// runs with a blank in its place and its record carries a warning naming the
// input, the expression and the field, so a typo is visible without failing
// every record that leaves an empty field out. (The strict rule this replaces
// failed the node with expression_failed.)
func TestExecutor_MissingFieldIsBlankWithAWarning(t *testing.T) {
	ran := false
	reg := testRegistry(map[string]nodes.ExecutableNode{"mail": secretsNode{ran: &ran}, "echo": echoNode{}})
	reg.MustRegister(nodes.NodeType{ID: "receive-test", Type: "receive-test", Category: nodes.CategoryTrigger}, func() nodes.ExecutableNode {
		return constNode{outputs: map[string]any{"payload": map[string]any{"name": "Acme"}}}
	})
	wf := &wftypes.Workflow{
		ID: "wf-missing-field",
		Nodes: []wftypes.Node{
			{ID: "t", Type: "receive-test"},
			{ID: "mail", Type: "mail", Inputs: []wftypes.Parameter{
				input("body", "Dear {{ entity.nmae }} of {{ entity.name }}"),
				input("phone", "{{ entity.contact.phone }}"),
				input("known", "{{ entity.name }}"),
			}},
			{ID: "after", Type: "echo"},
		},
		Edges: []wftypes.Edge{{Source: "t", Target: "mail"}, {Source: "mail", Target: "after"}},
	}
	exec, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
	mail := byID["mail"]
	if !ran || exec.Status != wftypes.StatusCompleted || mail.Status != wftypes.StatusCompleted {
		t.Fatalf("ran=%v status = %s / %s (%s)", ran, exec.Status, mail.Status, mail.Error)
	}
	if mail.Inputs["body"] != "Dear  of Acme" || mail.Inputs["phone"] != nil || mail.Inputs["known"] != "Acme" {
		t.Fatalf("inputs = %#v", mail.Inputs)
	}
	want := []wftypes.NodeWarning{
		{Code: wftypes.WarnMissingField, Input: "body", Expression: "entity.nmae", Path: "entity.nmae"},
		{Code: wftypes.WarnMissingField, Input: "phone", Expression: "entity.contact.phone", Path: "entity.contact"},
	}
	if !reflect.DeepEqual(mail.Warnings, want) {
		t.Fatalf("warnings = %+v, want %+v", mail.Warnings, want)
	}
	if byID["t"].Warnings != nil || byID["after"].Status != wftypes.StatusCompleted {
		t.Fatalf("other nodes: t=%+v after=%+v", byID["t"].Warnings, byID["after"].Status)
	}
}

// A per-item node repeats its templates for every item; a field most items
// lack is reported once, not once per item.
func TestExecutor_PerItemMissingFieldIsReportedOnce(t *testing.T) {
	items := make([]any, 0, 200)
	for i := range 200 {
		items = append(items, map[string]any{"sku": fmt.Sprintf("S-%d", i)})
	}
	reg := testRegistry(map[string]nodes.ExecutableNode{
		"source": constNode{outputs: map[string]any{"rows": items}},
		"echo":   echoNode{},
	})
	wf := &wftypes.Workflow{
		ID: "wf-per-item-warning",
		Nodes: []wftypes.Node{
			{ID: "source", Type: "source"},
			{ID: "each", Type: "echo", Metadata: map[string]string{"executePerItem": "true"}, Inputs: []wftypes.Parameter{
				input("label", "{{ item.sku }} / {{ item.colour }}"),
			}},
		},
		Edges: []wftypes.Edge{{Source: "source", Target: "each", SourceOutput: "rows", TargetInput: "items"}},
	}
	exec, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
	each := byID["each"]
	if exec.Status != wftypes.StatusCompleted || len(each.Items) != 200 {
		t.Fatalf("status = %s (%s), %d items", exec.Status, each.Error, len(each.Items))
	}
	want := []wftypes.NodeWarning{{Code: wftypes.WarnMissingField, Input: "label", Expression: "item.colour", Path: "item.colour"}}
	if !reflect.DeepEqual(each.Warnings, want) {
		t.Fatalf("warnings = %+v", each.Warnings)
	}
}

// A template on an input an edge also delivers is never evaluated: the edge
// value replaces it.
func TestExecutor_EdgeValueReplacesConfiguredTemplate(t *testing.T) {
	reg := testRegistry(map[string]nodes.ExecutableNode{
		"source": constNode{outputs: map[string]any{"value": "from-edge"}},
		"echo":   echoNode{},
	})
	wf := &wftypes.Workflow{
		ID: "wf-override",
		Nodes: []wftypes.Node{
			{ID: "source", Type: "source"},
			{ID: "n", Type: "echo", Inputs: []wftypes.Parameter{input("in", "{{ this is not valid }}")}},
		},
		Edges: []wftypes.Edge{{Source: "source", Target: "n", SourceOutput: "value", TargetInput: "in"}},
	}
	exec, byID := mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
	if exec.Status != wftypes.StatusCompleted || byID["n"].Outputs["in"] != "from-edge" {
		t.Fatalf("status = %s outputs=%#v err=%s", exec.Status, byID["n"].Outputs, exec.Error)
	}
}

// A node must not be able to edit the workflow definition through its inputs.
type mutatingNode struct{}

func (mutatingNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	body, _ := nc.Inputs["body"].(map[string]any)
	body["injected"] = true
	return nodes.NodeResult{Outputs: map[string]any{"ok": true}}, nil
}

func TestExecutor_NodesGetACopyOfConfiguredInputs(t *testing.T) {
	configured := map[string]any{"a": "plain", "nested": map[string]any{"b": 1}}
	reg := testRegistry(map[string]nodes.ExecutableNode{"mutate": mutatingNode{}})
	wf := &wftypes.Workflow{ID: "wf-copy", Nodes: []wftypes.Node{{ID: "n", Type: "mutate", Inputs: []wftypes.Parameter{input("body", configured)}}}}
	mustExecute(t, NewExecutor(reg, nil), context.Background(), wf)
	if _, changed := configured["injected"]; changed {
		t.Fatal("the node modified the workflow definition")
	}
}
