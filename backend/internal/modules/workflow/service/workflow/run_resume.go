package workflowsvc

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Reasons a run cannot be retried from its failed step (the "reason" detail
// of the 409 answer). The remedy is always the same: retry from the start.
const (
	ResumeRefusedQueuedRun       = "queued_run"
	ResumeRefusedNoDefinition    = "no_definition"
	ResumeRefusedWorkflowChanged = "workflow_changed"
	ResumeRefusedMaskedResults   = "masked_results"
)

// retryFrom validates the start point of a retry request.
func retryFrom(from string) (string, error) {
	switch from {
	case "", wftypes.RetryFromStart:
		return wftypes.RetryFromStart, nil
	case wftypes.RetryFromFailed:
		return wftypes.RetryFromFailed, nil
	default:
		return "", apperr.Validation(fmt.Sprintf(
			"from must be %q or %q, got %q", wftypes.RetryFromStart, wftypes.RetryFromFailed, from,
		))
	}
}

// resumeRefused is the 409 answer to a retry from the failed step that cannot
// keep the steps the run completed. Running them again silently is not an
// option: sparing their side effects is the reason the caller asked.
func resumeRefused(reason, nodeID, message string) error {
	details := map[string]any{"reason": reason}
	if nodeID != "" {
		details["nodeId"] = nodeID
	}
	return apperr.Conflict(message + "; retry from the start instead").WithDetails(details)
}

// resumeOf prepares the retry of original from its failed step on the workflow
// as it is now. Every step the run completed must still be what it was: the
// step itself and everything upstream of it unchanged, and its stored result
// complete. The step that failed, and whatever came after it, may have been
// edited since; fixing it is the usual reason to retry.
func resumeOf(original *wftypes.WorkflowExecution, wf *wftypes.Workflow) (*wfexec.Resume, error) {
	if original.Definition == nil {
		return nil, resumeRefused(ResumeRefusedNoDefinition, "",
			"this run has no record of the workflow it ran, so its results cannot be reused")
	}
	then := stepLineage(original.Definition.Nodes, original.Definition.Edges)
	now := stepLineage(wf.Nodes, wf.Edges)
	resume := &wfexec.Resume{
		ExecutionID: original.ID,
		Nodes:       make(map[string]wftypes.NodeExecution, len(original.NodeExecutions)),
	}
	for _, node := range original.NodeExecutions {
		unchanged := then[node.NodeID] != "" && then[node.NodeID] == now[node.NodeID]
		if node.Status != wftypes.StatusCompleted {
			// Not reused; an unchanged skipped step only tells the run that a
			// repeated skip is nothing new.
			if unchanged {
				resume.Nodes[node.NodeID] = node
			}
			continue
		}
		if !unchanged {
			return nil, resumeRefused(ResumeRefusedWorkflowChanged, node.NodeID, fmt.Sprintf(
				"step %q, or a step it depends on, was changed or removed after this run, so its result cannot be reused", node.NodeID,
			))
		}
		if hasMaskedValue(node.Outputs) {
			return nil, resumeRefused(ResumeRefusedMaskedResults, node.NodeID, fmt.Sprintf(
				"the stored result of step %q has masked values, which the next steps would receive in place of the real ones", node.NodeID,
			))
		}
		resume.Nodes[node.NodeID] = node
	}
	return resume, nil
}

// stepLineage fingerprints every executable step of a graph together with
// everything upstream of it: what the step is configured with, the edges that
// feed it, and the lineage of the steps those edges come from. Two graphs give
// a step the same lineage exactly when a run would hand it the same inputs.
// How the canvas presents the step (position, title, notes) is not part of it.
// A graph that cannot be ordered has no lineage.
func stepLineage(nodes []wftypes.Node, edges []wftypes.Edge) map[string]string {
	steps, wires := wftypes.ExecutableGraph(nodes, edges)
	order, err := wftypes.TopoSort(steps, wires)
	if err != nil {
		return nil
	}
	byID := make(map[string]wftypes.Node, len(steps))
	for _, step := range steps {
		byID[step.ID] = step
	}
	inbound := make(map[string][]wftypes.Edge)
	for _, wire := range wires {
		inbound[wire.Target] = append(inbound[wire.Target], wire)
	}
	lineage := make(map[string]string, len(order))
	for _, id := range order {
		feeds := make([]string, 0, len(inbound[id]))
		for _, wire := range inbound[id] {
			feeds = append(feeds, strings.Join([]string{wire.TargetInput, wire.SourceOutput, lineage[wire.Source]}, "\x00"))
		}
		slices.Sort(feeds)
		lineage[id] = fingerprint(stepSettings(byID[id]), feeds)
	}
	return lineage
}

// stepSettings is what a run reads from a step.
func stepSettings(step wftypes.Node) map[string]any {
	ports := func(params []wftypes.Parameter) []map[string]any {
		out := make([]map[string]any, 0, len(params))
		for _, p := range params {
			out = append(out, map[string]any{"name": p.Name, "type": p.Type, "value": p.Value})
		}
		return out
	}
	settings := map[string]any{
		"id":           step.ID,
		"type":         step.Type,
		"inputs":       ports(step.Inputs),
		"outputs":      ports(step.Outputs),
		"credentialId": step.CredentialID,
	}
	// A graph stored without metadata and one stored with none are the same.
	if len(step.Metadata) > 0 {
		settings["metadata"] = step.Metadata
	}
	return settings
}

// fingerprint hashes values through their JSON form, in which object keys are
// ordered, so equal values always hash alike.
func fingerprint(values ...any) string {
	encoded, err := json.Marshal(values)
	if err != nil {
		// A value JSON cannot carry never came out of a stored graph; give it
		// a lineage nothing matches, so the step is not reused.
		return ""
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

// hasMaskedValue reports whether a stored value holds a mask run history put
// in place of a credential, in any form the redactor writes it.
func hasMaskedValue(v any) bool {
	switch x := v.(type) {
	case string:
		return redact.Masked(x)
	case map[string]any:
		for _, item := range x {
			if hasMaskedValue(item) {
				return true
			}
		}
	case []any:
		for _, item := range x {
			if hasMaskedValue(item) {
				return true
			}
		}
	}
	return false
}
