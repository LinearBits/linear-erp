package service

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/inventorysettings"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// What the business has to act on reaches the people who can act on it: a
// ticket or case past its target (its assignee, or everyone who may work
// tickets when nobody has it), an unpaid invoice or bill past its due day
// (whoever may edit invoices), a task past its time (its assignee), a product
// that ran low (whoever keeps stock) and a decision on somebody's leave.
// Recipients come from the roles people hold in that company at that moment,
// and only for a record their own roles show them. A company whose own
// workflow always sends a notification on the same event is not told twice.
// The employee is told about their leave all the same: it concerns them alone,
// and the company's workflow may be telling somebody else.

// RegisterBusinessNotifications subscribes those notices.
func RegisterBusinessNotifications(bus *events.Bus, deps pluginkit.ServiceDeps) {
	if bus == nil || deps.DB == nil {
		return
	}
	now := time.Now
	if deps.Clock != nil {
		now = func() time.Time { return deps.Clock.Now(context.Background()) }
	}
	n := &businessNotifier{
		deps:      deps,
		authz:     pluginkit.AuthorizationFromRegistry(deps.Registry),
		writer:    noticeWriter{deps: deps, notes: newNotificationService(deps), now: now},
		now:       now,
		workflows: newWorkflowNotices(deps.CRUD, now),
	}
	bus.Subscribe(events.TicketSLABreached, "system.notify_late_ticket", n.unlessWorkflow(n.onLate))
	bus.Subscribe(events.SupportCaseSLABreached, "system.notify_late_case", n.unlessWorkflow(n.onLate))
	bus.Subscribe(events.InvoiceOverdue, "system.notify_overdue_invoice", n.unlessWorkflow(n.onInvoiceOverdue))
	bus.Subscribe(events.TaskOverdue, "system.notify_overdue_task", n.unlessWorkflow(n.onTaskOverdue))
	bus.Subscribe(events.StockLow, "system.notify_low_stock", n.unlessWorkflow(n.onStockLow))
	bus.Subscribe(events.LeaveApproved, "system.notify_leave_approved", n.onLeaveDecided)
	bus.Subscribe(events.LeaveRejected, "system.notify_leave_rejected", n.onLeaveDecided)
	bus.Subscribe(events.LeaveCancelled, "system.notify_leave_cancelled", n.onLeaveDecided)
}

type businessNotifier struct {
	deps      pluginkit.ServiceDeps
	authz     plugincaps.AuthorizationPort
	writer    noticeWriter
	now       func() time.Time
	workflows *workflowNotices
}

func (n *businessNotifier) unlessWorkflow(handle func(context.Context, events.Event) error) func(context.Context, events.Event) error {
	return func(ctx context.Context, e events.Event) error {
		if e.TenantID == "" || e.CompanyID == "" || e.EntityID == "" {
			return nil
		}
		ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: e.TenantID, CompanyID: e.CompanyID})
		if n.workflows.tells(ctx, e) {
			return nil
		}
		return handle(ctx, e)
	}
}

func (n *businessNotifier) tell(ctx context.Context, nt notice, loc *time.Location, recipients []string) error {
	return n.writer.tell(ctx, nt, companyday.Date(n.now(), loc), recipients)
}

// holders are the users whose roles let them do action on resource, limited to
// those whose roles show them row (nil: a figure about the whole company, which
// a person held to some branches does not see).
func (n *businessNotifier) holders(ctx context.Context, resource, action, entity string, row map[string]any) ([]plugincaps.PermissionHolder, error) {
	scope := tenant.FromContext(ctx)
	holders, err := plugincaps.PermissionHolders(ctx, n.authz, plugincaps.AuthorizeRequest{
		TenantID: scope.TenantID, CompanyID: scope.CompanyID, Resource: resource, Action: action,
	})
	if err != nil {
		return nil, fmt.Errorf("list who may %s %s: %w", action, resource, err)
	}
	return slices.DeleteFunc(holders, func(h plugincaps.PermissionHolder) bool {
		if row == nil {
			return plugincaps.SeesPartOfCompany(h.Ctx, n.authz, resource)
		}
		return !n.authz.PassesDataScope(h.Ctx, entity, row)
	}), nil
}

// stored is the record an event is about, nil when it is gone.
func (n *businessNotifier) stored(ctx context.Context, entity, id string) (map[string]any, error) {
	row, err := n.deps.CRUD.Get(ctx, entity, id)
	if apperr.IsNotFound(err) {
		return nil, nil
	}
	return row, err
}

