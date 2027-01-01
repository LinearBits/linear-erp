package workflow

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/erp"
	workflowservice "github.com/LinearBits/linear-erp/internal/modules/workflow/service"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The modules register their record types when the server starts; a trigger
// limited to one is checked against that list.
func init() {
	entityregistry.Register(entityregistry.EntityDefinition{Name: "Vendor", TableName: "vendors"})
}

// erpTemplateExpectations is what the gallery ships for every module: the
// event (or schedule) each flow starts on, the module it is filed under and
// the step that decides something. A module missing here ships nothing.
var erpTemplateExpectations = map[string]struct {
	event, module, decides string
}{
	"erp-low-stock-alert":           {"stock.low", "inventory", conditionType},
	"erp-weekly-stock-review":       {weeklySchedule, "inventory", conditionType},
	"erp-overdue-invoice-follow-up": {"invoice.became_overdue", "finance", conditionType},
	"erp-expense-review":            {"expense.submitted", "finance", conditionType},
	"erp-leave-request-review":      {"leave.requested", "hr", conditionType},
	"erp-new-hire-onboarding":       {"employee.hired", "hr", conditionType},
	"erp-leaver-offboarding":        {"employee.terminated", "hr", requestApprovalType},
	"erp-payroll-approved-payment":  {"payroll_run.approved", "payroll", requestApprovalType},
	"erp-pos-session-closed":        {"pos.session.closed", "pos", conditionType},
	"erp-quotation-follow-up":       {"quotation.sent", "sales", conditionType},
	"erp-po-received-bill":          {"purchase_order.received", "purchasing", conditionType},
	"erp-customer-welcome":          {"customer.created", "customers", conditionType},
	"erp-credit-limit-exceeded":     {"customer.credit_limit_exceeded", "customers", requestApprovalType},
	"erp-loyalty-tier-up":           {"loyalty.tier_changed", "loyalty", conditionType},
	"erp-return-refund-review":      {"return.completed", "returns", requestApprovalType},
	"erp-task-overdue-escalation":   {"task.overdue", "tasks", conditionType},
	"erp-price-change-review":       {"product.price_changed", "catalog", conditionType},
	"erp-low-stock-auto-po":         {"stock.low", "inventory", conditionType},
	"erp-high-value-sale-alert":     {"sale.created", "sales", conditionType},
	"erp-online-order-fulfillment":  {"sales_order.confirmed", "sales", conditionType},
	"erp-price-under-minimum":       {"product.price_changed", "catalog", businessRuleType},
	"erp-rma-eligibility-triage":    {"rma.submitted", "rma", conditionType},
	"erp-payment-failed-dunning":    {"payment.failed", "finance", conditionType},
	"erp-vip-customer-welcome":      {"customer.created", "customers", conditionType},
	"erp-ticket-sla-triage":         {"ticket.created", "tickets", businessRuleType},
	"erp-po-policy-check":           {"purchase_order.submitted", "purchasing", businessRuleType},
	"erp-credit-note-policy-check":  {"credit_note.issued", "finance", businessRuleType},
	"erp-expense-policy-triage":     {"expense.submitted", "finance", businessRuleType},

	"erp-large-discount-check":         {"sale.discount.applied", "sales", conditionType},
	"erp-voided-sale-review":           {"sale.voided", "sales", requestApprovalType},
	"erp-daily-sales-summary":          {"0 21 * * *", "sales", conditionType},
	"erp-weekly-best-sellers":          {weeklySchedule, "sales", conditionType},
	"erp-expired-quotation-win-back":   {"quotation.expired", "sales", conditionType},
	"erp-order-not-started":            {"sales_order.confirmed", "sales", conditionType},
	"erp-large-gift-card-check":        {"gift_card.issued", "giftcards", conditionType},
	"erp-promotion-launch-checklist":   {"promotion.launched", "promotions", conditionType},
	"erp-cash-paid-out-check":          {"pos.cash.adjusted", "pos", conditionType},
	"erp-new-customer-check-in":        {"customer.created", "customers", conditionType},
	"erp-approved-return-not-received": {"rma.approved", "rma", conditionType},
	"erp-low-stock-purchase-request":   {"stock.low", "purchasing", requestApprovalType},
	"erp-monthly-stock-value":          {"0 6 1 * *", "inventory", conditionType},
	"erp-stock-count-variance":         {"stock_count.submitted", "inventory", conditionType},
	"erp-stock-write-off-check":        {"stock.adjusted", "inventory", conditionType},
	"erp-transfer-not-received":        {"stock_transfer.shipped", "inventory", conditionType},
	"erp-late-purchase-order":          {"purchase_order.sent", "purchasing", conditionType},
	"erp-slow-supplier-quote":          {"vendor_quotation.received", "purchasing", conditionType},
	"erp-supplier-contract-renewal":    {weeklySchedule, "vendors", conditionType},
	"erp-wholesale-contract-renewal":   {weeklySchedule, "b2b", conditionType},
	"erp-new-supplier-check":           {"entity.created", "vendors", requestApprovalType},
	"erp-overdue-invoice-steps":        {"invoice.became_overdue", "finance", requestApprovalType},
	"erp-failed-payment-follow-up":     {"payment.failed", "finance", conditionType},
	"erp-large-bill-decision":          {"bill.issued", "finance", requestApprovalType},
	"erp-bills-due-soon":               {weeklySchedule, "finance", conditionType},
	"erp-budget-exceeded-decision":     {"budget.exceeded", "budgeting", requestApprovalType},
	"erp-paid-invoice-thanks":          {"invoice.paid", "finance", conditionType},
	"erp-period-closed-handover":       {"fiscal_period.closed", "finance", requestApprovalType},
	"erp-leave-handover":               {"leave.approved", "hr", conditionType},
	"erp-probation-review":             {"employee.hired", "hr", conditionType},
	"erp-new-admin-access-check":       {"user.created", "auth", conditionType},
	"erp-late-ticket-escalation":       {"ticket.sla_breached", "tickets", conditionType},
}

