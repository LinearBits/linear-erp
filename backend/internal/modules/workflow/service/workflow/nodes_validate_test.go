package workflowsvc

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/erp"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/flowcontrol"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/http"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/logic"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/scheduled"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var registerValidationTypes = sync.OnceFunc(func() {
	register := func(nodeType nodes.NodeType) {
		nodeType.Type = nodeType.ID
		if err := nodes.Default.Register(nodeType, func() nodes.ExecutableNode { return nil }); err != nil {
			panic(err)
		}
	}
	register(nodes.NodeType{ID: "receive-vt-event", Category: nodes.CategoryTrigger, Outputs: []nodes.Parameter{{Name: "payload", Type: "json"}}})
	register(nodes.NodeType{ID: "vt-condition", Outputs: []nodes.Parameter{
		{Name: "true", Type: "boolean"}, {Name: "false", Type: "boolean"}, {Name: "result", Type: "boolean"},
	}})
	register(nodes.NodeType{ID: "vt-switch", Outputs: []nodes.Parameter{{Name: "default", Type: "any"}, {Name: "case_1", Type: "any"}}})
	register(nodes.NodeType{ID: "vt-source", Outputs: []nodes.Parameter{{Name: "text", Type: "string"}, {Name: "count", Type: "number"}}})
	register(nodes.NodeType{ID: "vt-free"})
	register(nodes.NodeType{ID: "vt-action", Inputs: []nodes.Parameter{
		{Name: "to", Type: "string", Required: true}, {Name: "amount", Type: "number"}, {Name: "body", Type: "string"},
	}, Outputs: []nodes.Parameter{{Name: "sent", Type: "boolean"}}})
})

func validationService(t *testing.T) (*Service, context.Context) {
	t.Helper()
	registerValidationTypes()
	t.Setenv("WORKFLOW_UPLOADS_DIR", t.TempDir())
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: uuid.NewString()})
	return New(Config{MaxWorkflowNodes: 8}), ctx
}

// issueKeys renders issues as "severity code node=… edge=… field=…".
func issueKeys(issues []wftypes.GraphIssue) []string {
	keys := make([]string, 0, len(issues))
	for _, issue := range issues {
		key := issue.Severity + " " + issue.Code
		if issue.NodeID != "" {
			key += " node=" + issue.NodeID
		}
		if issue.EdgeID != "" {
			key += " edge=" + issue.EdgeID
		}
		if issue.Field != "" {
			key += " field=" + issue.Field
		}
		keys = append(keys, key)
	}
	return keys
}

func param(name string, value any) wftypes.Parameter {
	return wftypes.Parameter{Name: name, Value: value}
}