func (n *businessNotifier) location(ctx context.Context) *time.Location {
	return companyday.Location(ctx, n.deps.CRUD, tenant.FromContext(ctx).CompanyID)
}

func (n *businessNotifier) onLate(ctx context.Context, e events.Event) error {
	entity, resource, number, link := "Ticket", "ticket", "ticket_number", "/support/ticket?id="
	if e.Type == events.SupportCaseSLABreached {
		entity, resource, number, link = "SupportCase", "supportcase", "case_number", "/support/cases?record="
	}
	row, err := n.stored(ctx, entity, e.EntityID)
	if err != nil || row == nil {
		return err
	}
	status := strings.ToLower(conv.AsString(row["status"]))
	reply := conv.AsString(e.Payload["clock"]) == "first_reply"
	// Answered or closed between the scan and now.
	if (status != "open" && status != "pending") || (reply && !conv.ToTime(row["first_response_at"]).IsZero()) {
		return nil
	}
	holders, err := n.holders(ctx, resource, plugincaps.ActionEdit, entity, row)
	if err != nil {
		return err
	}
	assignee, role := strings.TrimSpace(conv.AsString(row["assigned_to_id"])), []string{conv.AsString(e.Payload["escalation_role"])}
	var recipients []string
	for _, h := range holders {
		if h.UserID == assignee || holdsRole(h, role) {
			recipients = append(recipients, h.UserID)
		}
	}
	// Nobody has it: it goes to everybody who works on such requests, or to the
	// role the company's own rule names when somebody of that role can act on it.
	if own := byOwnSupportRule(row); !slices.Contains(recipients, assignee) && (len(recipients) == 0 || !own) {
		recipients = userIDs(holders)
		if own {
			readers, err := n.holders(ctx, resource, plugincaps.ActionView, entity, row)
			if err != nil {
				return err
			}
			for _, h := range readers {
				if holdsRole(h, role) {
					recipients = append(recipients, h.UserID)
				}
			}
		}
	}
	loc := n.location(ctx)
	label := strings.TrimSpace(conv.AsString(row[number]))
	subject := strings.TrimSpace(conv.AsString(row["subject"]))
	title, message := label+" was not resolved in time", "It was due "
	if reply {
		title, message = label+" is still waiting for a reply", "A first reply was due "
	}
	if due := conv.ToTime(e.Payload["due_at"]); !due.IsZero() {
		message += due.In(loc).Format("2 Jan 2006, 15:04") + "."
	} else {
		message = ""
	}
	return n.tell(ctx, notice{
		kind: noticeLate, line: "late:" + resource, key: e.DedupKey, label: label,
		title: title, message: strings.TrimSpace(subject + ". " + message),
		link: link + url.QueryEscape(e.EntityID), entityType: entity, entityID: e.EntityID,
		titleMany: func(count int) string { return strconv.Itoa(count) + " " + plural(entity) + " are late" },
		linkMany:  "/support/queue", priority: "high",
	}, loc, recipients)
}

// byOwnSupportRule reports whether the company's own support rule set the times
// and the role of a request; the example every company starts with names a role
// too.
func byOwnSupportRule(row map[string]any) bool {
	payload, err := conv.JSONObject(row["raw_payload"])
	if err != nil {
		return false
	}
	answer, _ := payload["sla_policy"].(map[string]any)
	return conv.ToBool(answer["own_rule"])
}

func plural(entity string) string {
	if entity == "SupportCase" {
		return "cases"
	}
	return "tickets"
}

// holdsRole reports whether one of the holder's roles is named by roles: a role
// name ("Store manager" is store_manager), the id of a custom role, or the
// built-in role a custom role is based on.
func holdsRole(h plugincaps.PermissionHolder, roles []string) bool {
	spelled := func(name string) string {
		return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), " ", "_")
	}
	for _, g := range tenant.FromContext(h.Ctx).Grants() {
		for _, role := range roles {
			if name := spelled(role); name != "" && (name == spelled(g.Role) || name == spelled(g.BaseRoleType) || role == g.RoleID) {
				return true
			}
		}
	}
	return false
}

func userIDs(holders []plugincaps.PermissionHolder) []string {
	ids := make([]string, len(holders))
	for i, h := range holders {
		ids[i] = h.UserID
	}
	return ids
}

