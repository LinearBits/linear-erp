package types

// Severities of a GraphIssue. An error makes the graph unsaveable; a warning
// marks something that is normal in a draft but will fail or surprise at run
// time (a missing required input, a broken template, a step with no trigger).
const (
	IssueSeverityError   = "error"
	IssueSeverityWarning = "warning"
)

// Codes of the issues save validation reports. They are stable: the canvas
// keys its messages and badges on them.
const (
	IssueNodeLimitExceeded    = "node_limit_exceeded"
	IssueUnknownNodeType      = "unknown_node_type"
	IssueEdgeSourceMissing    = "edge_source_missing"
	IssueEdgeTargetMissing    = "edge_target_missing"
	IssueUnknownSourcePort    = "unknown_source_port"
	IssueIncompatiblePorts    = "incompatible_ports"
	IssueCycle                = "cycle"
	IssueDelayTooLong         = "delay_too_long"
	IssueInvalidNodeSetting   = "invalid_node_setting"
	IssueMissingRequiredInput = "missing_required_input"
	IssueInvalidExpression    = "invalid_expression"
	IssueFanInConflict        = "fan_in_conflict"
	IssueMissingTrigger       = "missing_trigger"
	IssueNodeNotConnected     = "node_not_connected"
	// IssueUnknownTriggerEvent: a receive-erp-event trigger names an event the
	// ERP never publishes, so the workflow would never start.
	IssueUnknownTriggerEvent = "unknown_trigger_event"
	// IssueUnknownRecordType: a trigger's record-type filter names a type the
	// ERP does not have, so no event could ever pass it.
	IssueUnknownRecordType = "unknown_record_type"
	// IssueDuplicateNodeID: two nodes share an id, so edges, run results and
	// ordering cannot tell them apart.
	IssueDuplicateNodeID = "duplicate_node_id"
	// IssueRoleWithoutMembers: a step addresses a role nobody in the company
	// holds, so it would fail the first time it runs. A warning: the role may
	// be given to someone before the workflow is switched on.
	IssueRoleWithoutMembers = "role_without_members"
	// IssueTriggerOwnerCannotView: the workflow starts on an event about a
	// record type its owner may not view. Runs act as the owner, so the
	// event is never handed to it: each one leaves a skipped run.
	IssueTriggerOwnerCannotView = "trigger_owner_cannot_view"
	// IssueInvalidDecisionTableRef: a decision-table step names a resolved
	// engine reference (draft:/rev:/tpl:), a template placeholder
	// (platform-default/tenant-default), or wires tableId from an edge.
	IssueInvalidDecisionTableRef = "invalid_decision_table_ref"
	// IssueDecisionTableUnpublished: a decision-table or custom business-rule
	// step points to a table that has not been published yet. Test runs preview
	// the draft, while live runs require publishing in Logic Studio first.
	IssueDecisionTableUnpublished = "decision_table_unpublished"
	// IssueInvalidBusinessRule: a business-rule step names an unknown key or a
	// multi-step process rule (such as approval.route) that cannot be decided
	// in a single step.
	IssueInvalidBusinessRule = "invalid_business_rule"
)

// GraphIssue is one finding of save validation. NodeID, EdgeID and Field say
// where it is (Field is an input name or a metadata key); Code and Params let
// a client render its own localized message; Message is the English text.
type GraphIssue struct {
	NodeID   string         `json:"nodeId,omitempty"`
	EdgeID   string         `json:"edgeId,omitempty"`
	Field    string         `json:"field,omitempty"`
	Code     string         `json:"code"`
	Severity string         `json:"severity"`
	Message  string         `json:"message"`
	Params   map[string]any `json:"params,omitempty"`
}

// EdgeKey identifies an edge in a GraphIssue: its own id, or for an edge saved
// without one the same "source:port->target:port" key the canvas derives.
func EdgeKey(edge Edge) string {
	if edge.ID != "" {
		return edge.ID
	}
	sourcePort, targetPort := edge.SourceOutput, edge.TargetInput
	if sourcePort == "" {
		sourcePort = "out"
	}
	if targetPort == "" {
		targetPort = "in"
	}
	return edge.Source + ":" + sourcePort + "->" + edge.Target + ":" + targetPort
}
