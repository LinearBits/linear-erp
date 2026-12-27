package workflow

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/internal/frontendtest"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/service/triggers"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var entityFieldRef = regexp.MustCompile(`\{\{\s*entity\.([A-Za-z0-9_]+)\s*\}\}`)

// sampleEventOfTemplate names the sample a template's trigger step is tried
// with ("" when its trigger takes no payload a sample stands in for).
func sampleEventOfTemplate(spec builtinTemplateSpec) string {
	for _, node := range spec.Nodes {
		switch node.Type {
		case erpEventTriggerType:
			return fmt.Sprint(node.Set["eventName"])
		case scheduleTriggerType:
			if node.Set["scheduleExpression"] == weeklySchedule {
				return "cron.weekly"
			}
			return "cron.custom"
		}
	}
	return ""
}

func TestTriggerSamples_CoverBuiltinTemplates(t *testing.T) {
	samples := frontendtest.TriggerSamples(t)
	covered := 0
	for _, spec := range builtinTemplateSpecs() {
		event := sampleEventOfTemplate(spec)
		if event == "" {
			continue
		}
		covered++
		list := samples[event]
		if len(list) == 0 {
			t.Errorf("%s: no sample for its trigger %s", spec.ID, event)
			continue
		}
		sample := list[0]
		for _, node := range spec.Nodes {
			for _, value := range node.Set {
				text, _ := value.(string)
				for _, match := range entityFieldRef.FindAllStringSubmatch(text, -1) {
					field := match[1]
					if _, ok := sample.Trigger.Payload[field]; ok {
						continue
					}
					// {{entity.id}} falls back to the event's record id, and a
					// record without a name is named by its full name, display
					// name or title (triggers.TriggerPayload).
					if field == "id" && sample.Trigger.EntityID != "" {
						continue
					}
					if field == "name" && hasNameSource(sample.Trigger.Payload) {
						continue
					}
					t.Errorf("%s: the first %s sample has no %q for {{entity.%s}}", spec.ID, event, field, field)
				}
			}
		}
	}
	if covered == 0 {
		t.Fatal("no template was checked")
	}
}

// hasNameSource mirrors triggers.TriggerPayload: a record without a name is
// named by its full name, display name or title.
func hasNameSource(payload map[string]any) bool {
	for _, key := range []string{"full_name", "display_name", "title"} {
		if name, ok := payload[key].(string); ok && name != "" {
			return true
		}
	}
	return false
}

// templateRunCRUD is the ERP as a test run sees it: writes succeed, every
// role has one holder, and the sample's record ids are not records (a lookup
// of one fails, as it does for a real test run).
type templateRunCRUD struct {
	created []map[string]any
}

func (c *templateRunCRUD) Create(_ context.Context, entityType string, data map[string]any) (map[string]any, error) {
	row := maps.Clone(data)
	row["id"] = fmt.Sprintf("%s-%d", strings.ToLower(entityType), len(c.created)+1)
	row["entity_type"] = entityType
	c.created = append(c.created, row)
	return row, nil
}

func (c *templateRunCRUD) Update(_ context.Context, _, id string, data map[string]any) (map[string]any, error) {
	row := maps.Clone(data)
	row["id"] = id
	return row, nil
}

func (c *templateRunCRUD) Get(_ context.Context, entityType, id string) (map[string]any, error) {
	return nil, fmt.Errorf("%s %q not found", entityType, id)
}

func (c *templateRunCRUD) List(_ context.Context, entityType string, _ map[string]any, _, _ int) ([]map[string]any, int, error) {
	if entityType == "UserRole" {
		return []map[string]any{{"auth_user_id": "holder-1"}}, 1, nil
	}
	return nil, 0, nil
}

func (c *templateRunCRUD) Delete(context.Context, string, string) error { return nil }

// createdOf lists the entity types the run wrote, in order.
func (c *templateRunCRUD) createdOf() []string {
	out := make([]string, 0, len(c.created))
	for _, row := range c.created {
		out = append(out, fmt.Sprint(row["entity_type"]))
	}
	return out
}

// templateRunFunctions answers the report function the weekly review calls.
type templateRunFunctions struct{}

