package logic_test

import (
	"context"
	_ "embed"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	logicnodes "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/logic"
)

//go:embed testdata/table.json
var sampleJDM []byte

type stubLoader struct {
	jdm []byte
}

func (s stubLoader) DecisionTableJDM(_ context.Context, _ string) ([]byte, error) {
	return s.jdm, nil
}

func TestDecisionTableNode_EvaluatesJDM(t *testing.T) {
	nc := nodes.NodeContext{
		Inputs: map[string]any{
			"input":   map[string]any{"input": 20},
			"tableId": "table-1",
		},
		Env: nodes.Env{DecisionTables: stubLoader{jdm: sampleJDM}},
		Ctx: context.Background(),
	}
	res, err := logicnodes.DecisionTableNode{}.Execute(nc)
	if err != nil {
		t.Fatal(err)
	}
	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	if res.Outputs["output"] == nil {
		t.Fatal("expected output")
	}
}

func TestDecisionTableNode_EmptyInputUsesEventPayload(t *testing.T) {
	res, err := logicnodes.DecisionTableNode{}.Execute(nodes.NodeContext{
		Inputs: map[string]any{
			"input":   map[string]any{},
			"tableId": "table-1",
		},
		Env: nodes.Env{
			DecisionTables: stubLoader{jdm: sampleJDM},
			ERPTrigger:     &nodes.ERPTriggerData{Payload: map[string]any{"input": 20}},
		},
		Ctx: context.Background(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Error != "" {
		t.Fatalf("empty input should evaluate the event payload: %s", res.Error)
	}
	if res.Outputs["output"] == nil {
		t.Fatal("expected output")
	}
}

func TestDecisionTableNode_RejectsUnresolvedInputAndTable(t *testing.T) {
	tests := []struct {
		name string
		nc   nodes.NodeContext
		want string
	}{
		{
			name: "input must be object",
			nc: nodes.NodeContext{
				Inputs: map[string]any{"input": "bad", "tableId": "table-1"},
			},
			want: "input must be a JSON object",
		},
		{
			name: "table id required",
			nc: nodes.NodeContext{
				Inputs: map[string]any{"input": map[string]any{}},
			},
			want: "tableId is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := logicnodes.DecisionTableNode{}.Execute(tt.nc)
			if err != nil {
				t.Fatal(err)
			}
			if res.Error != tt.want {
				t.Fatalf("error=%q want %q", res.Error, tt.want)
			}
		})
	}
}

// recordingLoader records the table references it is asked for.
type recordingLoader struct {
	jdm  []byte
	refs []string
}

func (l *recordingLoader) DecisionTableJDM(_ context.Context, ref string) ([]byte, error) {
	l.refs = append(l.refs, ref)
	return l.jdm, nil
}

func TestDecisionTableNode_AlwaysLoadsItsTableThroughTheLoader(t *testing.T) {
	tests := []struct {
		name     string
		inputs   map[string]any
		metadata map[string]string
		wantRef  string
	}{
		{
			name:     "a template placeholder is resolved by the loader, not by an embedded default",
			inputs:   map[string]any{"input": map[string]any{"input": 20}},
			metadata: map[string]string{"tableId": "platform-default", "logicKey": "pricing.resolve"},
			wantRef:  "platform-default",
		},
		{
			name:     "the reference bound for the run wins over the stored metadata",
			inputs:   map[string]any{"input": map[string]any{"input": 20}, "tableId": "rev:r1/tbl-1"},
			metadata: map[string]string{"tableId": "tbl-1"},
			wantRef:  "rev:r1/tbl-1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loader := &recordingLoader{jdm: sampleJDM}
			res, err := logicnodes.DecisionTableNode{}.Execute(nodes.NodeContext{
				Inputs:   tt.inputs,
				Metadata: tt.metadata,
				Env:      nodes.Env{DecisionTables: loader},
				Ctx:      context.Background(),
			})
			if err != nil || res.Error != "" {
				t.Fatalf("execute: err=%v node error=%q", err, res.Error)
			}
			if len(loader.refs) != 1 || loader.refs[0] != tt.wantRef {
				t.Fatalf("the node must ask the loader for %q, got %v", tt.wantRef, loader.refs)
			}
		})
	}
}

func TestDecisionTableNode_RefusesAnInputThatIsNotAnObject(t *testing.T) {
	res, err := logicnodes.DecisionTableNode{}.Execute(nodes.NodeContext{
		Inputs: map[string]any{"input": []any{20}, "tableId": "table-1"},
		Env: nodes.Env{
			DecisionTables: stubLoader{jdm: sampleJDM},
			ERPTrigger:     &nodes.ERPTriggerData{Payload: map[string]any{"input": 20}},
		},
		Ctx: context.Background(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Error != "input must be a JSON object" {
		t.Fatalf("error = %q, outputs %#v; want the input refused instead of the event payload evaluated", res.Error, res.Outputs)
	}
}

type draftPreviewLoader struct {
	liveJDM    []byte
	liveErr    error
	draftJDM   []byte
	draftCalls int
	liveCalls  int
}

func (l *draftPreviewLoader) DecisionTableJDM(_ context.Context, _ string) ([]byte, error) {
	l.liveCalls++
	return l.liveJDM, l.liveErr
}

func (l *draftPreviewLoader) DecisionTableJDMForTest(_ context.Context, _ string) ([]byte, string, error) {
	l.draftCalls++
	return l.draftJDM, "draft", nil
}

func TestDecisionTableNode_TestRunPreviewsDraftWhileLiveStaysPublishedOnly(t *testing.T) {
	loader := &draftPreviewLoader{
		liveJDM:  sampleJDM,
		draftJDM: sampleJDM,
	}

	// Live run (TestRun=false) MUST call DecisionTableJDM, never DecisionTableJDMForTest.
	liveRes, err := logicnodes.DecisionTableNode{}.Execute(nodes.NodeContext{
		Inputs: map[string]any{"input": map[string]any{"input": 20}, "tableId": "tbl-1"},
		Env:    nodes.Env{DecisionTables: loader, TestRun: false},
		Ctx:    context.Background(),
	})
	if err != nil || liveRes.Error != "" {
		t.Fatalf("live execute failed: err=%v nodeErr=%q", err, liveRes.Error)
	}
	if loader.liveCalls != 1 || loader.draftCalls != 0 {
		t.Fatalf("live run must only call DecisionTableJDM, got live=%d draft=%d", loader.liveCalls, loader.draftCalls)
	}
	liveTrace, _ := liveRes.Outputs["trace"].(map[string]any)
	if liveTrace["source"] != "published" {
		t.Fatalf("live trace source = %#v, want published", liveTrace["source"])
	}

	// Test run (TestRun=true) calls DecisionTableJDMForTest and tags trace.source = "draft".
	testRes, err := logicnodes.DecisionTableNode{}.Execute(nodes.NodeContext{
		Inputs: map[string]any{"input": map[string]any{"input": 20}, "tableId": "tbl-1"},
		Env:    nodes.Env{DecisionTables: loader, TestRun: true},
		Ctx:    context.Background(),
	})
	if err != nil || testRes.Error != "" {
		t.Fatalf("test execute failed: err=%v nodeErr=%q", err, testRes.Error)
	}
	if loader.draftCalls != 1 {
		t.Fatalf("test run should call DecisionTableJDMForTest, got draftCalls=%d", loader.draftCalls)
	}
	testTrace, _ := testRes.Outputs["trace"].(map[string]any)
	if testTrace["source"] != "draft" {
		t.Fatalf("test trace source = %#v, want draft", testTrace["source"])
	}
	if testTrace["steps"] == nil {
		t.Fatalf("expected trace steps in decision-table output")
	}
}