func TestValidateGraph(t *testing.T) {
	trigger := wftypes.Node{ID: "t", Type: "receive-vt-event"}
	action := func(id string, inputs ...wftypes.Parameter) wftypes.Node {
		return wftypes.Node{ID: id, Type: "vt-action", Inputs: append([]wftypes.Parameter{param("to", "ops@example.com")}, inputs...)}
	}
	tests := []struct {
		name  string
		nodes []wftypes.Node
		edges []wftypes.Edge
		want  []string
	}{
		{
			name:  "a complete graph has no issues",
			nodes: []wftypes.Node{trigger, action("a", param("body", "Hi {{ entity.name }}"))},
			edges: []wftypes.Edge{{ID: "e1", Source: "t", Target: "a"}},
		},
		{
			name:  "a template reading a step the workflow does not have",
			nodes: []wftypes.Node{trigger, action("a", param("body", `Total {{ node["t"].outputs.x }} {{ node["gone"].outputs.total }}`))},
			edges: []wftypes.Edge{{ID: "e1", Source: "t", Target: "a"}},
			want:  []string{"warning invalid_expression node=a field=body"},
		},
		{
			name:  "an empty draft only lacks a trigger once it has steps",
			nodes: nil,
		},
		{
			name:  "unknown node type",
			nodes: []wftypes.Node{trigger, {ID: "x", Type: "no-such-type"}},
			edges: []wftypes.Edge{{ID: "e1", Source: "t", Target: "x"}},
			want:  []string{"error unknown_node_type node=x"},
		},
		{
			name:  "edge endpoints must exist",
			nodes: []wftypes.Node{trigger},
			edges: []wftypes.Edge{{ID: "e1", Source: "t", Target: "ghost"}, {Source: "phantom", Target: "t"}},
			want:  []string{"error edge_target_missing edge=e1", "error edge_source_missing edge=phantom:out->t:in"},
		},
		{
			name:  "an output the node never emits",
			nodes: []wftypes.Node{trigger, {ID: "c", Type: "vt-condition"}, action("a")},
			edges: []wftypes.Edge{{ID: "e1", Source: "t", Target: "c"}, {ID: "e2", Source: "c", Target: "a", SourceOutput: "yes"}},
			want:  []string{"error unknown_source_port node=c edge=e2 field=yes"},
		},
		{
			name: "outputs a catalog entry cannot list by name are accepted",
			nodes: []wftypes.Node{
				trigger,
				{ID: "sw", Type: "vt-switch"},
				{ID: "free", Type: "vt-free"},
				{ID: "dyn", Type: "vt-source", Outputs: []wftypes.Parameter{{Name: "extra"}}},
				action("a"), action("b"), action("c"),
			},
			edges: []wftypes.Edge{
				{Source: "t", Target: "sw"}, {Source: "t", Target: "free"}, {Source: "t", Target: "dyn"},
				{Source: "sw", Target: "a", SourceOutput: "case_7"},
				{Source: "free", Target: "b", SourceOutput: "anything"},
				{Source: "dyn", Target: "c", SourceOutput: "extra"},
			},
		},
		{
			name:  "a switch without numbered cases has no case outputs",
			nodes: []wftypes.Node{trigger, {ID: "c", Type: "vt-condition"}, action("a")},
			edges: []wftypes.Edge{{Source: "t", Target: "c"}, {ID: "e2", Source: "c", Target: "a", SourceOutput: "case_1"}},
			want:  []string{"error unknown_source_port node=c edge=e2 field=case_1"},
		},
		{
			name:  "incompatible port types",
			nodes: []wftypes.Node{trigger, {ID: "s", Type: "vt-source"}, action("a")},
			edges: []wftypes.Edge{{Source: "t", Target: "s"}, {ID: "e2", Source: "s", Target: "a", SourceOutput: "text", TargetInput: "amount"}},
			want:  []string{"error incompatible_ports edge=e2"},
		},
		{
			name:  "cycle",
			nodes: []wftypes.Node{trigger, action("a"), action("b")},
			edges: []wftypes.Edge{{Source: "t", Target: "a"}, {Source: "a", Target: "b"}, {Source: "b", Target: "a"}},
			want:  []string{"error cycle"},
		},
		{
			name: "a delay longer than the engine accepts (a shorter long one parks the run)",
			nodes: []wftypes.Node{
				trigger,
				{ID: "long", Type: "workflow-delay", Inputs: []wftypes.Parameter{param("delayMs", float64(400*24*60*60*1000))}},
				{ID: "ok", Type: "workflow-delay", Inputs: []wftypes.Parameter{param("delayMs", float64(2*60*60*1000))}},
				{ID: "computed", Type: "workflow-delay", Inputs: []wftypes.Parameter{param("delayMs", "{{ json.waitMs }}")}},
			},
			edges: []wftypes.Edge{{Source: "t", Target: "long"}, {Source: "long", Target: "ok"}, {Source: "ok", Target: "computed"}},
			want:  []string{"error delay_too_long node=long field=delayMs"},
		},
		{
			name: "node settings outside the engine's limits",
			nodes: []wftypes.Node{
				trigger,
				{ID: "a", Type: "vt-free", Metadata: map[string]string{"timeoutMs": "soon"}},
				{ID: "b", Type: "vt-free", Metadata: map[string]string{"timeoutMs": "999999999"}},
				{ID: "c", Type: "vt-free", Metadata: map[string]string{"onItemError": "ignore"}},
				{ID: "d", Type: "vt-free", Metadata: map[string]string{"timeoutMs": "30000", "onItemError": "stop"}},
			},
			edges: []wftypes.Edge{{Source: "t", Target: "a"}, {Source: "a", Target: "b"}, {Source: "b", Target: "c"}, {Source: "c", Target: "d"}},
			want: []string{
				"error invalid_node_setting node=a field=timeoutMs",
				"error invalid_node_setting node=b field=timeoutMs",
				"error invalid_node_setting node=c field=onItemError",
			},
		},
		{
			name: "a required input needs a value or a connection",
			nodes: []wftypes.Node{
				trigger,
				{ID: "s", Type: "vt-source"},
				{ID: "empty", Type: "vt-action"},
				{ID: "wired", Type: "vt-action"},
				{ID: "each", Type: "vt-action", Inputs: []wftypes.Parameter{param("to", wftypes.Opaque{Value: "x"})}},
			},
			edges: []wftypes.Edge{
				{Source: "t", Target: "s"}, {Source: "s", Target: "empty"}, {Source: "s", Target: "each"},
				{Source: "s", Target: "wired", SourceOutput: "text", TargetInput: "to"},
			},
			want: []string{"warning missing_required_input node=empty field=to"},
		},
		{
			name: "templates that can never run",
			nodes: []wftypes.Node{
				trigger,
				{ID: "s", Type: "vt-source"},
				action("typo", param("body", "Dear {{ entty.name }}")),
				action("nested", param("body", map[string]any{"lines": []any{"{{ 1 + }}"}})),
				action("unclosed", param("body", "Dear {{ entity.name")),
				action("replaced", param("body", "{{ not valid }}")),
				action("fine", param("body", "{{ entity.anyField }} {{ entity.?maybe }} {{ node[\"s\"].outputs.text }}")),
			},
			edges: []wftypes.Edge{
				{Source: "t", Target: "s"}, {Source: "s", Target: "typo"}, {Source: "s", Target: "nested"},
				{Source: "s", Target: "unclosed"}, {Source: "s", Target: "fine"},
				{Source: "s", Target: "replaced", SourceOutput: "text", TargetInput: "body"},
			},
			want: []string{
				"warning invalid_expression node=typo field=body",
				"warning invalid_expression node=nested field=body",
				"warning invalid_expression node=unclosed field=body",
			},
		},
		{
			name: "conditions that can never be evaluated",
			nodes: []wftypes.Node{
				trigger,
				{ID: "ok", Type: "erp-condition", Inputs: []wftypes.Parameter{param("cel_expression", "amount > 1000 && status == 'approved'")}},
				{ID: "broken", Type: "erp-condition", Inputs: []wftypes.Parameter{param("cel_expression", "amount > ")}},
				{ID: "cel", Type: "cel-expression", Inputs: []wftypes.Parameter{param("input", map[string]any{}), param("expression", "amount >> 2")}},
				{ID: "templated", Type: "erp-condition", Inputs: []wftypes.Parameter{param("cel_expression", "{{ json.rule }}")}},
			},
			edges: []wftypes.Edge{{Source: "t", Target: "ok"}, {Source: "ok", Target: "broken"}, {Source: "broken", Target: "cel"}, {Source: "cel", Target: "templated"}},
			want: []string{
				"warning invalid_expression node=broken field=cel_expression",
				"warning invalid_expression node=cel field=expression",
			},
		},
		{
			name: "two steps certain to feed one input",
			nodes: []wftypes.Node{
				trigger,
				{ID: "s1", Type: "vt-source"}, {ID: "s2", Type: "vt-source"},
				{ID: "join", Type: "vt-action"},
			},
			edges: []wftypes.Edge{
				{Source: "t", Target: "s1"}, {Source: "t", Target: "s2"},
				{ID: "e1", Source: "s1", Target: "join", SourceOutput: "text", TargetInput: "to"},
				{ID: "e2", Source: "s2", Target: "join", SourceOutput: "text", TargetInput: "to"},
			},
			want: []string{"warning fan_in_conflict node=join edge=e2 field=to"},
		},
		{
			name: "alternative branches may share an input",
			nodes: []wftypes.Node{
				trigger,
				{ID: "c", Type: "vt-condition"},
				{ID: "yes", Type: "vt-source"}, {ID: "no", Type: "vt-source"},
				{ID: "join", Type: "vt-action"},
			},
			edges: []wftypes.Edge{
				{Source: "t", Target: "c"},
				{Source: "c", Target: "yes", SourceOutput: "true"}, {Source: "c", Target: "no", SourceOutput: "false"},
				{Source: "yes", Target: "join", SourceOutput: "text", TargetInput: "to"},
				{Source: "no", Target: "join", SourceOutput: "text", TargetInput: "to"},
			},
		},
		{
			name:  "steps without a trigger",
			nodes: []wftypes.Node{action("a")},
			want:  []string{"warning missing_trigger"},
		},
		{
			name:  "a step that hangs loose",
			nodes: []wftypes.Node{trigger, action("a"), action("stray"), action("strayChild")},
			edges: []wftypes.Edge{{Source: "t", Target: "a"}, {Source: "stray", Target: "strayChild"}},
			want:  []string{"warning node_not_connected node=stray", "warning node_not_connected node=strayChild"},
		},
		{
			name: "annotations are not steps",
			nodes: []wftypes.Node{
				trigger, action("a"),
				{ID: "note", Type: "sticky-note", Inputs: []wftypes.Parameter{param("text", "{{ not a template }}")}},
				{ID: "frame", Type: "group"}, {ID: "arrow", Type: "shape"}, {ID: "memo", Type: "note"},
			},
			edges: []wftypes.Edge{
				{Source: "t", Target: "a"},
				{Source: "note", Target: "a", SourceOutput: "text", TargetInput: "body"},
				{Source: "a", Target: "frame"}, {Source: "arrow", Target: "memo"},
			},
		},
		{
			name:  "too many nodes",
			nodes: []wftypes.Node{trigger, action("1"), action("2"), action("3"), action("4"), action("5"), action("6"), action("7"), action("8")},
			edges: []wftypes.Edge{
				{Source: "t", Target: "1"}, {Source: "1", Target: "2"}, {Source: "2", Target: "3"}, {Source: "3", Target: "4"},
				{Source: "4", Target: "5"}, {Source: "5", Target: "6"}, {Source: "6", Target: "7"}, {Source: "7", Target: "8"},
			},
			want: []string{"error node_limit_exceeded"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, ctx := validationService(t)
			issues, err := svc.ValidateGraph(ctx, tc.nodes, tc.edges)
			if err != nil {
				t.Fatalf("ValidateGraph: %v", err)
			}
			got := issueKeys(issues)
			if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Fatalf("issues:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(tc.want, "\n  "))
			}
			for _, issue := range issues {
				if issue.Message == "" {
					t.Fatalf("issue %s has no message", issue.Code)
				}
			}
		})
	}
}