func (templateRunFunctions) Call(_ context.Context, function string, _ map[string]any) (any, error) {
	if function != "getLowStockItems" {
		return nil, fmt.Errorf("unexpected ERP function %q", function)
	}
	return map[string]any{
		"count": 2,
		"items": []any{
			map[string]any{"name": "Tea", "sku": "TEA-1", "on_hand": 1, "threshold": 5},
			map[string]any{"name": "Sugar", "sku": "SUG-1", "on_hand": 0, "threshold": 10},
		},
	}, nil
}

type templateRunMail struct{ messages []platformemail.Message }

type templateRunRules struct{ svc *Service }

func (r templateRunRules) RunBusinessRule(ctx context.Context, ruleKey string, input map[string]any) (nodes.BusinessRuleDecision, error) {
	bundle := embeddedLogicBundle(ruleKey)
	out, err := r.svc.evaluateGoldenFixtureInput(ctx, ruleKey, bundle, input)
	if err != nil {
		return nodes.BusinessRuleDecision{Error: err.Error()}, nil
	}
	return nodes.BusinessRuleDecision{Output: out, Source: "platform"}, nil
}

func (*templateRunMail) Available() bool { return true }

func (m *templateRunMail) SendMessage(_ context.Context, message platformemail.Message) (string, error) {
	m.messages = append(m.messages, message)
	return "message-1", nil
}

// Every built-in template runs through on the first sample of its trigger:
// the flow completes, or waits where it asks for a decision or a delay. A
// flow that fails on its own sample would fail its first test run.
func TestBuiltinTemplates_RunOnTheirSamples(t *testing.T) {
	samples := frontendtest.TriggerSamples(t)
	// What each flow does with its sample: the status it ends in and the
	// records it writes. A completed flow wrote what it promises; a waiting
	// one parked at its approval or delay.
	want := map[string]struct {
		status  string
		created []string
		emails  int
	}{
		"erp-low-stock-alert":           {wftypes.StatusCompleted, []string{"Notification", "Task"}, 0},
		"erp-weekly-stock-review":       {wftypes.StatusCompleted, []string{"Task", "Notification"}, 0},
		"erp-overdue-invoice-follow-up": {wftypes.StatusCompleted, []string{"Task"}, 0},
		"erp-expense-review":            {wftypes.StatusCompleted, nil, 0},
		"erp-leave-request-review":      {wftypes.StatusCompleted, []string{"Notification"}, 0},
		"erp-new-hire-onboarding":       {wftypes.StatusCompleted, []string{"Task", "Notification", "Task", "Task", "Task"}, 0},
		"erp-leaver-offboarding":        {wftypes.StatusWaiting, []string{"Task", "Task"}, 0},
		"erp-payroll-approved-payment":  {wftypes.StatusWaiting, nil, 0},
		"erp-pos-session-closed":        {wftypes.StatusCompleted, []string{"Notification"}, 0},
		"erp-quotation-follow-up":       {wftypes.StatusWaiting, nil, 0},
		"erp-po-received-bill":          {wftypes.StatusCompleted, []string{"Task", "Notification"}, 0},
		"erp-customer-welcome":          {wftypes.StatusCompleted, []string{"Notification"}, 1},
		"erp-credit-limit-exceeded":     {wftypes.StatusWaiting, nil, 0},
		"erp-loyalty-tier-up":           {wftypes.StatusCompleted, []string{"Task"}, 0},
		"erp-return-refund-review":      {wftypes.StatusCompleted, []string{"Notification"}, 0},
		"erp-task-overdue-escalation":   {wftypes.StatusWaiting, []string{"Notification"}, 0},
		"erp-price-change-review":       {wftypes.StatusCompleted, []string{"Notification"}, 0},
		"erp-low-stock-auto-po":         {wftypes.StatusCompleted, []string{"Task", "Notification"}, 0},
		"erp-high-value-sale-alert":     {wftypes.StatusCompleted, []string{"Notification", "Task"}, 0},
		"erp-online-order-fulfillment":  {wftypes.StatusCompleted, []string{"Task", "Notification"}, 0},
		"erp-price-under-minimum":       {wftypes.StatusCompleted, nil, 0},
		"erp-rma-eligibility-triage":    {wftypes.StatusCompleted, []string{"Task"}, 0},
		"erp-payment-failed-dunning":    {wftypes.StatusCompleted, []string{"Notification", "Task"}, 0},
		"erp-vip-customer-welcome":      {wftypes.StatusCompleted, []string{"Notification"}, 0},
	}
	for _, spec := range builtinTemplateSpecs() {
		expect, known := want[spec.ID]
		if !known {
			t.Errorf("%s: no expectation of what its sample run does", spec.ID)
			continue
		}
		t.Run(spec.ID, func(t *testing.T) {
			event := sampleEventOfTemplate(spec)
			list := samples[event]
			if len(list) == 0 {
				t.Fatalf("no sample for %s", event)
			}
			sample := list[0]
			exec, crud, mail := runTemplateOn(t, spec, event, sample.Trigger.Kind == "erp_event", sample.Trigger.EntityID, sample.Trigger.Payload)
			if exec.Status != expect.status {
				t.Fatalf("status = %s (%s), want %s; steps: %s", exec.Status, exec.Error, expect.status, describeSteps(exec))
			}
			if got := crud.createdOf(); strings.Join(got, ",") != strings.Join(expect.created, ",") {
				t.Fatalf("wrote %v, want %v; steps: %s", got, expect.created, describeSteps(exec))
			}
			if len(mail.messages) != expect.emails {
				t.Fatalf("sent %d emails, want %d", len(mail.messages), expect.emails)
			}
		})
	}
}

