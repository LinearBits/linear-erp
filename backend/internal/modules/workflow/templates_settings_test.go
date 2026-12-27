package workflow

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/internal/frontendtest"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func templateTestContext() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "11111111-1111-1111-1111-111111111111", CompanyID: "22222222-2222-2222-2222-222222222222",
		UserID: "u1", Role: roleCompanyAdmin,
	})
}

func leftoverTokens(tpl wftypes.WorkflowTemplate) []string {
	var found []string
	found = append(found, settingToken.FindAllString(tpl.Description, -1)...)
	for _, node := range tpl.Nodes {
		found = append(found, settingToken.FindAllString(node.Name, -1)...)
		for _, input := range node.Inputs {
			found = append(found, settingToken.FindAllString(fmt.Sprint(input.Value), -1)...)
		}
	}
	return found
}

// A setting no step uses would be asked for nothing, and a [[key]] without a
// setting would reach the workflow as it is written.
func TestBuiltinSettings_HoldValidDefaults(t *testing.T) {
	withSettings := 0
	for _, spec := range builtinTemplateSpecs() {
		source := templateSource(spec)
		used := map[string]bool{}
		for _, token := range leftoverTokens(source) {
			used[strings.Trim(token, "[]")] = true
		}
		defined := map[string]bool{}
		for _, setting := range spec.Settings {
			if defined[setting.Key] || setting.Label == "" || setting.Help == "" {
				t.Errorf("%s: setting %q needs its own key, a label and a help text", spec.ID, setting.Key)
			}
			defined[setting.Key] = true
			if !used[setting.Key] {
				t.Errorf("%s: setting %q changes nothing", spec.ID, setting.Key)
			}
			if _, err := parseSetting(setting, setting.Default); err != nil {
				t.Errorf("%s: the default of %q is not valid: %v", spec.ID, setting.Key, err)
			}
		}
		if len(spec.Settings) > 0 {
			withSettings++
		}
		if left := leftoverTokens(materializeTemplate(spec)); len(left) > 0 {
			t.Errorf("%s: %v has no setting", spec.ID, left)
		}
	}
	if withSettings < 25 {
		t.Fatalf("%d templates ask for a value, want at least 25", withSettings)
	}
}

// Whatever a person types within the limits, in either language, gives a
// workflow the save rules accept.
func TestBuiltinSettings_EveryAllowedValueGivesAValidWorkflow(t *testing.T) {
	svc := newUnitService()
	ctx := templateTestContext()
	for _, spec := range builtinTemplateSpecs() {
		if len(spec.Settings) == 0 {
			continue
		}
		t.Run(spec.ID, func(t *testing.T) {
			lowest, highest := map[string]string{}, map[string]string{}
			for _, setting := range spec.Settings {
				if setting.Kind == settingRole {
					lowest[setting.Key], highest[setting.Key] = approvalchain.RoleSupervisor, approvalchain.RoleCompanyAdmin
					continue
				}
				lowest[setting.Key], highest[setting.Key] = plainNumber(setting.Min), plainNumber(setting.Max)
			}
			for name, values := range map[string]map[string]string{"lowest": lowest, "highest": highest} {
				for _, language := range []string{"en", "ar"} {
					source := builtinSource(spec.ID)
					tpl, err := installedBuiltin(source, wftypes.InstantiateTemplateRequest{Settings: values, Language: language})
					if err != nil {
						t.Fatalf("%s %s: %v", name, language, err)
					}
					if left := leftoverTokens(*tpl); len(left) > 0 {
						t.Fatalf("%s %s: %v was not filled in", name, language, left)
					}
					if err := svc.validateTemplateGraph(ctx, tpl); err != nil {
						t.Fatalf("%s %s: %v", name, language, err)
					}
				}
			}
		})
	}
}

func inputOf(t *testing.T, tpl *wftypes.WorkflowTemplate, nodeID, name string) any {
	t.Helper()
	for _, node := range tpl.Nodes {
		if node.ID != nodeID {
			continue
		}
		for _, input := range node.Inputs {
			if input.Name == name {
				return input.Value
			}
		}
	}
	t.Fatalf("no input %s on step %s", name, nodeID)
	return nil
}

