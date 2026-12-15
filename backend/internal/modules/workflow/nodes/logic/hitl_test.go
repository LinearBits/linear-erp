package logic

import (
	"reflect"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

func runWait(t *testing.T, nc nodes.NodeContext) nodes.NodeResult {
	t.Helper()
	res, err := LogicWaitSignalNode{}.Execute(nc)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	return res
}

func paused(res nodes.NodeResult) bool {
	pause, _ := res.Outputs[nodes.ProcessPauseOutput].(bool)
	return pause
}

// The step waits because it is a wait step, not because the context happens
// to carry a POS inventory field: any context pauses a step that has a signal
// name and no skip rule.
func TestLogicWaitSignalPausesForAnyContext(t *testing.T) {
	contexts := []map[string]any{
		{},
		{"amount": float64(900)},
		{"require_recount": false},
		{"auto_approve": true},
	}
	for _, contextValue := range contexts {
		res := runWait(t, nodes.NodeContext{
			Inputs:   map[string]any{"context": contextValue},
			Metadata: map[string]string{"signalName": " approval.decision "},
		})
		if res.Error != "" || !paused(res) {
			t.Fatalf("context %v: error=%q outputs=%#v, want a pause", contextValue, res.Error, res.Outputs)
		}
		if res.Outputs[nodes.ProcessPauseSignalOutput] != "approval.decision" {
			t.Fatalf("signal name = %q", res.Outputs[nodes.ProcessPauseSignalOutput])
		}
		if !reflect.DeepEqual(res.Outputs["context"], contextValue) {
			t.Fatalf("pause context = %#v", res.Outputs["context"])
		}
		if _, emitted := res.Outputs["result"]; emitted {
			t.Fatalf("a paused step must not emit a result: %#v", res.Outputs)
		}
		if _, emitted := res.Outputs[nodes.ProcessPauseTimeoutOutput]; emitted {
			t.Fatalf("no timeout was configured: %#v", res.Outputs)
		}
	}
}

func TestLogicWaitSignalSkipWhen(t *testing.T) {
	tests := []struct {
		name      string
		skipWhen  string
		context   map[string]any
		wantPause bool
	}{
		{"approval: auto-approved passes through", "auto_approve == true", map[string]any{"auto_approve": true}, false},
		{"approval: needs an approver", "auto_approve == true", map[string]any{"auto_approve": false, "primary_approver_role": "manager"}, true},
		{"approval: field missing waits", "auto_approve == true", map[string]any{"amount": float64(5)}, true},
		{"session close: recount required", "require_recount != true", map[string]any{"require_recount": true}, true},
		{"session close: no recount", "require_recount != true", map[string]any{"require_recount": false}, false},
		{"session close: field missing passes through", "require_recount != true", map[string]any{"variance_action": "accept"}, false},
		{"expression over several fields", "amount < 1000 && tier == 'gold'", map[string]any{"amount": float64(500), "tier": "gold"}, false},
		{"expression through input.", "input.amount >= 1000", map[string]any{"amount": float64(500)}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := runWait(t, nodes.NodeContext{
				Inputs:   map[string]any{"context": tt.context},
				Metadata: map[string]string{"signalName": "decision", "skipWhen": tt.skipWhen},
			})
			if res.Error != "" {
				t.Fatalf("node error: %s", res.Error)
			}
			if paused(res) != tt.wantPause {
				t.Fatalf("paused = %v, want %v (outputs %#v)", paused(res), tt.wantPause, res.Outputs)
			}
			if !tt.wantPause {
				if !reflect.DeepEqual(res.Outputs["context"], tt.context) || !reflect.DeepEqual(res.Outputs["result"], tt.context) {
					t.Fatalf("passthrough outputs = %#v", res.Outputs)
				}
			}
		})
	}
}

func TestLogicWaitSignalSettingsComeFromInputsOrMetadata(t *testing.T) {
	res := runWait(t, nodes.NodeContext{
		Inputs: map[string]any{
			"context":       map[string]any{"amount": float64(1)},
			"signalName":    "from.input",
			"waitTimeoutMs": float64(60000),
		},
		Metadata: map[string]string{"signalName": "from.metadata", "waitTimeoutMs": "5"},
	})
	if res.Error != "" || res.Outputs[nodes.ProcessPauseSignalOutput] != "from.input" || res.Outputs[nodes.ProcessPauseTimeoutOutput] != float64(60000) {
		t.Fatalf("inputs must win over metadata: error=%q outputs=%#v", res.Error, res.Outputs)
	}

	res = runWait(t, nodes.NodeContext{
		Inputs:   map[string]any{"context": `{"amount": 1}`},
		Metadata: map[string]string{"signalName": "from.metadata", "waitTimeoutMs": "86400000"},
	})
	if res.Error != "" || res.Outputs[nodes.ProcessPauseSignalOutput] != "from.metadata" || res.Outputs[nodes.ProcessPauseTimeoutOutput] != float64(86400000) {
		t.Fatalf("metadata settings: error=%q outputs=%#v", res.Error, res.Outputs)
	}
}

func TestLogicWaitSignalRejectsBadConfiguration(t *testing.T) {
	context := map[string]any{"amount": float64(1)}
	tests := []struct {
		name     string
		inputs   map[string]any
		metadata map[string]string
		want     string
	}{
		{"no context", map[string]any{}, map[string]string{"signalName": "s"}, "context input is required"},
		{"context is not an object", map[string]any{"context": "plain text"}, map[string]string{"signalName": "s"}, "context input is required"},
		{"no signal name", map[string]any{"context": context}, nil, "signalName is required"},
		{"blank signal name", map[string]any{"context": context}, map[string]string{"signalName": "  "}, "signalName is required"},
		{"skipWhen does not compile", map[string]any{"context": context}, map[string]string{"signalName": "s", "skipWhen": "amount >"}, "skipWhen:"},
		{"skipWhen is not a boolean", map[string]any{"context": context}, map[string]string{"signalName": "s", "skipWhen": "amount + 1"}, "skipWhen must evaluate to true or false"},
		{"timeout is not a number", map[string]any{"context": context}, map[string]string{"signalName": "s", "waitTimeoutMs": "soon"}, "waitTimeoutMs must be a number of milliseconds"},
		{"timeout is not positive", map[string]any{"context": context, "waitTimeoutMs": float64(0)}, map[string]string{"signalName": "s"}, "waitTimeoutMs must be a number of milliseconds"},
		// Below a millisecond the limit would round to "no limit" and the run would wait for ever.
		{"timeout is shorter than a millisecond", map[string]any{"context": context}, map[string]string{"signalName": "s", "waitTimeoutMs": "0.0000001"}, "from 1 to 31536000000 (365 days)"},
		{"timeout is longer than a run may wait", map[string]any{"context": context, "waitTimeoutMs": float64(nodes.MaxProcessWait.Milliseconds() + 1)}, map[string]string{"signalName": "s"}, "from 1 to 31536000000 (365 days)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := runWait(t, nodes.NodeContext{Inputs: tt.inputs, Metadata: tt.metadata})
			if !strings.Contains(res.Error, tt.want) {
				t.Fatalf("error = %q, want containing %q (outputs %#v)", res.Error, tt.want, res.Outputs)
			}
		})
	}
}

func TestMetadataValue(t *testing.T) {
	if got := metadataValue(nodes.NodeContext{Metadata: map[string]string{"k": "v"}}, "k"); got != "v" {
		t.Fatalf("metadataValue = %q", got)
	}
	if got := metadataValue(nodes.NodeContext{}, "k"); got != "" {
		t.Fatalf("metadataValue missing = %q", got)
	}
}