// Every template the gallery offers must be something the studio can open and
// the save rules accept: palette nodes only, a stored trigger type, known ERP
// events, and a graph that passes workflow validation.
func TestBuiltinGallery_OffersOnlyStudioUsableTemplates(t *testing.T) {
	offered := builtinTemplates()
	if len(offered) == 0 {
		t.Fatal("the gallery offers no built-in template")
	}
	svc := newUnitService()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "11111111-1111-1111-1111-111111111111",
		CompanyID: "22222222-2222-2222-2222-222222222222",
		UserID:    "u1",
	})
	for _, tpl := range offered {
		t.Run(tpl.ID, func(t *testing.T) {
			for _, n := range tpl.Nodes {
				if _, ok := nodes.Default.Lookup(n.Type); !ok {
					t.Fatalf("node %s uses unregistered type %q", n.ID, n.Type)
				}
				if n.Type == erpEventTriggerType {
					name := wftypes.FirstInputString([]wftypes.Node{n}, erpEventTriggerType, "eventName")
					if !erp.EventMatches(name, events.Type(name)) {
						t.Fatalf("node %s listens for %q, which is not a subscribable ERP event", n.ID, name)
					}
				}
			}
			issues, err := svc.workflowSvc().ValidateGraph(ctx, tpl.Nodes, tpl.Edges)
			if err != nil {
				t.Fatalf("validate: %v", err)
			}
			// Save validation refuses errors; a warning (an unknown template
			// variable, a missing input) would fail the flow on every run.
			for _, issue := range issues {
				t.Errorf("%s: %s", issue.Code, issue.Message)
			}
			if err := svc.validateTemplateGraph(ctx, &tpl); err != nil {
				t.Fatalf("the template does not pass workflow validation: %v", err)
			}
		})
	}
}

// The gallery ships one complete automation for every module: a trigger, at
// least three steps, a step that decides (a condition or an approval), and
// every step reachable from the trigger over ports the source really emits.
func TestBuiltinGallery_OffersCompleteFlowsForEveryModule(t *testing.T) {
	offered := builtinTemplates()
	ids := make([]string, 0, len(offered))
	for _, tpl := range offered {
		ids = append(ids, tpl.ID)
	}
	for id := range erpTemplateExpectations {
		if !slices.Contains(ids, id) {
			t.Errorf("%s is not offered", id)
		}
	}
	for _, tpl := range offered {
		want, known := erpTemplateExpectations[tpl.ID]
		if !known {
			t.Errorf("%s is offered but not in the expectations table", tpl.ID)
			continue
		}
		t.Run(tpl.ID, func(t *testing.T) {
			if len(tpl.Nodes) < 3 {
				t.Fatalf("%d steps; a complete flow has at least three", len(tpl.Nodes))
			}
			if !slices.Contains(tpl.Tags, "erp") || !slices.Contains(tpl.Tags, want.module) {
				t.Fatalf("tags %v, want erp and the module %s", tpl.Tags, want.module)
			}
			byID := make(map[string]wftypes.Node, len(tpl.Nodes))
			var triggers []wftypes.Node
			decides := false
			for _, n := range tpl.Nodes {
				byID[n.ID] = n
				switch n.Type {
				case erpEventTriggerType, scheduleTriggerType:
					triggers = append(triggers, n)
				case want.decides:
					decides = true
				}
			}
			if len(triggers) != 1 {
				t.Fatalf("%d trigger steps, want exactly one", len(triggers))
			}
			if !decides {
				t.Fatalf("no %s step: the flow decides nothing", want.decides)
			}
			trigger := triggers[0]
			input := "eventName"
			if trigger.Type == scheduleTriggerType {
				input = "scheduleExpression"
			}
			if got := wftypes.FirstInputString([]wftypes.Node{trigger}, trigger.Type, input); got != want.event {
				t.Fatalf("starts on %q, want %q", got, want.event)
			}
			reached := map[string]bool{trigger.ID: true}
			queue := []string{trigger.ID}
			for len(queue) > 0 {
				id := queue[0]
				queue = queue[1:]
				for _, e := range tpl.Edges {
					if e.Source != id {
						continue
					}
					if e.SourceOutput != "" && e.SourceOutput != errorExitPort && !emits(byID[id], e.SourceOutput) {
						t.Errorf("edge %s leaves %s on %q, an output it never emits", e.ID, id, e.SourceOutput)
					}
					if e.SourceOutput == errorExitPort && byID[id].Metadata["onError"] != "errorPath" {
						t.Errorf("edge %s takes the error exit of %s, which is not set to continue on failure", e.ID, id)
					}
					if !reached[e.Target] {
						reached[e.Target] = true
						queue = append(queue, e.Target)
					}
				}
			}
			for _, n := range tpl.Nodes {
				if !reached[n.ID] {
					t.Errorf("step %s is not reachable from the trigger", n.ID)
				}
			}
		})
	}
}

