package logic_test

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	logicnodes "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/logic"
)

type fakeRules struct {
	key      string
	input    map[string]any
	decision nodes.BusinessRuleDecision
	err      error
}

func (f *fakeRules) RunBusinessRule(_ context.Context, key string, input map[string]any) (nodes.BusinessRuleDecision, error) {
	f.key, f.input = key, input
	return f.decision, f.err
}

func runBusinessRule(t *testing.T, inputs map[string]any, env nodes.Env) nodes.NodeResult {
	t.Helper()
	res, err := logicnodes.BusinessRuleNode{}.Execute(nodes.NodeContext{Inputs: inputs, Env: env, Ctx: context.Background()})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestBusinessRuleNode_ReturnsTheDecision(t *testing.T) {
	path := []map[string]any{{"nodeId": "table", "matchedRules": []string{"r1"}}}
	rules := &fakeRules{decision: nodes.BusinessRuleDecision{
		Output: map[string]any{"approved": false}, Source: "company", Revision: 3, Path: path,
	}}
	res := runBusinessRule(t, map[string]any{
		"ruleKey": " sales.credit_check ",
		"input":   `{"amount": 9000}`,
	}, nodes.Env{Rules: rules})
	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	if rules.key != "sales.credit_check" || rules.input["amount"] != float64(9000) {
		t.Fatalf("rule asked with %q %v", rules.key, rules.input)
	}
	if out := res.Outputs["output"].(map[string]any); out["approved"] != false {
		t.Fatalf("output = %v", out)
	}
	if res.Outputs["source"] != "company" || res.Outputs["revision"] != 3 {
		t.Fatalf("source/revision = %v/%v", res.Outputs["source"], res.Outputs["revision"])
	}
	trace := res.Outputs["trace"].(map[string]any)
	if trace["ruleKey"] != "sales.credit_check" || trace["steps"] == nil {
		t.Fatalf("trace = %v", trace)
	}
}

func TestBusinessRuleNode_EmptyInputDecidesOnTheEventRecord(t *testing.T) {
	rules := &fakeRules{decision: nodes.BusinessRuleDecision{Output: map[string]any{"ok": true}}}
	res := runBusinessRule(t, map[string]any{"ruleKey": "sales.credit_check"}, nodes.Env{
		Rules:      rules,
		ERPTrigger: &nodes.ERPTriggerData{Payload: map[string]any{"amount": 120}},
	})
	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	if rules.input["amount"] != 120 {
		t.Fatalf("input = %v", rules.input)
	}
	if _, ok := res.Outputs["trace"].(map[string]any)["steps"]; ok {
		t.Fatal("a decision without a path has no steps")
	}
}

func TestBusinessRuleNode_Failures(t *testing.T) {
	cases := []struct {
		name   string
		inputs map[string]any
		env    nodes.Env
		want   string
	}{
		{"no key", map[string]any{"ruleKey": "  "}, nodes.Env{Rules: &fakeRules{}}, "ruleKey is required"},
		{"bad input", map[string]any{"ruleKey": "k", "input": "[1]"}, nodes.Env{Rules: &fakeRules{}}, "input must be a JSON object"},
		{"inside a rule", map[string]any{"ruleKey": "k"}, nodes.Env{}, "business rules are not available here"},
		{"cannot run", map[string]any{"ruleKey": "k"}, nodes.Env{Rules: &fakeRules{err: errors.New("not published")}}, "not published"},
		{"ran and failed", map[string]any{"ruleKey": "k"}, nodes.Env{Rules: &fakeRules{decision: nodes.BusinessRuleDecision{Error: "no row matched"}}}, "no row matched"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := runBusinessRule(t, tc.inputs, tc.env).Error; got != tc.want {
				t.Fatalf("error = %q, want %q", got, tc.want)
			}
		})
	}
}
