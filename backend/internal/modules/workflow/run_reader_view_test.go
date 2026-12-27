package workflow

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// usePolicyAuthz makes authz the package's authorization port for one test.
func usePolicyAuthz(t *testing.T, authz policyAuthz) {
	t.Helper()
	previous := pkgAuthz.Load()
	var port plugincaps.AuthorizationPort = authz
	pkgAuthz.Store(&port)
	t.Cleanup(func() { pkgAuthz.Store(previous) })
}

func payAuthz(t *testing.T) policyAuthz {
	t.Helper()
	registerProbeEntities(t)
	authz := probeAuthz()
	// payroll holds every pay permission and may view the probe record.
	for _, resource := range append([]string{strings.ToLower(probeEntity)}, payPermissions...) {
		authz.grants["payroll:"+resource+":view"] = true
	}
	authz.roles["owner-payroll"] = "payroll"
	authz.roles["owner-clerk"] = "clerk"
	return authz
}

func payRun() *wftypes.WorkflowExecution {
	return &wftypes.WorkflowExecution{
		ID: "run-1", EntityType: probeEntity, EntityID: "p1", EntityName: "Mona, December",
		Parameters: map[string]any{"salary": 9000, "note": "kept"},
		Definition: &wftypes.WorkflowGraph{Nodes: []wftypes.Node{
			{ID: "find", Type: "erp-find-entity", Inputs: []wftypes.Parameter{{Name: "entityType", Value: "Employee"}}},
		}},
		NodeExecutions: []wftypes.NodeExecution{
			{NodeID: "trigger", Status: "completed", Outputs: map[string]any{"payload": map[string]any{"net_pay": 4200, "employee_id": "e1"}}},
			{NodeID: "find", Status: "completed", Outputs: map[string]any{"record": map[string]any{"full_name": "Mona", "salary": 9000, "bank_name": "CIB", "tax_id": "77"}},
				Items: []wftypes.ExecutionItem{{JSON: map[string]any{"hourly_rate": 50, "title": "Cashier"}}}},
		},
	}
}

// A reader who may not view the record a run is about sees how its steps
// ended and nothing of what they carried.
func TestShowRunToReader_HidesStepDataOfARecordTheReaderMayNotView(t *testing.T) {
	usePolicyAuthz(t, payAuthz(t))
	run := payRun()
	showRunToReader(userCtx("u-clerk", "clerk"), run)
	if run.DataHidden != runDataHiddenRecord || !strings.Contains(run.DataHiddenReason, probeEntity) {
		t.Fatalf("the run must say its data is hidden and why, got %q %q", run.DataHidden, run.DataHiddenReason)
	}
	if run.Parameters != nil || run.EntityName != "" {
		t.Fatalf("parameters and the record's name must be withheld, got %v %q", run.Parameters, run.EntityName)
	}
	for _, step := range run.NodeExecutions {
		if step.Inputs != nil || step.Outputs != nil || step.Items != nil || step.Status != "completed" {
			t.Fatalf("step %s must keep its status and lose its data, got %#v", step.NodeID, step)
		}
	}
}

// The run list names a record only for somebody who may view it. An attachment
// is seen by whoever sees the record it hangs on, which the list does not know.
func TestNameRunsForReader_LeavesOutNamesOfRecordsTheReaderMayNotView(t *testing.T) {
	usePolicyAuthz(t, payAuthz(t))
	runs := func() []wftypes.WorkflowExecution {
		return []wftypes.WorkflowExecution{
			{ID: "1", EntityType: probeEntity, EntityID: "a", EntityName: "Mona"},
			{ID: "2", EntityType: probeEntity, EntityID: "b", EntityName: "Omar"},
			{ID: "3", EntityType: "Attachment", EntityID: "c", EntityName: "contract.pdf"},
			{ID: "4"},
		}
	}
	names := func(ctx context.Context) string {
		listed := runs()
		nameRunsForReader(ctx, listed)
		var out []string
		for _, run := range listed {
			out = append(out, run.EntityName)
		}
		return strings.Join(out, ",")
	}
	for who, want := range map[string]string{"clerk": ",,,", "viewer": "Mona,Omar,,"} {
		if got := names(userCtx("u-"+who, who)); got != want {
			t.Errorf("a %s reads the names %q, want %q", who, got, want)
		}
	}
	if got := names(context.Background()); got != "Mona,Omar,contract.pdf," {
		t.Errorf("the server itself reads %q", got)
	}
}

