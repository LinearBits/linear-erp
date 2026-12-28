package logic

import (
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
)

// Settings of the wait step. Each is read from the node's input of that name
// and, when the input is not set, from the node metadata, which is where logic
// graphs keep their configuration.
const (
	waitSignalNameSetting = "signalName"
	waitSkipWhenSetting   = "skipWhen"
	waitTimeoutSetting    = "waitTimeoutMs"
)

// LogicWaitSignalNode pauses a process run until a named signal resumes it
// (a human-in-the-loop step). Whether it pauses is decided by the node's own
// configuration: it always waits, unless its skipWhen expression is true for
// the context it receives.
type LogicWaitSignalNode struct{}

var logicWaitSignalType = nodes.NodeType{
	ID:          "logic-wait-signal",
	Name:        "Wait for Signal",
	Type:        "logic-wait-signal",
	Category:    nodes.CategoryLogic,
	Description: "Pauses a process run until the named signal is received. Set skipWhen to let some contexts pass straight through.",
	Icon:        "pause-circle",
	Tags:        []string{"Logic", "Process", "HITL"},
	Inputs: []nodes.Parameter{
		{Name: "context", Type: "json", Description: "Process context payload", Required: true},
		{Name: waitSignalNameSetting, Type: "string", Description: "Name of the signal that resumes the run (for example approval.decision)", Hidden: true},
		{Name: waitSkipWhenSetting, Type: "string", Description: "CEL expression over the context (for example auto_approve == true). When it is true the step does not wait and passes the context through. Empty means always wait.", Hidden: true},
		{Name: waitTimeoutSetting, Type: "number", Description: "How long the run may wait for the signal, in milliseconds. A run that is still waiting when the time is up fails. Empty means no limit.", Hidden: true},
	},
	Outputs: []nodes.Parameter{
		{Name: "context", Type: "json", Description: "Context after signal or passthrough"},
		{Name: "result", Type: "json", Description: "Final result for logic-output wiring"},
	},
}

func (LogicWaitSignalNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	waitContext := nodes.CoerceMap(nc.Inputs["context"])
	if waitContext == nil {
		return nodes.NodeResult{Error: "context input is required"}, nil
	}

	if skipWhen := waitSetting(nc, waitSkipWhenSetting); skipWhen != "" {
		verdict, err := plogic.EvalRecord(nodes.ExecutionContext(nc.Ctx, logicWaitSignalType.ID), skipWhen, waitContext)
		if err != nil {
			//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
			return nodes.NodeResult{Error: "skipWhen: " + err.Error()}, nil
		}
		skip, isBool := verdict.(bool)
		if !isBool {
			return nodes.NodeResult{Error: fmt.Sprintf("skipWhen must evaluate to true or false, got %s", nodes.TypeName(verdict))}, nil
		}
		if skip {
			return nodes.NodeResult{Outputs: map[string]any{nodes.ProcessPauseContextOutput: waitContext, "result": waitContext}}, nil
		}
	}

	signalName := waitSetting(nc, waitSignalNameSetting)
	if signalName == "" {
		return nodes.NodeResult{Error: "signalName is required: name the signal that resumes this step"}, nil
	}
	outputs := map[string]any{
		nodes.ProcessPauseOutput:        true,
		nodes.ProcessPauseSignalOutput:  signalName,
		nodes.ProcessPauseContextOutput: waitContext,
	}
	if raw := waitSetting(nc, waitTimeoutSetting); raw != "" {
		timeoutMs, ok := nodes.ToNumber(raw)
		if !ok || !nodes.ValidProcessWaitMs(timeoutMs) {
			return nodes.NodeResult{Error: fmt.Sprintf(
				"%s must be a number of milliseconds from 1 to %d (%d days)",
				waitTimeoutSetting, nodes.MaxProcessWait.Milliseconds(), int(nodes.MaxProcessWait.Hours()/24),
			)}, nil
		}
		outputs[nodes.ProcessPauseTimeoutOutput] = timeoutMs
	}
	return nodes.NodeResult{Outputs: outputs}, nil
}

// waitSetting reads one setting of the wait step, trimmed.
func waitSetting(nc nodes.NodeContext, name string) string {
	if text, ok := nodes.ToString(nc.Inputs[name]); ok && strings.TrimSpace(text) != "" {
		return strings.TrimSpace(text)
	}
	return strings.TrimSpace(nc.Metadata[name])
}

func init() {
	nodes.Register[LogicWaitSignalNode](logicWaitSignalType)
}
