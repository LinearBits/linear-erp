package core

import (
	"bytes"
	"encoding/json"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const (
	// wsNodeDetailLimit is the largest encoded node entry an execution_update
	// carries whole. A larger entry is sent without inputs, outputs and items.
	wsNodeDetailLimit = 32 << 10
	// wsUpdateDetailBudget bounds the node detail of one execution_update.
	// Entries beyond it are sent without inputs, outputs and items, so the
	// message of a run with hundreds of nodes stays a few hundred kilobytes.
	wsUpdateDetailBudget = 256 << 10
)

// ExecutionUpdate is the "execution_update" message every studio session open
// on a workflow receives while one of its runs progresses, whatever started
// the run (studio, schedule, ERP event, webhook, retry):
//
//	{"type":"execution_update","executionId":"…","workflowId":"…","status":"executing",
//	 "nodeExecutions":[{"nodeId":"…","status":"completed",…}],"error":"…"}
//
// Status is the run's status at the time of the update. NodeExecutions is a
// delta: it lists the nodes whose state changed since the previous update of
// the same execution, in execution order, and clients merge it by nodeId. A
// node is "pending" when the run starts, "executing" while it runs, and then
// carries its record (completed, error or skipped). Error is set once the run
// has failed.
//
// A node entry marked "truncated": true was too large to send whole: its
// inputs, outputs and items are left out and are read from
// GET /executions/{id}. The last update of a run (a status other than
// executing) is sent after the run's record is stored, so reading the run on
// that message returns the complete record.
type ExecutionUpdate struct {
	ExecutionID    string                  `json:"executionId"`
	WorkflowID     string                  `json:"workflowId"`
	Status         string                  `json:"status"`
	NodeExecutions []wftypes.NodeExecution `json:"nodeExecutions"`
	Error          string                  `json:"error,omitempty"`
}

// BroadcastExecutionUpdate pushes update to every studio session open on the
// workflow in this process. It is the one way run progress reaches the
// browser: the run service calls it when a run starts, while its nodes start
// and finish, and when the run ends.
//
// It never blocks on a browser (frames are queued per session and a session
// that cannot keep up is disconnected), so it is safe to call while the
// workflow runs, and it does nothing when no session is open. Credentials are
// redacted from node inputs, outputs, items and error text exactly as they
// are in stored run history.
//
// Delivery is per process: a run executing on another replica reaches only the
// sessions connected to that replica.
func BroadcastExecutionUpdate(tenantID string, update ExecutionUpdate) {
	workflowRooms.broadcastExecutionUpdate(tenantID, update)
}

func (h *wsRoomHub) broadcastExecutionUpdate(tenantID string, update ExecutionUpdate) {
	roomKey := wsRoomKey(tenantID, update.WorkflowID)
	if tenantID == "" || update.WorkflowID == "" || !h.occupied(roomKey) {
		return
	}
	frame, err := executionUpdateFrame(update)
	if err != nil {
		logging.InfraEvent(logging.RootContext("workflow", "ws_execution_update"), slog.LevelError,
			"workflow.ws.execution_update.encode_failed",
			logging.ErrorAttr(err),
			slog.String("execution_id", update.ExecutionID),
			slog.String("workflow_id", update.WorkflowID),
		)
		return
	}
	h.broadcast(roomKey, nil, frame, false)
}

// executionUpdateFrame encodes the message with credentials redacted and the
// node detail kept within the message budget.
func executionUpdateFrame(update ExecutionUpdate) ([]byte, error) {
	entries := make([]json.RawMessage, 0, len(update.NodeExecutions))
	budget := wsUpdateDetailBudget
	for _, node := range update.NodeExecutions {
		entry, detail, err := nodeUpdateEntry(node, budget)
		if err != nil {
			return nil, err
		}
		budget -= detail
		entries = append(entries, entry)
	}
	return json.Marshal(struct {
		Type           string            `json:"type"`
		ExecutionID    string            `json:"executionId"`
		WorkflowID     string            `json:"workflowId"`
		Status         string            `json:"status"`
		NodeExecutions []json.RawMessage `json:"nodeExecutions"`
		Error          string            `json:"error,omitempty"`
	}{
		Type:           "execution_update",
		ExecutionID:    update.ExecutionID,
		WorkflowID:     update.WorkflowID,
		Status:         update.Status,
		NodeExecutions: entries,
		Error:          redact.String(update.Error),
	})
}

// withoutPay removes pay, bank and tax fields from step data sent on the live
// feed. One frame goes to every session open on the workflow, whatever each
// reader may view, so the feed carries what the least privileged of them may
// read; GET /executions/{id} answers each reader by their own permissions
// (the run's record type and the pay grants).
func withoutPay(v any) any {
	clean := entitypolicy.OutboundEventPayload("", map[string]any{"v": v})
	return clean["v"]
}

// nodeDetailFields are the parts of a node entry that can be large.
var nodeDetailFields = []string{"inputs", "outputs", "items"}

// nodeUpdateEntry encodes one node of an update with credentials redacted,
// and returns how much of the message budget its detail used. An entry with
// detail that is larger than the per-node limit, or than what is left of the
// budget, is sent without its inputs, outputs and items and says so.
func nodeUpdateEntry(node wftypes.NodeExecution, budget int) (entry json.RawMessage, detail int, err error) {
	raw, err := json.Marshal(node)
	if err != nil {
		return nil, 0, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var fields map[string]any
	if err := dec.Decode(&fields); err != nil {
		return nil, 0, err
	}
	hasDetail := false
	for _, name := range append([]string{"error"}, nodeDetailFields...) {
		if v, present := fields[name]; present {
			fields[name] = redact.Value(v)
			if name != "error" {
				fields[name] = withoutPay(fields[name])
			}
			hasDetail = hasDetail || name != "error"
		}
	}
	entry, err = json.Marshal(fields)
	switch {
	case err != nil:
		return nil, 0, err
	case !hasDetail:
		return entry, 0, nil
	case len(entry) <= min(wsNodeDetailLimit, budget):
		return entry, len(entry), nil
	}
	for _, name := range nodeDetailFields {
		delete(fields, name)
	}
	fields["truncated"] = true
	entry, err = json.Marshal(fields)
	return entry, 0, err
}