func emits(n wftypes.Node, port string) bool {
	for _, out := range n.Outputs {
		if out.Name == port {
			return true
		}
	}
	return false
}

// A value set on a node that the node type does not declare would be dropped
// silently when the template is materialized.
func TestBuiltinSpecs_OnlySetDeclaredInputs(t *testing.T) {
	for _, spec := range builtinTemplateSpecs() {
		for _, ns := range spec.Nodes {
			nt, ok := nodes.Default.Lookup(ns.Type)
			if !ok {
				continue // TestBuiltinTemplatesStructure reports unregistered types
			}
			declared := make(map[string]bool, len(nt.Inputs))
			for _, in := range nt.Inputs {
				declared[in.Name] = true
			}
			for name := range ns.Set {
				if !declared[name] {
					t.Errorf("%s: node %s sets %q, which %s does not declare", spec.ID, ns.ID, name, ns.Type)
				}
			}
		}
	}
}

func TestTemplateOfferable(t *testing.T) {
	visible, ok := nodes.Default.Lookup(sendNotificationType)
	if !ok {
		t.Fatalf("%s is not registered", sendNotificationType)
	}
	cases := []struct {
		name string
		tpl  wftypes.WorkflowTemplate
		want bool
	}{
		{name: "palette nodes and a stored trigger", want: true,
			tpl: wftypes.WorkflowTemplate{Trigger: wftypes.TriggerManual, Nodes: []wftypes.Node{{Type: visible.Type}}}},
		{name: "trigger the service cannot store", want: false,
			tpl: wftypes.WorkflowTemplate{Trigger: "discord_event", Nodes: []wftypes.Node{{Type: visible.Type}}}},
		{name: "unregistered node", want: false,
			tpl: wftypes.WorkflowTemplate{Trigger: wftypes.TriggerManual, Nodes: []wftypes.Node{{Type: "no-such-node"}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := templateOfferable(tc.tpl); got != tc.want {
				t.Fatalf("templateOfferable = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestGetTemplate_UnknownGalleryIDIsNotFound(t *testing.T) {
	svc := newUnitService()
	svc.templates = workflowservice.NewTemplateService(svc.repo, func(string) string { return "" }, nil)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "11111111-1111-1111-1111-111111111111", CompanyID: "c1"})
	for _, id := range []string{"platform-wf:missing", "tenant-wf:missing"} {
		if _, err := svc.GetTemplate(ctx, id); !errors.Is(err, errNotFound) {
			t.Fatalf("GetTemplate(%q) error = %v, want not found", id, err)
		}
	}
}

func TestWorkflowRequestFromCanvasTemplate_EnabledAndView(t *testing.T) {
	tpl := &wftypes.WorkflowTemplate{
		ID: "erp-low-stock-alert", Name: "Low stock alert", Trigger: wftypes.TriggerManual,
		View: map[string]any{"viewport": map[string]any{"zoom": 0.9}},
	}
	byDefault := workflowRequestFromCanvasTemplate(tpl, wftypes.InstantiateTemplateRequest{})
	if byDefault.Enabled == nil || *byDefault.Enabled {
		t.Fatalf("a template is instantiated disabled unless asked otherwise, got enabled=%v", byDefault.Enabled)
	}
	if byDefault.View["viewport"] == nil {
		t.Fatalf("the template's view was not carried over: %v", byDefault.View)
	}
	enabled := workflowRequestFromCanvasTemplate(tpl, wftypes.InstantiateTemplateRequest{Enabled: true})
	if enabled.Enabled == nil || !*enabled.Enabled {
		t.Fatal("enabled=true must be applied in the create request itself")
	}
}