func (n *businessNotifier) onInvoiceOverdue(ctx context.Context, e events.Event) error {
	row, err := n.stored(ctx, "Invoice", e.EntityID)
	if err != nil || row == nil {
		return err
	}
	loc := n.location(ctx)
	due := conv.ToTime(row["due_at"])
	dueDay := companyday.OfDocument(due, loc)
	owed := conv.ToFloat64(row["balance_due"])
	// Paid, voided or given a later date between the scan and now.
	if !slices.Contains([]string{"sent", "partially_paid", "overdue"}, strings.ToLower(conv.AsString(row["status"]))) ||
		due.IsZero() || !dueDay.Before(companyday.Date(n.now(), loc)) || owed <= 0 {
		return nil
	}
	holders, err := n.holders(ctx, "invoice", plugincaps.ActionEdit, "Invoice", row)
	if err != nil {
		return err
	}
	number := strings.TrimSpace(conv.AsString(row["invoice_number"]))
	amount := approvalAmountLabel("Invoice", owed, conv.AsString(row["currency"]))
	day := dueDay.Format("2 Jan 2006")
	nt := notice{
		kind: noticeOverdue, line: "overdue:sales", key: "overdue|" + e.EntityID + "|" + due.UTC().Format(time.DateOnly),
		label: number, entityType: "Invoice", entityID: e.EntityID, priority: "normal",
		title: "Invoice " + number + " is overdue", message: amount + " was due " + day + ".",
		link:      "/sales/invoice?id=" + url.QueryEscape(e.EntityID),
		titleMany: func(count int) string { return strconv.Itoa(count) + " invoices are overdue" },
		linkMany:  "/finance/receivables",
	}
	if name := strings.TrimSpace(conv.AsString(row["customer_name"])); name != "" {
		nt.label += " (" + name + ")"
		nt.message = name + " owes " + amount + ". It was due " + day + "."
	}
	if strings.HasPrefix(strings.ToLower(conv.AsString(row["invoice_type"])), "purchase") {
		nt.line, nt.label = "overdue:purchase", number
		nt.title, nt.message = "Bill "+number+" is overdue", amount+" was to be paid by "+day+"."
		nt.link, nt.linkMany = "/finance/payables", "/finance/payables"
		nt.titleMany = func(count int) string { return strconv.Itoa(count) + " bills are overdue" }
	}
	return n.tell(ctx, nt, loc, userIDs(holders))
}

func (n *businessNotifier) onTaskOverdue(ctx context.Context, e events.Event) error {
	row, err := n.stored(ctx, "Task", e.EntityID)
	if err != nil || row == nil {
		return err
	}
	switch strings.ToLower(conv.AsString(row["status"])) {
	case "completed", "cancelled", "done":
		return nil
	}
	owner := firstText(row, "assigned_to", "created_by_id", "created_by")
	due := conv.ToTime(row["due_at"])
	if owner == "" || due.IsZero() || !due.Before(n.now()) {
		return nil
	}
	scope := tenant.FromContext(ctx)
	ownerCtx, err := plugincaps.ContextForUser(ctx, n.authz, plugincaps.AuthorizeRequest{UserID: owner, TenantID: scope.TenantID, CompanyID: scope.CompanyID})
	if err != nil {
		if apperr.IsForbidden(err) {
			return nil // left the company
		}
		return err
	}
	if plugincaps.CheckEntityPermission(plugincaps.WithSilentPermissionCheck(ownerCtx), n.authz, "Task", plugincaps.ActionView) != nil ||
		!n.authz.PassesDataScope(ownerCtx, "Task", row) {
		//nolint:nilerr // intentional fallback/not-found return
		return nil
	}
	loc := n.location(ctx)
	title := strings.TrimSpace(conv.AsString(row["title"]))
	return n.tell(ctx, notice{
		kind: noticeTaskOverdue, line: "overdue:task", key: "overdue|" + e.EntityID + "|" + due.UTC().Format(time.RFC3339),
		label: title, entityType: "task", entityID: e.EntityID, priority: "normal",
		title: "Task overdue: " + title, message: "It was due " + companyday.OfDocument(due, loc).Format("2 Jan 2006") + ".",
		link:      "/collaboration/tasks?record=" + url.QueryEscape(e.EntityID),
		titleMany: func(count int) string { return strconv.Itoa(count) + " of your tasks are overdue" },
		linkMany:  "/collaboration/board",
	}, loc, []string{owner})
}

