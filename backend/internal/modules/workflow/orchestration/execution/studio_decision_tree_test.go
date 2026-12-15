package execution

import (
	"context"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/erp"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/http"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/logic"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/scheduled"
)

func TestStudioDecisionTreeTakesMatchingBranch(t *testing.T) {
	wf := &wftypes.Workflow{
		ID: "wf-studio-tree",
		Nodes: []wftypes.Node{
			{ID: "trig", Type: "receive-erp-event", Inputs: []wftypes.Parameter{
				{Name: "eventName", Value: "order.created"},
			}},
			{ID: "cond", Type: "erp-condition", Inputs: []wftypes.Parameter{
				{Name: "cel_expression", Value: "amount > 1000"},
				{Name: "input", Value: map[string]any{}},
			}},
			{ID: "branch", Type: "switch-fork", Inputs: []wftypes.Parameter{
				{Name: "selector", Value: "{{entity.status}}"},
				{Name: "value", Value: "{{entity.id}}"},
				{Name: "case_1", Value: "approved"},
				{Name: "case_2", Value: "pending"},
			}},
			{ID: "approved", Type: "logic-output", Inputs: []wftypes.Parameter{
				{Name: "result", Value: map[string]any{"path": "approved"}},
			}},
			{ID: "pending", Type: "logic-output", Inputs: []wftypes.Parameter{
				{Name: "result", Value: map[string]any{"path": "pending"}},
			}},
			{ID: "below", Type: "logic-output", Inputs: []wftypes.Parameter{
				{Name: "result", Value: map[string]any{"path": "below"}},
			}},
		},
		Edges: []wftypes.Edge{
			{Source: "trig", Target: "cond"},
			{Source: "cond", Target: "branch", SourceOutput: "true"},
			{Source: "cond", Target: "below", SourceOutput: "false"},
			{Source: "branch", Target: "approved", SourceOutput: "case_1"},
			{Source: "branch", Target: "pending", SourceOutput: "case_2"},
		},
	}
	env := nodes.Env{ERPTrigger: &nodes.ERPTriggerData{
		EventType: "order.created",
		EntityID:  "ord-1",
		ActorID:   "user-9",
		TenantID:  "ten-1",
		Timestamp: "2026-10-05T07:16:08Z",
		Payload:   map[string]any{"amount": 1500.0, "status": "approved"},
	}}

	exec, err := NewExecutor(nodes.Default, env).Execute(context.Background(), wf)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if exec.Status != wftypes.StatusCompleted {
		t.Fatalf("status = %s err=%s", exec.Status, exec.Error)
	}
	byID := map[string]wftypes.NodeExecution{}
	for _, ne := range exec.NodeExecutions {
		byID[ne.NodeID] = ne
	}
	if byID["cond"].Status != wftypes.StatusCompleted {
		t.Fatalf("condition status = %s err=%s", byID["cond"].Status, byID["cond"].Error)
	}
	if _, ok := byID["cond"].Outputs["true"]; !ok {
		t.Fatalf("condition outputs = %#v", byID["cond"].Outputs)
	}
	if _, ok := byID["cond"].Outputs["false"]; ok {
		t.Fatal("condition emitted the false port")
	}
	if byID["branch"].Status != wftypes.StatusCompleted {
		t.Fatalf("branch status = %s err=%s", byID["branch"].Status, byID["branch"].Error)
	}
	if byID["branch"].Outputs["case_1"] != "ord-1" {
		t.Fatalf("case_1 = %#v", byID["branch"].Outputs["case_1"])
	}
	if _, ok := byID["branch"].Outputs["case_2"]; ok {
		t.Fatal("branch emitted case_2")
	}
	if _, ok := byID["branch"].Outputs["default"]; ok {
		t.Fatal("branch emitted default")
	}
	if byID["approved"].Status != wftypes.StatusCompleted {
		t.Fatalf("approved status = %s", byID["approved"].Status)
	}
	if byID["pending"].Status != wftypes.StatusSkipped {
		t.Fatalf("pending status = %s, want skipped", byID["pending"].Status)
	}
	if byID["below"].Status != wftypes.StatusSkipped {
		t.Fatalf("below status = %s, want skipped", byID["below"].Status)
	}
}