// A workflow started by any trigger of the catalog has a trigger: the
// category decides, so the Slack bot and the HTTP request trigger count like
// the ones whose ids start with "receive-", and so does a logic graph's entry.
func TestValidateGraph_EveryCatalogTriggerStartsTheWorkflow(t *testing.T) {
	svc, ctx := validationService(t)
	reach := func(startType string) []string {
		t.Helper()
		issues, err := svc.ValidateGraph(ctx, []wftypes.Node{
			{ID: "start", Type: startType},
			{ID: "a", Type: "vt-action", Inputs: []wftypes.Parameter{param("to", "ops@example.com")}},
		}, []wftypes.Edge{{Source: "start", Target: "a"}})
		if err != nil {
			t.Fatal(err)
		}
		var found []string
		for _, issue := range issues {
			if issue.Code == wftypes.IssueMissingTrigger || issue.Code == wftypes.IssueNodeNotConnected {
				found = append(found, issue.Code)
			}
		}
		return found
	}
	for _, trigger := range []string{
		"http-webhook", "receive-erp-event", "receive-scheduled-trigger", "logic-input",
	} {
		if found := reach(trigger); len(found) != 0 {
			t.Errorf("%s starts the workflow, got %v", trigger, found)
		}
	}
	if found := reach("vt-free"); strings.Join(found, ",") != wftypes.IssueMissingTrigger {
		t.Errorf("a graph without a trigger must say so, got %v", found)
	}
}