// A reader who may view the record but holds no pay permission reads the
// steps without pay, bank and tax fields.
func TestShowRunToReader_LeavesOutPayForAReaderWithoutThePayPermissions(t *testing.T) {
	usePolicyAuthz(t, payAuthz(t))
	run := payRun()
	showRunToReader(userCtx("u-viewer", "viewer"), run)
	if run.DataHidden != runDataHiddenPay {
		t.Fatalf("the run must say pay fields were left out, got %q", run.DataHidden)
	}
	if _, kept := run.Parameters["salary"]; kept || run.Parameters["note"] != "kept" {
		t.Fatalf("parameters must lose pay only, got %v", run.Parameters)
	}
	payload := run.NodeExecutions[0].Outputs["payload"].(map[string]any)
	if _, kept := payload["net_pay"]; kept || payload["employee_id"] != "e1" {
		t.Fatalf("the event payload must lose net pay only, got %v", payload)
	}
	record := run.NodeExecutions[1].Outputs["record"].(map[string]any)
	for _, field := range []string{"salary", "bank_name", "tax_id"} {
		if _, kept := record[field]; kept {
			t.Fatalf("an employee record read by a step must lose %s, got %v", field, record)
		}
	}
	if record["full_name"] != "Mona" {
		t.Fatalf("the rest of the record stays, got %v", record)
	}
	item := run.NodeExecutions[1].Items[0].JSON
	if _, kept := item["hourly_rate"]; kept || item["title"] != "Cashier" {
		t.Fatalf("items must lose pay only, got %v", item)
	}
}

// A reader holding the pay permissions, and the server itself, read the run as stored.
func TestShowRunToReader_KeepsTheRunForAReaderWhoMayReadPay(t *testing.T) {
	usePolicyAuthz(t, payAuthz(t))
	for name, ctx := range map[string]context.Context{
		"payroll reader": userCtx("u-pay", "payroll"),
		"server":         ownerCtx("owner-clerk"),
	} {
		run := payRun()
		showRunToReader(ctx, run)
		record := run.NodeExecutions[1].Outputs["record"].(map[string]any)
		if run.DataHidden != "" || record["salary"] != 9000 || run.Parameters["salary"] != 9000 {
			t.Fatalf("%s must read the run as stored, got hidden=%q record=%v", name, run.DataHidden, record)
		}
	}
}

// An event about a record its owner may not view is refused with the reason;
// an owner who may view it but holds no pay permission gets it without pay.
func TestEventOwnerRules(t *testing.T) {
	usePolicyAuthz(t, payAuthz(t))
	ctx := ownerCtx("")
	may := func(owner, entityType string) bool { return ownerHolds(ctx, owner, viewRightOf(entityType, "", nil)) }
	if may("owner-clerk", probeEntity) {
		t.Fatal("an owner without the record's view permission must be refused")
	}
	if !may("owner-manager", probeEntity) {
		t.Fatal("an owner holding the record's view permission may receive its events")
	}
	if !may("owner-clerk", "") || !may("", probeEntity) {
		t.Fatal("an event about no record, or a workflow without an owner, has nothing to check here")
	}
	if !may("owner-clerk", "WorkflowExecution") {
		t.Fatal("a run event's record has no view permission a tenant user could hold: chaining is not gated by it")
	}
	if ownerMayReadPay(ctx, "owner-manager") || !ownerMayReadPay(ctx, "owner-payroll") {
		t.Fatal("only an owner holding every pay permission reads pay")
	}
	if reason := ownerCannotViewReason("Payslip"); !strings.Contains(reason, "Payslip") || !strings.HasPrefix(reason, "Skipped") {
		t.Fatalf("the skipped run must name the record type, got %q", reason)
	}
	kept := withoutEventRecord(nodes.ERPTriggerData{
		EventType: "payslip.paid", EntityID: "ps-1", ActorName: "Laila",
		Payload: map[string]any{"entity_type": "Payslip", "net_pay": 4200, "employee_id": "e1"},
	})
	if len(kept.Payload) != 2 || kept.Payload["entity_id"] != "ps-1" || kept.Payload["entity_type"] != "Payslip" || kept.ActorName != "" {
		t.Fatalf("a skipped run keeps which record, not the record: %#v", kept)
	}
}