func (n *businessNotifier) onStockLow(ctx context.Context, e events.Event) error {
	// The level is the stock of the whole company.
	holders, err := n.holders(ctx, "stocklevel", plugincaps.ActionEdit, "StockLevel", nil)
	if err != nil {
		return err
	}
	// Settings > Inventory: who gets low-stock alerts.
	settings, err := inventorysettings.ReadInventory(ctx, n.deps.CRUD, e.TenantID, e.CompanyID)
	if err != nil {
		return fmt.Errorf("read who gets low-stock alerts: %w", err)
	}
	if len(settings.LowStockAlertRoles) > 0 {
		holders = slices.DeleteFunc(holders, func(h plugincaps.PermissionHolder) bool { return !holdsRole(h, settings.LowStockAlertRoles) })
	}
	name := firstText(e.Payload, "product_name", "name", "sku")
	if name == "" {
		return nil
	}
	left := strconv.FormatFloat(conv.ToFloat64(e.Payload["quantity"]), 'f', -1, 64)
	level := strconv.FormatFloat(conv.ToFloat64(e.Payload["min_level"]), 'f', -1, 64)
	loc := n.location(ctx)
	key := e.DedupKey
	if key == "" {
		key = string(e.Type) + "|" + e.EntityID + "|" + conv.AsString(e.Payload["variant_id"]) + "|" + e.Timestamp.UTC().Format(time.RFC3339Nano)
	}
	return n.tell(ctx, notice{
		kind: noticeLowStock, line: "low_stock", key: key, label: name + " (" + left + " left)",
		entityType: "Product", entityID: e.EntityID, priority: "normal",
		title: name + " is running low", message: left + " left. Its reorder level is " + level + ".",
		link:      "/inventory/low-stock",
		titleMany: func(count int) string { return strconv.Itoa(count) + " products are running low" },
		linkMany:  "/inventory/low-stock",
	}, loc, userIDs(holders))
}

func firstText(row map[string]any, fields ...string) string {
	for _, f := range fields {
		if v := strings.TrimSpace(conv.AsString(row[f])); v != "" {
			return v
		}
	}
	return ""
}

// onLeaveDecided tells an employee what became of their leave when somebody
// else decided it outside the Approvals inbox: a direct decision, or approved
// leave taken back. A decision made in the inbox is told by approval.decided
// (approvalNotifier.onDecided), under the same switch.
func (n *businessNotifier) onLeaveDecided(ctx context.Context, e events.Event) error {
	employeeID := strings.TrimSpace(conv.AsString(e.Payload["employee_id"]))
	if e.TenantID == "" || e.CompanyID == "" || employeeID == "" {
		return nil
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: e.TenantID, CompanyID: e.CompanyID})
	if e.Type != events.LeaveCancelled {
		requests, _, err := n.deps.CRUD.List(ctx, approvalWorkflowEntity, map[string]any{
			"entity_type": approvalchain.RecordLeaveRequest, "entity_id": e.EntityID,
		}, 1, 0)
		if err != nil {
			return fmt.Errorf("look up the approval request of leave %s: %w", e.EntityID, err)
		}
		if len(requests) > 0 {
			return nil
		}
	}
	people, ok, err := pluginkit.ResolveOptional(ctx, n.deps.Registry, pluginkit.HRAccountsCapability)
	if err != nil || !ok {
		return err
	}
	found, err := people.EmployeeIdentities(ctx, plugincaps.EmployeeIdentityQuery{TenantID: e.TenantID, CompanyID: e.CompanyID, OwnerIDs: []string{employeeID}})
	if err != nil {
		return fmt.Errorf("find the account of employee %s: %w", employeeID, err)
	}
	userID := ""
	for _, person := range found {
		if person.ID == employeeID {
			userID = person.UserID
		}
	}
	if userID == "" || userID == e.ActorID {
		return nil
	}
	outcome := strings.TrimPrefix(string(e.Type), "leave.")
	key := string(e.Type) + "|" + e.EntityID
	told, err := findExistingSourceEventRecipients(ctx, n.deps.DB, e.TenantID, e.CompanyID, []string{userID}, key)
	if err != nil || told[userID] {
		return err
	}
	dates := conv.ToTime(e.Payload["start_date"]).Format("2 Jan 2006")
	if end := conv.ToTime(e.Payload["end_date"]).Format("2 Jan 2006"); end != dates {
		dates += " to " + end
	}
	if kind := strings.TrimSpace(conv.AsString(e.Payload["leave_type_name"])); kind != "" {
		dates = kind + ", " + dates
	}
	if _, err := n.writer.notes.Create(ctx, map[string]any{
		"auth_user_id": userID, "type": "approval", "priority": "normal",
		"title": "Your leave was " + outcome, "message": dates + ".",
		"entity_type": approvalchain.RecordLeaveRequest, "entity_id": e.EntityID, "action_url": myPayslipsURL,
		"metadata": map[string]any{"source_event": key},
	}); err != nil {
		return fmt.Errorf("tell %s about leave %s: %w", userID, e.EntityID, err)
	}
	return nil
}
