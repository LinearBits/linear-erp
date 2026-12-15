package logic

import (
	"errors"
	"testing"
)

const explainTreeJDM = `{"nodes":[
 {"id":"in","type":"inputNode","name":"Request","position":{"x":0,"y":0}},
 {"id":"sw","type":"switchNode","name":"Order size","position":{"x":0,"y":0},"content":{"hitPolicy":"first","statements":[{"id":"big","condition":"amount > 100"},{"id":"else","condition":""}]}},
 {"id":"tbl","type":"decisionTableNode","name":"Regional discount","position":{"x":0,"y":0},"content":{"hitPolicy":"first","inputs":[{"id":"c1","field":"region","name":"Region","type":"expression"}],"outputs":[{"id":"o1","field":"discount","name":"Discount","type":"expression"}],"rules":[{"_id":"eu","c1":"\"EU\"","o1":"10"},{"_id":"rest","c1":"","o1":"5"}]}},
 {"id":"ex","type":"expressionNode","name":"No discount","position":{"x":0,"y":0},"content":{"expressions":[{"id":"e1","key":"discount","value":"0"}]}},
 {"id":"out","type":"outputNode","name":"Response","position":{"x":0,"y":0}}],
"edges":[{"id":"a","sourceId":"in","targetId":"sw","type":"edge"},{"id":"b","sourceId":"sw","targetId":"tbl","sourceHandle":"big","type":"edge"},{"id":"c","sourceId":"sw","targetId":"ex","sourceHandle":"else","type":"edge"},{"id":"d","sourceId":"tbl","targetId":"out","type":"edge"},{"id":"e","sourceId":"ex","targetId":"out","type":"edge"}]}`

const explainCollectJDM = `{"nodes":[
 {"id":"in","type":"inputNode","name":"Request","position":{"x":0,"y":0}},
 {"id":"tbl","type":"decisionTableNode","name":"Flags","position":{"x":0,"y":0},"content":{"hitPolicy":"collect","inputs":[{"id":"c1","field":"amount","name":"Amount","type":"expression"}],"outputs":[{"id":"o1","field":"flag","name":"Flag","type":"expression"}],"rules":[{"_id":"large","c1":"> 10","o1":"\"large\""},{"_id":"any","c1":"","o1":"\"seen\""},{"_id":"huge","c1":"> 1000","o1":"\"huge\""}]}},
 {"id":"out","type":"outputNode","name":"Response","position":{"x":0,"y":0}}],
"edges":[{"id":"a","sourceId":"in","targetId":"tbl","type":"edge"},{"id":"b","sourceId":"tbl","targetId":"out","type":"edge"}]}`

func stepByID(steps []TraceStep, id string) (TraceStep, bool) {
	for _, s := range steps {
		if s.NodeID == id {
			return s, true
		}
	}
	return TraceStep{}, false
}

func TestExplainFollowsTheBranchTaken(t *testing.T) {
	got, err := NewZen().Explain([]byte(explainTreeJDM), map[string]any{"amount": 150, "region": "EU"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Result["discount"] != float64(10) {
		t.Fatalf("result = %v, want discount 10", got.Result)
	}
	if _, ran := stepByID(got.Trace, "ex"); ran {
		t.Fatal("the branch not taken has a step")
	}
	sw, ok := stepByID(got.Trace, "sw")
	if !ok || sw.Type != "switchNode" || len(sw.Branches) != 1 || sw.Branches[0] != "big" {
		t.Fatalf("switch step = %+v, want branch big", sw)
	}
	tbl, ok := stepByID(got.Trace, "tbl")
	if !ok || len(tbl.MatchedRules) != 1 || tbl.MatchedRules[0] != "eu" {
		t.Fatalf("table step = %+v, want rule eu", tbl)
	}
	for i := 1; i < len(got.Trace); i++ {
		if got.Trace[i-1].Order > got.Trace[i].Order {
			t.Fatalf("steps out of order: %+v", got.Trace)
		}
	}
	if got.Trace[0].NodeID != "in" {
		t.Fatalf("first step = %s, want the request", got.Trace[0].NodeID)
	}
}

func TestExplainTakesTheOtherBranch(t *testing.T) {
	got, err := NewZen().Explain([]byte(explainTreeJDM), map[string]any{"amount": 20, "region": "EU"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Result["discount"] != float64(0) {
		t.Fatalf("result = %v, want discount 0", got.Result)
	}
	if _, ran := stepByID(got.Trace, "tbl"); ran {
		t.Fatal("the table on the branch not taken has a step")
	}
	sw, _ := stepByID(got.Trace, "sw")
	if len(sw.Branches) != 1 || sw.Branches[0] != "else" {
		t.Fatalf("switch branches = %v, want else", sw.Branches)
	}
}

func TestExplainListsEveryRowACollectTableMatched(t *testing.T) {
	got, err := NewZen().Explain([]byte(explainCollectJDM), map[string]any{"amount": 50})
	if err != nil {
		t.Fatal(err)
	}
	tbl, _ := stepByID(got.Trace, "tbl")
	if len(tbl.MatchedRules) != 2 || tbl.MatchedRules[0] != "large" || tbl.MatchedRules[1] != "any" {
		t.Fatalf("matched rules = %v, want [large any]", tbl.MatchedRules)
	}
}

func TestExplainRefusesWhatEvaluateRefuses(t *testing.T) {
	doc := `{"nodes":[{"id":"f","type":"functionNode","name":"JS"}],"edges":[]}`
	if _, err := NewZen().Explain([]byte(doc), map[string]any{}); !errors.Is(err, ErrJDMNodeNotAllowed) {
		t.Fatalf("err = %v, want ErrJDMNodeNotAllowed", err)
	}
}

func TestTraceStepsToleratesAnUnreadableTrace(t *testing.T) {
	if steps := traceSteps([]byte(`[1,2]`), nil, true); len(steps) != 0 {
		t.Fatalf("steps = %v, want none", steps)
	}
}

// Production runs keep the path, not what each step received and returned.
func TestExplainPath_KeepsThePathOnly(t *testing.T) {
	got, err := NewZen().ExplainPath([]byte(explainTreeJDM), map[string]any{"amount": 150, "region": "EU"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Trace) == 0 {
		t.Fatal("want the path")
	}
	matched := false
	for _, step := range got.Trace {
		if step.Input != nil || step.Output != nil {
			t.Fatalf("a path step carries no data, got %+v", step)
		}
		matched = matched || len(step.MatchedRules) > 0
	}
	if !matched {
		t.Fatalf("the path names the rows that matched, got %+v", got.Trace)
	}
}

// Authors' documents wait for no other: while every author slot is taken the
// next is refused at once, and a slot is given back after each evaluation.
func TestExplain_OneAuthorDocumentAtATime(t *testing.T) {
	for range cap(authorSlots) {
		authorSlots <- struct{}{}
	}
	_, err := NewZen().Explain([]byte(explainTreeJDM), map[string]any{"amount": 150, "region": "EU"})
	for range cap(authorSlots) {
		<-authorSlots
	}
	if !errors.Is(err, ErrDecisionBusy) {
		t.Fatalf("err = %v, want ErrDecisionBusy", err)
	}
	if _, err := NewZen().Explain([]byte(explainTreeJDM), map[string]any{"amount": 150, "region": "EU"}); err != nil {
		t.Fatal(err)
	}
	if len(authorSlots) != 0 {
		t.Fatal("the author slot must be given back")
	}
}