// runTemplateOn runs a template on what its event carries.
func runTemplateOn(t *testing.T, spec builtinTemplateSpec, event string, ofERP bool, entityID string, payload map[string]any) (*wftypes.WorkflowExecution, *templateRunCRUD, *templateRunMail) {
	t.Helper()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "11111111-1111-1111-1111-111111111111", CompanyID: "22222222-2222-2222-2222-222222222222",
		UserID: "u1", Role: roleCompanyAdmin,
	})
	crud, mail := &templateRunCRUD{}, &templateRunMail{}
	env := nodes.Env{
		CRUD: crud, Functions: templateRunFunctions{}, Email: mail,
		Rules: templateRunRules{svc: newUnitService()}, TestRun: true,
	}
	if ofERP {
		now := time.Now().UTC()
		env.ERPTrigger = &nodes.ERPTriggerData{
			EventType: event, TenantID: "11111111-1111-1111-1111-111111111111",
			CompanyID: "22222222-2222-2222-2222-222222222222", ActorID: "u1",
			EntityID: entityID,
			Payload: triggers.TriggerPayload(events.Event{
				Type: events.Type(event), ActorID: "u1", EntityID: entityID,
				Payload: payload, Timestamp: now,
			}),
			Timestamp: now.Format(time.RFC3339Nano),
		}
	}
	tpl := materializeTemplate(spec)
	wf := &wftypes.Workflow{ID: spec.ID, Name: spec.Name, Nodes: tpl.Nodes, Edges: tpl.Edges}
	exec, err := NewExecutor(nodes.Default, env).Execute(ctx, wf)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	return exec, crud, mail
}

// The minimum price rule decides on the price as it changed: only a price it
// does not allow is brought to somebody.
func TestPriceUnderMinimumTemplate_FollowsTheRule(t *testing.T) {
	var spec builtinTemplateSpec
	for _, candidate := range builtinTemplateSpecs() {
		if candidate.ID == "erp-price-under-minimum" {
			spec = candidate
		}
	}
	for name, tc := range map[string]struct {
		lowest, price float64
		want          string
	}{
		"below the lowest price": {lowest: 250, price: 249.99, want: "Notification,Task"},
		"at the lowest price":    {lowest: 250, price: 250},
		"no lowest price is set": {lowest: 0, price: 1},
	} {
		t.Run(name, func(t *testing.T) {
			exec, crud, _ := runTemplateOn(t, spec, "product.price_changed", true, "p1", map[string]any{
				"product_id": "p1", "name": "Rice", "sku": "RICE", "old_price": 285.0,
				"new_price": tc.price, "min_price": tc.lowest,
			})
			if exec.Status != wftypes.StatusCompleted {
				t.Fatalf("status = %s (%s); steps: %s", exec.Status, exec.Error, describeSteps(exec))
			}
			if got := strings.Join(crud.createdOf(), ","); got != tc.want {
				t.Fatalf("wrote %q, want %q; steps: %s", got, tc.want, describeSteps(exec))
			}
		})
	}
}

func describeSteps(exec *wftypes.WorkflowExecution) string {
	parts := make([]string, 0, len(exec.NodeExecutions))
	for _, ne := range exec.NodeExecutions {
		part := ne.NodeID + "=" + ne.Status
		if ne.Error != "" {
			part += "(" + ne.Error + ")"
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, " ")
}