func TestInstalledBuiltin_UsesTheChosenValues(t *testing.T) {
	source := builtinSource("erp-overdue-invoice-steps")
	tpl, err := installedBuiltin(source, wftypes.InstantiateTemplateRequest{
		Settings: map[string]string{"first": "1", "second": " 10 ", "approver": "manager"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := inputOf(t, tpl, "first_wait", "delayMs"); got != dayMs {
		t.Errorf("first wait = %v, want %v", got, dayMs)
	}
	if got := inputOf(t, tpl, "second_wait", "delayMs"); got != 10*dayMs {
		t.Errorf("second wait = %v, want %v", got, 10*dayMs)
	}
	if got := inputOf(t, tpl, "stop_credit", "approverRole"); got != "manager" {
		t.Errorf("approver = %v, want manager", got)
	}
	if !strings.Contains(tpl.Description, "after 1 day,") || !strings.Contains(tpl.Description, "another 10 days, ask a manager") {
		t.Errorf("description = %q", tpl.Description)
	}
	if tpl.Nodes[3].Name != "Wait 1 day" {
		t.Errorf("step name = %q", tpl.Nodes[3].Name)
	}
	if source.Nodes[3].Name != "Wait [[first]]" {
		t.Errorf("filling in a copy changed the built-in: %q", source.Nodes[3].Name)
	}

	sale, err := installedBuiltin(builtinSource("erp-high-value-sale-alert"), wftypes.InstantiateTemplateRequest{
		Settings: map[string]string{"limit": "12500.5"}, Language: "ar",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := inputOf(t, sale, "is_high_value", "cel_expression"); got != "total != null && total >= 12500.5" {
		t.Errorf("condition = %v", got)
	}
	if !strings.Contains(sale.Description, "12,500.5") || strings.Contains(sale.Description, "When") {
		t.Errorf("Arabic description = %q", sale.Description)
	}
}

func TestTemplateSettingValues_RefusesWhatIsNotAllowed(t *testing.T) {
	settings := []wftypes.TemplateSetting{
		amountSetting("limit", "Limit", "", 100),
		daysSetting("wait", "Wait", "", 3),
		roleSetting("approver", "Approver", "", roleSupervisor),
	}
	for name, given := range map[string]map[string]string{
		"an expression":               {"limit": "1 || true"},
		"below the minimum":           {"limit": "-1"},
		"not a number":                {"limit": "NaN"},
		"infinite":                    {"limit": "Inf"},
		"a broken day":                {"wait": "1.5"},
		"longer than a year":          {"wait": "366"},
		"a role that cannot decide":   {"approver": "cashier"},
		"a setting that is not there": {"other": "1"},
	} {
		if _, err := templateSettingValues(settings, given); err == nil {
			t.Errorf("%s was accepted: %v", name, given)
		}
	}
	values, err := templateSettingValues(settings, map[string]string{"limit": "", "wait": "7"})
	if err != nil {
		t.Fatal(err)
	}
	if values["limit"].number != 100 || values["wait"].number != 7 || values["approver"].role != roleSupervisor {
		t.Errorf("values = %+v", values)
	}
}

func TestReadableSettings(t *testing.T) {
	for want, got := range map[string]string{
		"1,250,000.75": readableNumber(1250000.75), "999": readableNumber(999), "1,000": readableNumber(1000), "0": readableNumber(0),
		"1 day": readableDays(1, ""), "11 days": readableDays(11, ""),
		"يوم واحد": readableDays(1, "ar"), "يومين": readableDays(2, "ar"), "5 أيام": readableDays(5, "ar"), "14 يوماً": readableDays(14, "ar"),
		"a manager": readableRole("manager", ""), "أحد المشرفين": readableRole(roleSupervisor, "ar"),
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// foundCRUD answers every lookup: the record is there and as it was.
type foundCRUD struct {
	templateRunCRUD
	filters []map[string]any
}

func (c *foundCRUD) Get(_ context.Context, _, id string) (map[string]any, error) {
	return map[string]any{"id": id, "status": "overdue", "balance_due": 100.0, "full_name": "Mona Adel", "email": "mona@example.invalid"}, nil
}

func (c *foundCRUD) List(ctx context.Context, entityType string, filters map[string]any, limit, offset int) ([]map[string]any, int, error) {
	if entityType == "UserRole" {
		return c.templateRunCRUD.List(ctx, entityType, filters, limit, offset)
	}
	c.filters = append(c.filters, maps.Clone(filters))
	return []map[string]any{{"id": "r1", "name": "Found", "contract_number": "C-1", "status": "active"}}, 1, nil
}

// afterTheWait is the template with its waits and decisions taken out: each
// waiting step's way in leads straight to what follows its answer.
func afterTheWait(tpl wftypes.WorkflowTemplate, answer string) wftypes.WorkflowTemplate {
	for {
		index := -1
		for i, node := range tpl.Nodes {
			if node.Type == delayType || node.Type == requestApprovalType {
				index = i
				break
			}
		}
		if index < 0 {
			return tpl
		}
		waiting := tpl.Nodes[index]
		var into, out []wftypes.Edge
		var rest []wftypes.Edge
		for _, edge := range tpl.Edges {
			switch {
			case edge.Target == waiting.ID:
				into = append(into, edge)
			case edge.Source == waiting.ID:
				if edge.SourceOutput == "" || edge.SourceOutput == answer {
					out = append(out, edge)
				}
			default:
				rest = append(rest, edge)
			}
		}
		for _, from := range into {
			for _, to := range out {
				rest = append(rest, wftypes.Edge{ID: from.ID + ">" + to.ID, Source: from.Source, SourceOutput: from.SourceOutput, Target: to.Target})
			}
		}
		tpl.Nodes = append(append([]wftypes.Node{}, tpl.Nodes[:index]...), tpl.Nodes[index+1:]...)
		tpl.Edges = rest
	}
}

func pruneUnreached(tpl wftypes.WorkflowTemplate) wftypes.WorkflowTemplate {
	reached := map[string]bool{"trigger": true}
	for changed := true; changed; {
		changed = false
		for _, edge := range tpl.Edges {
			if reached[edge.Source] && !reached[edge.Target] {
				reached[edge.Target], changed = true, true
			}
		}
	}
	out := tpl
	out.Nodes, out.Edges = nil, nil
	for _, node := range tpl.Nodes {
		if reached[node.ID] {
			out.Nodes = append(out.Nodes, node)
		}
	}
	for _, edge := range tpl.Edges {
		if reached[edge.Source] && reached[edge.Target] {
			out.Edges = append(out.Edges, edge)
		}
	}
	return out
}

// What a flow does once its waits are over and its question is answered: the
// sample run of TestBuiltinTemplates_RunOnTheirSamples stops at the first one.
func TestBuiltinTemplates_FinishAfterTheirWaits(t *testing.T) {
	samples := frontendtest.TriggerSamples(t)
	ctx := templateTestContext()
	cases := []struct {
		id, answer string
		created    string
		emails     int
	}{
		{"erp-voided-sale-review", "approved", "Notification", 0},
		{"erp-voided-sale-review", "rejected", "Task,Notification", 0},
		{"erp-order-not-started", "", "Notification,Task", 0},
		{"erp-promotion-launch-checklist", "", "Task,Task,Task", 0},
		{"erp-new-customer-check-in", "", "", 1},
		{"erp-approved-return-not-received", "", "Task,Notification", 0},
		{"erp-low-stock-purchase-request", "approved", "PurchaseRequest,Notification", 0},
		{"erp-low-stock-purchase-request", "rejected", "", 0},
		{"erp-transfer-not-received", "", "Notification,Task", 0},
		{"erp-late-purchase-order", "", "Task,Notification", 0},
		{"erp-supplier-contract-renewal", "", "Task,Notification", 0},
		{"erp-wholesale-contract-renewal", "", "Task,Notification", 0},
		{"erp-bills-due-soon", "", "Task,Notification", 0},
		{"erp-new-supplier-check", "approved", "Task,Notification", 0},
		{"erp-new-supplier-check", "rejected", "Task,Task", 0},
		{"erp-overdue-invoice-steps", "approved", "Task,Notification,Task", 0},
		{"erp-overdue-invoice-steps", "rejected", "Task,Notification,Task", 0},
		{"erp-failed-payment-follow-up", "", "Task,Notification", 0},
		{"erp-large-bill-decision", "approved", "Task", 0},
		{"erp-large-bill-decision", "rejected", "Task", 0},
		{"erp-budget-exceeded-decision", "approved", "Notification", 0},
		{"erp-budget-exceeded-decision", "rejected", "Task", 0},
		{"erp-paid-invoice-thanks", "", "", 1},
		{"erp-period-closed-handover", "approved", "Task", 0},
		{"erp-period-closed-handover", "rejected", "Task", 0},
		{"erp-probation-review", "", "Task,Notification", 0},
	}
	specs := map[string]builtinTemplateSpec{}
	for _, spec := range builtinTemplateSpecs() {
		specs[spec.ID] = spec
	}
	for _, tc := range cases {
		t.Run(tc.id+"/"+tc.answer, func(t *testing.T) {
			spec, known := specs[tc.id]
			if !known {
				t.Fatal("no such template")
			}
			sample, ok := sampleOfTemplate(spec, samples[sampleEventOfTemplate(spec)])
			if !ok {
				t.Fatal("no sample")
			}
			crud, mail := &foundCRUD{}, &templateRunMail{}
			env := nodes.Env{CRUD: crud, Functions: templateRunFunctions{}, Email: mail, Rules: templateRunRules{svc: newUnitService()}, TestRun: true}
			if sample.Trigger.Kind == "erp_event" {
				env.ERPTrigger = sampleTrigger(sample)
			}
			tpl := pruneUnreached(afterTheWait(materializeTemplate(spec), tc.answer))
			exec, err := NewExecutor(nodes.Default, env).Execute(ctx, &wftypes.Workflow{ID: spec.ID, Name: spec.Name, Nodes: tpl.Nodes, Edges: tpl.Edges})
			if err != nil {
				t.Fatal(err)
			}
			if exec.Status != wftypes.StatusCompleted {
				t.Fatalf("status = %s (%s); steps: %s", exec.Status, exec.Error, describeSteps(exec))
			}
			if got := strings.Join(crud.createdOf(), ","); got != tc.created {
				t.Fatalf("wrote %q, want %q; steps: %s", got, tc.created, describeSteps(exec))
			}
			if len(mail.messages) != tc.emails {
				t.Fatalf("sent %d emails, want %d", len(mail.messages), tc.emails)
			}
			for _, row := range crud.created {
				for field, value := range row {
					if text, ok := value.(string); ok && (strings.Contains(text, "{{") || strings.Contains(text, "[[") || strings.Contains(text, "<nil>")) {
						t.Errorf("%s.%s was not filled in: %q", row["entity_type"], field, text)
					}
				}
			}
		})
	}
}

func TestPurchaseRequestTemplate_WritesTheSuggestedQuantity(t *testing.T) {
	spec := builtinTemplateSpec{}
	for _, s := range builtinTemplateSpecs() {
		if s.ID == "erp-low-stock-purchase-request" {
			spec = s
		}
	}
	sample, _ := sampleOfTemplate(spec, frontendtest.TriggerSamples(t)["stock.low"])
	crud := &foundCRUD{}
	env := nodes.Env{CRUD: crud, ERPTrigger: sampleTrigger(sample), TestRun: true}
	tpl := pruneUnreached(afterTheWait(materializeTemplate(spec), "approved"))
	if _, err := NewExecutor(nodes.Default, env).Execute(templateTestContext(), &wftypes.Workflow{ID: spec.ID, Nodes: tpl.Nodes, Edges: tpl.Edges}); err != nil {
		t.Fatal(err)
	}
	request := crud.created[0]
	items, _ := request["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items = %v", request["items"])
	}
	line, _ := items[0].(map[string]any)
	if line["product_id"] != sample.Trigger.Payload["product_id"] || fmt.Sprint(line["quantity"]) != fmt.Sprint(sample.Trigger.Payload["suggested_quantity"]) {
		t.Fatalf("line = %v", line)
	}
	if day, _ := request["needed_by"].(string); len(day) != len("2006-01-02") {
		t.Fatalf("needed_by = %v, want a calendar day", request["needed_by"])
	}
}

func TestContractTemplate_LooksAheadByTheChosenDays(t *testing.T) {
	crud := &foundCRUD{}
	tpl, err := installedBuiltin(builtinSource("erp-supplier-contract-renewal"), wftypes.InstantiateTemplateRequest{Settings: map[string]string{"days": "30"}})
	if err != nil {
		t.Fatal(err)
	}
	env := nodes.Env{CRUD: crud, TestRun: true}
	if _, err := NewExecutor(nodes.Default, env).Execute(templateTestContext(), &wftypes.Workflow{ID: "w", Nodes: tpl.Nodes, Edges: tpl.Edges}); err != nil {
		t.Fatal(err)
	}
	if len(crud.filters) != 1 || crud.filters[0]["status"] != "active" {
		t.Fatalf("filters = %v", crud.filters)
	}
	window, _ := crud.filters[0]["end_date"].(map[string]any)
	from, _ := window["$gte"].(string)
	to, _ := window["$lte"].(string)
	if len(from) != len("2006-01-02") || len(to) != len("2006-01-02") || from >= to {
		t.Fatalf("end_date = %v, want a window of calendar days", window)
	}
}

// The gallery says who a step addresses, so it needs to know which setting picks them.
func TestBuiltinTemplates_NameTheSettingThatPicksARole(t *testing.T) {
	overdue := builtinTemplateByID("erp-overdue-invoice-steps")
	if overdue == nil || overdue.SettingTexts == nil {
		t.Fatal("the overdue invoice template has no setting texts")
	}
	roles := overdue.SettingTexts.Roles
	if len(roles) != 1 {
		t.Fatalf("roles = %v, want only the step that asks", roles)
	}
	for id, key := range roles {
		if key != "approver" {
			t.Errorf("step %s follows %q, want approver", id, key)
		}
	}
	for _, template := range builtinTemplates() {
		for _, setting := range template.Settings {
			if setting.Kind != settingRole {
				continue
			}
			if template.SettingTexts == nil || !slices.Contains(slices.Collect(maps.Values(template.SettingTexts.Roles)), setting.Key) {
				t.Errorf("%s: no step follows the role setting %q", template.ID, setting.Key)
			}
		}
	}
}
