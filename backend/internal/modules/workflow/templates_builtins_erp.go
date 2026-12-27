package workflow

import (
	"slices"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// Built-in ERP automations: one complete flow per module, built only from
// steps the studio palette offers, so a team can install one, read every step
// and edit it. Each flow decides something (a condition or an approval) and
// ends in what a shop does about it: a task, an in-app notification, an
// email. Texts name the record ({{entity.name}} and the fields every event of
// that kind carries) and read as they are for any tenant; the studio's
// variable picker adds more.
//
// Recipients are the two roles every company has (approvalchain.RoleSupervisor
// and RoleCompanyAdmin) or the person who caused the event ({{user.id}}), so
// a freshly installed flow runs without anyone being set up first; the
// gallery lists these as the things to review after installing.

const (
	erpEventTriggerType  = "receive-erp-event"
	scheduleTriggerType  = "receive-scheduled-trigger"
	conditionType        = "erp-condition"
	sendNotificationType = "erp-send-notification"
	createTaskType       = "erp-create-task"
	requestApprovalType  = "workflow-request-approval"
	delayType            = "workflow-delay"
	findEntityType       = "erp-find-entity"
	sendEmailType        = "send-email"
	generateReportType   = "erp-generate-report"

	// weeklySchedule is the studio's "weekly" preset (Sunday 00:00).
	weeklySchedule = "0 0 * * 0"

	roleCompanyAdmin = "company_admin"
	roleSupervisor   = "supervisor"

	// actingUser is the person who caused the event the run is about.
	actingUser = "{{user.id}}"

	dayMs = 24 * 60 * 60 * 1000

	// errorExitPort is the output a step set to continue on failure emits
	// (orchestration/execution.ErrorPort); edges leaving it are the error path.
	errorExitPort = "onError"
)

// Canvas grid: steps flow left to right; a decision's "yes" path runs above
// the main row and its "no" path below.
const (
	colWidth  = 340.0
	rowTop    = 40.0
	rowMain   = 160.0
	rowBottom = 280.0
	rowLower  = 400.0
)

func col(i int) float64 { return 80 + colWidth*float64(i) }

// --- step constructors ---

func eventTrigger(name, event string) builtinNodeSpec {
	return builtinNodeSpec{ID: "trigger", Name: name, Type: erpEventTriggerType, X: col(0), Y: rowMain,
		Set: map[string]any{"eventName": event}}
}

func scheduleTrigger(name, expression string) builtinNodeSpec {
	return builtinNodeSpec{ID: "trigger", Name: name, Type: scheduleTriggerType, X: col(0), Y: rowMain,
		Set: map[string]any{"scheduleExpression": expression}}
}

// condition branches on a CEL expression over the record (bare field names);
// `input` may be fed by an edge from another step's output.
func condition(id, name, expression string, x, y float64) builtinNodeSpec {
	return builtinNodeSpec{ID: id, Name: name, Type: conditionType, X: x, Y: y,
		Set: map[string]any{"cel_expression": expression}}
}

// conditionOn branches on a CEL expression over the object a template yields
// (another step's outputs: {{node.step.outputs}}).
func conditionOn(id, name, expression, input string, x, y float64) builtinNodeSpec {
	spec := condition(id, name, expression, x, y)
	spec.Set["input"] = input
	return spec
}

func notifyRole(id, name, role, title, message string, x, y float64) builtinNodeSpec {
	return builtinNodeSpec{ID: id, Name: name, Type: sendNotificationType, X: x, Y: y,
		Set: map[string]any{"title": title, "message": message, "role": role}}
}

// alertRole is notifyRole with the alert type: shown as an exception, not news.
func alertRole(id, name, role, title, message string, x, y float64) builtinNodeSpec {
	spec := notifyRole(id, name, role, title, message, x, y)
	spec.Set["notificationType"] = "alert"
	return spec
}

func notifyUser(id, name, userID, title, message string, x, y float64) builtinNodeSpec {
	return builtinNodeSpec{ID: id, Name: name, Type: sendNotificationType, X: x, Y: y,
		Set: map[string]any{"title": title, "message": message, "userId": userID}}
}

func task(id, name, title, description, priority string, x, y float64) builtinNodeSpec {
	set := map[string]any{"title": title, "description": description}
	if priority != "" {
		set["priority"] = priority
	}
	return builtinNodeSpec{ID: id, Name: name, Type: createTaskType, X: x, Y: y, Set: set}
}

func approval(id, name, role, title, message string, x, y float64) builtinNodeSpec {
	return builtinNodeSpec{ID: id, Name: name, Type: requestApprovalType, X: x, Y: y,
		Set: map[string]any{"approverType": "role", "approverRole": role, "title": title, "message": message}}
}

// delay waits ms milliseconds, or the days of a setting ("[[wait]]").
func delay(id, name string, ms any, x, y float64) builtinNodeSpec {
	return builtinNodeSpec{ID: id, Name: name, Type: delayType, X: x, Y: y, Set: map[string]any{"delayMs": ms}}
}

// findOne reads one record by id. A record that is not there is not a
// failure of the flow: the step continues on its error exit, and the steps
// that need the record are skipped.
func findOne(id, name, entityType, entityID string, x, y float64) builtinNodeSpec {
	return builtinNodeSpec{ID: id, Name: name, Type: findEntityType, X: x, Y: y,
		Set:      map[string]any{"entityType": entityType, "entityId": entityID},
		Metadata: map[string]string{"onError": "errorPath"}}
}

// findWhere lists the records matching filters; `total` says how many.
func findWhere(id, name, entityType string, filters map[string]any, x, y float64) builtinNodeSpec {
	return builtinNodeSpec{ID: id, Name: name, Type: findEntityType, X: x, Y: y,
		Set: map[string]any{"entityType": entityType, "filters": filters, "limit": 1}}
}

func emailStep(id, name, to, subject, text string, x, y float64) builtinNodeSpec {
	return builtinNodeSpec{ID: id, Name: name, Type: sendEmailType, X: x, Y: y,
		Set: map[string]any{"to": to, "subject": subject, "text": text}}
}

func report(id, name, reportType string, limit int, x, y float64) builtinNodeSpec {
	return builtinNodeSpec{ID: id, Name: name, Type: generateReportType, X: x, Y: y,
		Set: map[string]any{"reportType": reportType, "limit": limit}}
}

// --- edge constructors ---

// wire sequences target after source.
func wire(source, target string) wftypes.Edge {
	return wftypes.Edge{ID: source + "-" + target, Source: source, Target: target}
}

// branch takes target only when source emitted port (true/false, approved/rejected, onError).
func branch(source, port, target string) wftypes.Edge {
	return wftypes.Edge{ID: source + ":" + port + "-" + target, Source: source, Target: target, SourceOutput: port}
}

// feed delivers source's output to target's input.
func feed(source, output, target, input string) wftypes.Edge {
	return wftypes.Edge{ID: source + ":" + output + "-" + target + ":" + input, Source: source, Target: target,
		SourceOutput: output, TargetInput: input}
}

// erpEventFlow is a flow started by an ERP event. Such workflows are stored
// with the manual trigger; the event step is what binds them.
func erpEventFlow(id, name, description, icon, module string, nodes []builtinNodeSpec, edges []wftypes.Edge) builtinTemplateSpec {
	return builtinTemplateSpec{
		ID: id, Name: name, Description: description, Icon: icon, Trigger: wftypes.TriggerManual,
		Tags: []string{"erp", module}, Nodes: nodes, Edges: edges,
	}
}

// Condition expressions shared by several flows. A record field may be
// absent or null, so optional ones are read through `input` with has().
const (
	hasEmailExpr       = `has(input.email) && input.email != null && input.email != ""`
	hasCustomerExpr    = `has(input.customer_id) && input.customer_id != null && input.customer_id != ""`
	hasGoodsReceipt    = `has(input.goods_receipt_id) && input.goods_receipt_id != null && input.goods_receipt_id != ""`
	cashOffByOverLimit = `variance != null && (variance > [[limit]] || variance < -[[limit]])`
	hasReferenceExpr   = `has(input.reference_id) && input.reference_id != null && input.reference_id != ""`
	taskStillOpenExpr  = `!(status in ["completed", "resolved", "closed"])`
)

func erpTemplateSpecs() []builtinTemplateSpec {
	return slices.Concat(
		erpBackofficeTemplateSpecs(),
		erpCommerceTemplateSpecs(),
		erpRuleDrivenTemplateSpecs(),
		erpShopTemplateSpecs(),
		erpSupplyTemplateSpecs(),
		erpOfficeTemplateSpecs(),
	)
}
