package decision_table

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const draftTreeJDM = `{"nodes":[
 {"id":"in","type":"inputNode","name":"Request","position":{"x":0,"y":0}},
 {"id":"sw","type":"switchNode","name":"Size","position":{"x":0,"y":0},"content":{"hitPolicy":"first","statements":[{"id":"big","condition":"amount > 100"},{"id":"else","condition":""}]}},
 {"id":"a","type":"expressionNode","name":"Big","position":{"x":0,"y":0},"content":{"expressions":[{"id":"e1","key":"tier","value":"\"big\""}]}},
 {"id":"b","type":"expressionNode","name":"Small","position":{"x":0,"y":0},"content":{"expressions":[{"id":"e2","key":"tier","value":"\"small\""}]}},
 {"id":"out","type":"outputNode","name":"Response","position":{"x":0,"y":0}}],
"edges":[{"id":"1","sourceId":"in","targetId":"sw"},{"id":"2","sourceId":"sw","sourceHandle":"big","targetId":"a"},{"id":"3","sourceId":"sw","sourceHandle":"else","targetId":"b"},{"id":"4","sourceId":"a","targetId":"out"},{"id":"5","sourceId":"b","targetId":"out"}]}`

type refuseInput struct{}

func (refuseInput) ValidateLogicInput(string, map[string]any) error {
	return errors.New("amount must be a number")
}

func TestEvaluateDecisionDraft_TracesTheBranchTaken(t *testing.T) {
	svc := NewService(&stubDecisionTableRepo{}, Rules{}, nil)
	got, err := svc.EvaluateDecisionDraft(context.Background(), "sales.credit_check", []byte(draftTreeJDM), map[string]any{"amount": 500}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Result["tier"] != "big" {
		t.Fatalf("result = %v, want tier big", got.Result)
	}
	var branches []string
	for _, step := range got.Trace {
		if step.NodeID == "b" {
			t.Fatal("the branch not taken ran")
		}
		if step.NodeID == "sw" {
			branches = step.Branches
		}
	}
	if len(branches) != 1 || branches[0] != "big" {
		t.Fatalf("switch branches = %v, want [big]", branches)
	}
}

func TestEvaluateDecisionDraft_RefusesWhatAStoredTableMayNotHold(t *testing.T) {
	svc := NewService(&stubDecisionTableRepo{}, Rules{}, nil)
	doc := `{"nodes":[{"id":"f","type":"functionNode","name":"JS"}],"edges":[]}`
	if _, err := svc.EvaluateDecisionDraft(context.Background(), "sales.credit_check", []byte(doc), map[string]any{}, nil); err == nil {
		t.Fatal("a function node was evaluated")
	}
}

func TestEvaluateDecisionDraft_ChecksTheRuleAndItsInput(t *testing.T) {
	svc := NewService(&stubDecisionTableRepo{}, Rules{}, nil)
	if _, err := svc.EvaluateDecisionDraft(context.Background(), " ", []byte(draftTreeJDM), nil, nil); err == nil {
		t.Fatal("a draft without a rule was evaluated")
	}
	_, err := svc.EvaluateDecisionDraft(context.Background(), "sales.credit_check", []byte(draftTreeJDM), map[string]any{"amount": "x"}, refuseInput{})
	if err == nil || !strings.Contains(err.Error(), "amount must be a number") {
		t.Fatalf("err = %v, want the input refusal", err)
	}
	big := []byte(strings.Repeat(" ", maxDraftDocumentBytes+1))
	if _, err := svc.EvaluateDecisionDraft(context.Background(), "sales.credit_check", big, nil, nil); err == nil {
		t.Fatal("an oversized draft was evaluated")
	}
}

// A draft decides on what production gives the rule's tables, so it takes the
// path production would, and a rule that does not exist is not evaluated.
func TestEvaluateDecisionDraft_DecidesOnWhatProductionGivesTheRule(t *testing.T) {
	notFound := errors.New("not found")
	svc := NewService(&stubDecisionTableRepo{}, Rules{
		Exists: func(key string) bool { return key == "sales.credit_check" },
		Enrich: func(key string, input map[string]any) map[string]any {
			out := map[string]any{"amount": 500}
			for k, v := range input {
				out[k] = v
			}
			return out
		},
	}, notFound)
	got, err := svc.EvaluateDecisionDraft(context.Background(), "sales.credit_check", []byte(draftTreeJDM), map[string]any{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Result["tier"] != "big" {
		t.Fatalf("result = %v, want the branch production's input takes", got.Result)
	}
	if _, err := svc.EvaluateDecisionDraft(context.Background(), "no.such_rule", []byte(draftTreeJDM), nil, nil); !errors.Is(err, notFound) {
		t.Fatalf("err = %v, want not found", err)
	}
}