// A record only workflows know of is as private as the record it belongs to, or
// asks for the permission its own pages ask for.
func TestEventOwnerRules_OfARecordOnlyWorkflowsKnow(t *testing.T) {
	authz := payAuthz(t)
	authz.grants["manager:apikey:view"] = true
	usePolicyAuthz(t, authz)
	f := newAdapterFixture(t, authz)
	seedProbes(f.repo)
	s := &Service{exec: NewExecutor(nodes.Default, nodes.Env{CRUD: f.adapter})}
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	file := func(record string) nodes.ERPTriggerData {
		return nodes.ERPTriggerData{EventType: "entity.created", EntityID: "f1", Payload: map[string]any{
			"entity_type": "Attachment", "record_type": probeEntity, "record_id": record, "file_name": "note.pdf",
		}}
	}
	key := nodes.ERPTriggerData{EventType: "entity.created", EntityID: "k1", Payload: map[string]any{"entity_type": "ApiKey"}}
	for name, c := range map[string]struct {
		owner, refusal string
		event          nodes.ERPTriggerData
	}{
		"a file, by somebody who sees no such record":    {"owner-clerk", "not allowed to view " + probeEntity, file("p1")},
		"a file on a colleague's record":                 {"owner-rep", "not one the owner of this workflow may see", file("p2")},
		"a file on the owner's record":                   {"owner-rep", "", file("p1")},
		"a file, by somebody who sees every record":      {"owner-manager", "", file("p2")},
		"a key, by somebody who may not see the keys":    {"owner-rep", "not allowed to view ApiKey", key},
		"a key, by somebody the page of keys is for":     {"owner-manager", "", key},
		"a request about data nobody here may look into": {"owner-manager", "not allowed to view PrivacyRequest", nodes.ERPTriggerData{EventType: "entity.created", EntityID: "r1", Payload: map[string]any{"entity_type": "PrivacyRequest"}}},
	} {
		if _, reason := s.eventAsReadBy(ctx, c.owner, c.event); (reason == "") != (c.refusal == "") || !strings.Contains(reason, c.refusal) {
			t.Errorf("%s: %q, want %q", name, reason, c.refusal)
		}
	}

	run := &wftypes.WorkflowExecution{EntityType: "Attachment", EntityID: "f1", NodeExecutions: []wftypes.NodeExecution{
		{NodeID: "trigger", Outputs: map[string]any{"payload": file("p1").Payload}},
	}}
	showRunToReader(userCtx("u-clerk", "clerk"), run)
	if run.DataHidden != runDataHiddenRecord || run.NodeExecutions[0].Outputs != nil || !strings.Contains(run.DataHiddenReason, probeEntity) {
		t.Errorf("the run of a file is shown to somebody who may not see its record: %+v", run)
	}
}

// The save-time form: a trigger on an event about records the owner may not
// view is reported on the trigger step.
func TestTriggerOwnerWarning(t *testing.T) {
	usePolicyAuthz(t, payAuthz(t))
	wf := &wftypes.Workflow{Nodes: []wftypes.Node{{ID: "trigger", Type: "receive-erp-event", Inputs: []wftypes.Parameter{
		{Name: "eventName", Value: "entity.created"}, {Name: "entityType", Value: probeEntity},
	}}}}
	ctx := userCtx("owner-clerk", "clerk")
	issues := triggerOwnerWarning(ctx, wf, "owner-clerk")
	if len(issues) != 1 || issues[0].Code != wftypes.IssueTriggerOwnerCannotView || issues[0].NodeID != "trigger" ||
		issues[0].Severity != wftypes.IssueSeverityWarning || issues[0].Params["entityType"] != probeEntity {
		t.Fatalf("want one warning on the trigger step, got %#v", issues)
	}
	if issues := triggerOwnerWarning(ctx, wf, "owner-manager"); len(issues) != 0 {
		t.Fatalf("an owner who may view the records gets no warning, got %#v", issues)
	}
}

// Only a role written out in a notify step can be checked beforehand.
func TestNotifiedRoles(t *testing.T) {
	step := func(id string, inputs map[string]any) wftypes.Node {
		node := wftypes.Node{ID: id, Type: notifyStepType}
		for name, value := range inputs {
			node.Inputs = append(node.Inputs, wftypes.Parameter{Name: name, Value: value})
		}
		return node
	}
	wf := &wftypes.Workflow{Nodes: []wftypes.Node{
		step("a", map[string]any{"role": "supervisor"}),
		step("b", map[string]any{"role": "{{entity.role}}"}),
		step("c", map[string]any{"role": "manager", "userId": "u1"}),
		step("d", map[string]any{"title": "x"}),
		{ID: "e", Type: "erp-create-task", Inputs: []wftypes.Parameter{{Name: "role", Value: "supervisor"}}},
	}}
	got := notifiedRoles(wf)
	if len(got) != 1 || got["a"] != "supervisor" {
		t.Fatalf("want only the written-out role of step a, got %v", got)
	}
}