func TestExecutorResolvesNestedStudioTemplates(t *testing.T) {
	wf := &wftypes.Workflow{
		ID: "wf-nested-templates",
		Nodes: []wftypes.Node{
			{ID: "trig", Type: "receive-erp-event", Inputs: []wftypes.Parameter{
				{Name: "eventName", Value: "order.created"},
			}},
			{ID: "out", Type: "logic-output", Inputs: []wftypes.Parameter{
				{Name: "result", Value: map[string]any{
					"status": "{{entity.status}}",
					"id":     "{{entity.id}}",
					"phone":  "{{entity.?phone}}",
					"by":     "{{user.id}}",
					"tags":   []any{"{{entity.status}}", map[string]any{"name": "{{user.name}}"}},
				}},
			}},
		},
		Edges: []wftypes.Edge{
			{Source: "trig", Target: "out"},
		},
	}
	env := nodes.Env{ERPTrigger: &nodes.ERPTriggerData{
		EventType: "order.created",
		EntityID:  "ord-1",
		ActorID:   "user-9",
		Payload:   map[string]any{"status": "approved", "amount": 42.0},
	}}

	exec, err := NewExecutor(nodes.Default, env).Execute(context.Background(), wf)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if exec.Status != wftypes.StatusCompleted {
		t.Fatalf("status = %s err=%s", exec.Status, exec.Error)
	}
	var result map[string]any
	for _, ne := range exec.NodeExecutions {
		if ne.NodeID != "out" {
			continue
		}
		result, _ = ne.Outputs["result"].(map[string]any)
	}
	if result["status"] != "approved" || result["id"] != "ord-1" || result["by"] != "user-9" {
		t.Fatalf("result = %#v", result)
	}
	if phone, present := result["phone"]; !present || phone != nil {
		t.Fatalf("an optional field the record lacks is null, got %#v", result["phone"])
	}
	tags, ok := result["tags"].([]any)
	if !ok || len(tags) != 2 || tags[0] != "approved" {
		t.Fatalf("tags = %#v", result["tags"])
	}
	name, ok := tags[1].(map[string]any)
	if !ok || name["name"] != "" {
		t.Fatalf("nested name = %#v", tags[1])
	}
}

// missingStatusWorkflow branches on a field the event payload does not carry.
func missingStatusWorkflow(selector string) *wftypes.Workflow {
	return &wftypes.Workflow{
		ID: "wf-missing-status",
		Nodes: []wftypes.Node{
			{ID: "trig", Type: "receive-erp-event", Inputs: []wftypes.Parameter{
				{Name: "eventName", Value: "order.created"},
			}},
			{ID: "cond", Type: "erp-condition", Inputs: []wftypes.Parameter{
				{Name: "cel_expression", Value: "amount > 1000"},
				{Name: "input", Value: map[string]any{}},
			}},
			{ID: "branch", Type: "switch-fork", Inputs: []wftypes.Parameter{
				{Name: "selector", Value: selector},
				{Name: "value", Value: "{{entity.id}}"},
				{Name: "case_1", Value: "approved"},
			}},
			{ID: "approved", Type: "logic-output", Inputs: []wftypes.Parameter{
				{Name: "result", Value: map[string]any{"path": "approved"}},
			}},
			{ID: "otherwise", Type: "logic-output", Inputs: []wftypes.Parameter{
				{Name: "result", Value: map[string]any{"path": "otherwise"}},
			}},
		},
		Edges: []wftypes.Edge{
			{Source: "trig", Target: "cond"},
			{Source: "cond", Target: "branch", SourceOutput: "true"},
			{Source: "branch", Target: "approved", SourceOutput: "case_1"},
			{Source: "branch", Target: "otherwise", SourceOutput: "default"},
		},
	}
}

func missingStatusEnv() nodes.Env {
	return nodes.Env{ERPTrigger: &nodes.ERPTriggerData{
		EventType: "order.created",
		EntityID:  "ord-1",
		Payload:   map[string]any{"amount": 1500.0},
	}}
}

// A branch on a field that may be absent says so with an optional read and a
// default; the blank selector then takes the default path.
func TestStudioDecisionTreeOptionalStatusTakesDefault(t *testing.T) {
	wf := missingStatusWorkflow(`{{ entity.?status.orValue("") }}`)
	exec, err := NewExecutor(nodes.Default, missingStatusEnv()).Execute(context.Background(), wf)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if exec.Status != wftypes.StatusCompleted {
		t.Fatalf("status = %s err=%s", exec.Status, exec.Error)
	}
	byID := map[string]wftypes.NodeExecution{}
	for _, ne := range exec.NodeExecutions {
		byID[ne.NodeID] = ne
	}
	if byID["branch"].Status != wftypes.StatusCompleted {
		t.Fatalf("branch status = %s err=%s outputs=%#v", byID["branch"].Status, byID["branch"].Error, byID["branch"].Outputs)
	}
	if byID["branch"].Outputs["default"] != "ord-1" {
		t.Fatalf("default = %#v", byID["branch"].Outputs["default"])
	}
	if _, ok := byID["branch"].Outputs["case_1"]; ok {
		t.Fatal("missing status matched a case")
	}
	if byID["otherwise"].Status != wftypes.StatusCompleted {
		t.Fatalf("otherwise status = %s", byID["otherwise"].Status)
	}
	if byID["approved"].Status != wftypes.StatusSkipped || byID["approved"].SkipReason != wftypes.SkipBranchNotTaken {
		t.Fatalf("approved = %s (%s), want skipped: branch not taken", byID["approved"].Status, byID["approved"].SkipReason)
	}
}