func TestValidateGraph_IssueDetails(t *testing.T) {
	svc, ctx := validationService(t)
	issues, err := svc.ValidateGraph(ctx, []wftypes.Node{
		{ID: "t", Type: "receive-vt-event"},
		{ID: "wait", Type: "workflow-delay", Inputs: []wftypes.Parameter{param("delayMs", float64(400*24*60*60*1000))}},
		{ID: "mail", Type: "vt-action", Inputs: []wftypes.Parameter{param("to", "a@example.com"), param("body", "Dear {{ entty.name }}")}},
	}, []wftypes.Edge{{Source: "t", Target: "wait"}, {Source: "wait", Target: "mail"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 2 {
		t.Fatalf("issues = %v", issueKeys(issues))
	}
	delay, template := issues[0], issues[1]
	if delay.Params["requestedMs"] != int64(34560000000) || delay.Params["maxMs"] != int64(31536000000) ||
		!strings.Contains(delay.Message, "a delay of 9600h0m0s is longer than the maximum of 8760h0m0s") {
		t.Fatalf("delay issue = %+v", delay)
	}
	if template.Params["expression"] != "entty.name" || !strings.Contains(template.Message, "{{ entty.name }}") ||
		!strings.Contains(template.Message, "undeclared reference") {
		t.Fatalf("template issue = %+v", template)
	}
}

// The save gate answers 422 with every issue, errors and warnings alike, so
// the canvas can mark all of them from one response. Warnings never block.
func TestCheckGraph(t *testing.T) {
	svc, ctx := validationService(t)
	draft := []wftypes.Node{{ID: "a", Type: "vt-action", Inputs: []wftypes.Parameter{param("body", "{{ 1 + }}")}}}
	if err := svc.CheckGraph(ctx, draft, nil); err != nil {
		t.Fatalf("a draft with warnings only must save, got %v", err)
	}

	broken := append(draft,
		wftypes.Node{ID: "x", Type: "no-such-type"},
		wftypes.Node{ID: "y", Type: "also-missing"},
	)
	err := svc.CheckGraph(ctx, broken, []wftypes.Edge{{ID: "e1", Source: "a", Target: "ghost"}})
	if err == nil {
		t.Fatal("a graph with errors must be refused")
	}
	if status := apperr.HTTPStatus(err); status != 422 {
		t.Fatalf("status = %d (%v), want 422", status, err)
	}
	if !strings.Contains(err.Error(), "unknown node type no-such-type") || !strings.Contains(err.Error(), "and 2 more problems") {
		t.Fatalf("message = %q", err.Error())
	}
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("error is %T, want an *apperr.AppError", err)
	}
	details, _ := appErr.Details.(map[string]any)
	issues, _ := details["issues"].([]wftypes.GraphIssue)
	got := issueKeys(issues)
	want := []string{
		"warning invalid_expression node=a field=body",
		"warning missing_required_input node=a field=to",
		"error unknown_node_type node=x",
		"error unknown_node_type node=y",
		"error edge_target_missing edge=e1",
		"warning missing_trigger",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("issues:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}
