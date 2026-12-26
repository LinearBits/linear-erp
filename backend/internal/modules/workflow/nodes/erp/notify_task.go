package erp

import (
	"context"
	"errors"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// --- erp-send-notification ---

type SendNotificationNode struct{}

var sendNotificationType = nodes.NodeType{
	ID: "erp-send-notification", Name: "Send Notification", Type: "erp-send-notification",
	Category: nodes.CategoryERP, SideEffects: true,
	Description: "Create an in-app notification for a user, or for everyone holding a role.", Icon: "bell",
	Tags: []string{"ERP", "Notification"},
	Inputs: []nodes.Parameter{
		{Name: "title", Type: "string", Description: "Notification title", Required: true},
		{Name: "message", Type: "string", Description: "Notification text", Required: true},
		{Name: "userId", Type: "string", Description: "User to notify; defaults to the user the run acts for (whoever started it, or the workflow owner)"},
		{Name: "role", Type: "string", Description: "Notify every active user of the company holding this role (e.g. manager) instead of one user"},
		{Name: "notificationType", Type: "string", Description: "Notification type enum value (e.g. workflow, system, alert); defaults to \"workflow\""},
		{Name: "actionUrl", Type: "string", Description: "Where opening the notification goes: a path inside the app, e.g. /purchasing/rfqs. Empty opens the record the run is about"},
	},
	Outputs: []nodes.Parameter{
		{Name: "record", Type: "json", Description: "Created notification record (the first one for a role)"},
		{Name: "recipients", Type: "number", Description: "How many users were notified"},
	},
}

// roleUsersPage is how many role assignments one list call reads; a role with
// more holders is read page by page, so nobody holding it is left out.
const roleUsersPage = 200

// roleUsers returns the distinct users holding role in the company: by role
// type, by base role (a custom role built on it), or by role id (a custom
// role picked by name). A tenant-wide grant (no company) counts; another
// company's does not. The company is part of the query, so other companies'
// assignments are never read.
func roleUsers(nc nodes.NodeContext, crud nodes.EntityCRUD, role string) ([]string, error) {
	company := tenant.FromContext(nc.Ctx).CompanyID
	// Without a company in scope every assignment counts.
	scopes := []map[string]any{{}}
	if company != "" {
		scopes = []map[string]any{{"company_id": company}, {"company_id": nil}}
	}
	seen := map[string]bool{}
	var users []string
	for _, field := range []string{"role_type", "base_role_type", "role_id"} {
		for _, scope := range scopes {
			filters := map[string]any{field: role, "is_active": true}
			maps.Copy(filters, scope)
			for offset := 0; ; {
				rows, total, err := crud.List(nc.Ctx, "UserRole", filters, roleUsersPage, offset)
				if err != nil {
					return nil, err
				}
				for _, row := range rows {
					id := nodes.CoerceString(row["member_id"])
					if id == "" {
						id = nodes.CoerceString(row["auth_user_id"])
					}
					if id == "" {
						id = nodes.CoerceString(row["user_id"])
					}
					if id != "" && !seen[id] {
						seen[id] = true
						users = append(users, id)
					}
				}
				offset += len(rows)
				if len(rows) == 0 || offset >= total {
					break
				}
			}
		}
	}
	return users, nil
}

func (SendNotificationNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	crud, err := envCRUD(nc)
	if err != nil {
		return nodes.NodeResult{Error: nodes.ErrorText(err)}, nil
	}
	title := nodes.CoerceString(nc.Inputs["title"])
	message := nodes.CoerceString(nc.Inputs["message"])
	if title == "" || message == "" {
		return nodes.NodeResult{Error: "title and message are required"}, nil
	}
	notificationType := nodes.CoerceString(nc.Inputs["notificationType"])
	if notificationType == "" {
		notificationType = "workflow"
	}
	// A user's notifications are the rows addressed to that user: one without
	// a recipient would be stored and never shown to anyone.
	var recipients []string
	userID := nodes.CoerceString(nc.Inputs["userId"])
	role := strings.TrimSpace(nodes.CoerceString(nc.Inputs["role"]))
	switch {
	case userID != "":
		recipients = []string{userID}
	case role != "":
		if recipients, err = roleUsers(nc, crud, role); err != nil {
			return nodes.NodeResult{Error: nodes.ErrorText(err)}, nil
		}
		if len(recipients) == 0 {
			return nodes.NodeResult{Error: "nobody in this company holds the role " + role + ", so there is nobody to notify: give someone the role, or choose another role or a person in this step"}, nil
		}
	default:
		// A low-stock alert goes to the company's chosen roles, when any.
		if recipients, err = lowStockAlertRecipients(nc, crud); err != nil {
			return nodes.NodeResult{Error: nodes.ErrorText(err)}, nil
		}
		if len(recipients) > 0 {
			break
		}
		if userID = runUser(nc.Ctx); userID == "" {
			return nodes.NodeResult{Error: "userId or role is required: this run acts for no user, so there is nobody to notify by default"}, nil
		}
		recipients = []string{userID}
	}
	actionURL, err := notificationActionURL(nc.Inputs["actionUrl"])
	if err != nil {
		return nodes.NodeResult{Error: nodes.ErrorText(err)}, nil
	}
	about := runRecord(nc, crud)
	var first map[string]any
	for _, recipient := range recipients {
		row := map[string]any{"title": title, "message": message, "type": notificationType, "auth_user_id": recipient}
		for k, v := range about {
			row[k] = v
		}
		if actionURL != "" {
			row["action_url"] = actionURL
		}
		record, err := crud.Create(nc.Ctx, "Notification", row)
		if err != nil {
			// A retry would notify again everyone notified before this one.
			return nodes.NodeResult{Error: nodes.ErrorText(err), NotDelivered: first == nil}, nil
		}
		if first == nil {
			first = record
		}
	}
	out := recordOutput(first)
	out.Outputs["recipients"] = float64(len(recipients))
	return out, nil
}

// notificationActionURL is the page a notification opens, as the actionUrl
// input gives it: a path inside the app ("/purchasing/rfqs?id=…"). Nothing
// else is accepted: the inbox follows it as an app route, and an outside or
// scheme-relative URL would send the reader off the ERP.
func notificationActionURL(input any) (string, error) {
	link := strings.TrimSpace(nodes.CoerceString(input))
	if link == "" {
		return "", nil
	}
	if !strings.HasPrefix(link, "/") || strings.HasPrefix(link, "//") {
		return "", errors.New("actionUrl must be a page inside the app, starting with / (for example /purchasing/rfqs)")
	}
	return link, nil
}

// runRecord is the record a run is about, as the notification's entity
// fields: the inbox files it under the record's module, shows which record it
// concerns and, without an actionUrl, opens the record's page. An
// event-started run is about the event's record; a run started from a record
// ("Run for this record") carries it in its parameters. Any other run is
// about no record.
func runRecord(nc nodes.NodeContext, crud nodes.EntityCRUD) map[string]any {
	env, ok := nc.Env.(nodes.Env)
	if !ok {
		return nil
	}
	if t := env.ERPTrigger; t != nil && t.EntityID != "" {
		entityType := nodes.CoerceString(t.Payload["entity_type"])
		if entityType == "" {
			entityType = t.EntityType
		}
		if entityType == "" {
			return nil
		}
		about := map[string]any{"entity_type": entityType, "entity_id": t.EntityID}
		if name := recordName(t.Payload); name != "" {
			about["entity_name"] = name
		}
		return about
	}
	entityType := strings.TrimSpace(nodes.CoerceString(env.Parameters["entityType"]))
	entityID := strings.TrimSpace(nodes.CoerceString(env.Parameters["entityId"]))
	if entityType == "" || entityID == "" {
		return nil
	}
	about := map[string]any{"entity_type": entityType, "entity_id": entityID}
	// The parameters carry ids only; the record itself knows its name. A
	// record the run may not read (or no CRUD record at all) stays unnamed.
	if record, err := crud.Get(nc.Ctx, entityType, entityID); err == nil {
		if name := recordName(record); name != "" {
			about["entity_name"] = name
		}
	}
	return about
}

// recordName is the display name of a record as its fields give it (a name,
// a title, a number), or "".
// RecordName is how a record names itself (wftypes.RecordNameKeys), or "".
func RecordName(record map[string]any) string { return recordName(record) }

func recordName(record map[string]any) string {
	for _, key := range wftypes.RecordNameKeys {
		if name := strings.TrimSpace(nodes.CoerceString(record[key])); name != "" {
			return name
		}
	}
	return ""
}

// runUser is the user a run acts for, as the ERP adapter decides it: whoever
// started the run, or the workflow owner when the ERP started it. A run under
// the automation role (public webhook, inbound email, bot) has none.
func runUser(ctx context.Context) string {
	if scope := tenant.FromContext(ctx); scope.Role != "" {
		return scope.UserID
	}
	return nodes.ActingUser(ctx)
}

// --- erp-create-task ---

type CreateTaskNode struct{}

var createTaskType = nodes.NodeType{
	ID: "erp-create-task", Name: "Create Task", Type: "erp-create-task",
	Category: nodes.CategoryERP, SideEffects: true,
	Description: "Create a collaboration task.", Icon: "check-square",
	Tags: []string{"ERP", "Task"},
	Inputs: []nodes.Parameter{
		{Name: "title", Type: "string", Description: "Task title", Required: true},
		{Name: "description", Type: "string", Description: "Task details"},
		{Name: "assignedTo", Type: "string", Description: "User ID of the assignee"},
		{Name: "priority", Type: "string", Description: "Task priority: low, medium, high or urgent"},
	},
	Outputs: []nodes.Parameter{
		{Name: "record", Type: "json", Description: "Created task record"},
	},
}

func (CreateTaskNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	crud, err := envCRUD(nc)
	if err != nil {
		return notWritten(err), nil
	}
	title := nodes.CoerceString(nc.Inputs["title"])
	if title == "" {
		return notWritten(errors.New("title is required")), nil
	}
	// todo is the first column of the task board; open is a help desk status
	// the board has no column for.
	data := map[string]any{"title": title, "status": "todo"}
	if v := nodes.CoerceString(nc.Inputs["description"]); v != "" {
		data["description"] = v
	}
	if v := nodes.CoerceString(nc.Inputs["assignedTo"]); v != "" {
		data["assigned_to"] = v
	}
	if v := nodes.CoerceString(nc.Inputs["priority"]); v != "" {
		data["priority"] = v
	}
	record, err := crud.Create(nc.Ctx, "Task", data)
	if err != nil {
		return notWritten(err), nil
	}
	return recordOutput(record), nil
}