// A plain read of a field the record does not have is blank: the Branch takes
// its Otherwise path, as it does for an explicitly optional read, and the
// step carries a warning naming the field so a typo in it does not go
// unnoticed. (Under the strict rule this replaces, the step failed.)
func TestStudioDecisionTreeMissingStatusTakesDefaultWithAWarning(t *testing.T) {
	wf := missingStatusWorkflow("{{entity.status}}")
	exec, err := NewExecutor(nodes.Default, missingStatusEnv()).Execute(context.Background(), wf)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if exec.Status != wftypes.StatusCompleted {
		t.Fatalf("status = %s err=%s", exec.Status, exec.Error)
	}
	byID := map[string]wftypes.NodeExecution{}
	for _, ne := range exec.NodeExecutions {
		byID[ne.NodeID] = ne
	}
	branch := byID["branch"]
	if branch.Status != wftypes.StatusCompleted || branch.Outputs["default"] != "ord-1" {
		t.Fatalf("branch = %s %q outputs=%#v", branch.Status, branch.Error, branch.Outputs)
	}
	if _, matched := branch.Outputs["case_1"]; matched {
		t.Fatal("missing status matched a case")
	}
	want := []wftypes.NodeWarning{{Code: wftypes.WarnMissingField, Input: "selector", Expression: "entity.status", Path: "entity.status"}}
	if !reflect.DeepEqual(branch.Warnings, want) {
		t.Fatalf("warnings = %+v, want %+v", branch.Warnings, want)
	}
	if byID["otherwise"].Status != wftypes.StatusCompleted {
		t.Fatalf("otherwise status = %s", byID["otherwise"].Status)
	}
	if byID["approved"].Status != wftypes.StatusSkipped || byID["approved"].SkipReason != wftypes.SkipBranchNotTaken {
		t.Fatalf("approved = %s (%s), want skipped: branch not taken", byID["approved"].Status, byID["approved"].SkipReason)
	}
}

// The studio's Branch step always forwards {{entity.id}} as its value, and
// the author cannot change that. Behind a trigger that carries no record (a
// manual or scheduled start, a webhook) the id is empty, and the branch must
// still route instead of failing on the missing key.
func TestStudioBranchBehindTriggersWithoutARecord(t *testing.T) {
	for name, trigger := range map[string]wftypes.Node{
		"manual":   {ID: "trig", Type: "receive-scheduled-trigger", Inputs: []wftypes.Parameter{input("scheduleExpression", "manual-execution")}},
		"schedule": {ID: "trig", Type: "receive-scheduled-trigger", Inputs: []wftypes.Parameter{input("scheduleExpression", "0 9 * * *")}},
		"webhook":  {ID: "trig", Type: "http-webhook"},
	} {
		t.Run(name, func(t *testing.T) {
			wf := &wftypes.Workflow{
				ID: "wf-branch-" + name,
				Nodes: []wftypes.Node{
					trigger,
					{ID: "branch", Type: "switch-fork", Inputs: []wftypes.Parameter{
						input("value", "{{entity.id}}"),
						input("selector", `{{ entity.?status.orValue("") }}`),
						input("cases", float64(1)),
						input("case_1", "approved"),
					}},
					{ID: "approved", Type: "logic-output", Inputs: []wftypes.Parameter{input("result", map[string]any{"path": "approved"})}},
					{ID: "otherwise", Type: "logic-output", Inputs: []wftypes.Parameter{input("result", map[string]any{"path": "otherwise"})}},
				},
				Edges: []wftypes.Edge{
					{Source: "trig", Target: "branch"},
					{Source: "branch", Target: "approved", SourceOutput: "case_1"},
					{Source: "branch", Target: "otherwise", SourceOutput: "default"},
				},
			}
			exec, byID := mustExecute(t, NewExecutor(nodes.Default, nodes.Env{}), context.Background(), wf)
			if exec.Status != wftypes.StatusCompleted {
				t.Fatalf("status = %s err=%q branch=%q", exec.Status, exec.Error, byID["branch"].Error)
			}
			branch := byID["branch"]
			if value, routed := branch.Outputs["default"]; !routed || value != "" || len(branch.Outputs) != 1 {
				t.Fatalf("branch outputs = %#v, want only default carrying the empty id", branch.Outputs)
			}
			if byID["otherwise"].Status != wftypes.StatusCompleted {
				t.Fatalf("otherwise = %s %q", byID["otherwise"].Status, byID["otherwise"].Error)
			}
			if byID["approved"].Status != wftypes.StatusSkipped || byID["approved"].SkipReason != wftypes.SkipBranchNotTaken {
				t.Fatalf("approved = %s (%s), want skipped: branch not taken", byID["approved"].Status, byID["approved"].SkipReason)
			}
		})
	}
}
