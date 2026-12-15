package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type scanValues []any

func (r scanValues) Scan(dest ...any) error {
	if len(dest) != len(r) {
		return errors.New("scan destination count mismatch")
	}
	for i, d := range dest {
		switch ptr := d.(type) {
		case *string:
			*ptr = r[i].(string)
		case *bool:
			*ptr = r[i].(bool)
		case *int:
			*ptr = r[i].(int)
		case *[]byte:
			*ptr = append((*ptr)[:0], r[i].([]byte)...)
		case *json.RawMessage:
			*ptr = append((*ptr)[:0], r[i].([]byte)...)
		case *map[string]any:
			if r[i] == nil {
				*ptr = nil
			} else {
				*ptr = r[i].(map[string]any)
			}
		case *time.Time:
			*ptr = r[i].(time.Time)
		case **time.Time:
			if r[i] == nil {
				*ptr = nil
			} else {
				t := r[i].(time.Time)
				*ptr = &t
			}
		default:
			return errors.New("unsupported scan destination")
		}
	}
	return nil
}

func workflowGraphJSON() []byte {
	return []byte(`{
		"nodes":[{"id":"n1","name":"Start","type":"manual","position":{"x":1,"y":2}}],
		"edges":[{"source":"n1","target":"n2","sourceOutput":"main","targetInput":"main"}],
		"tags":["ops","approval"],
		"status":"published",
		"representation":"process"
	}`)
}

func workflowScanValues(now time.Time) scanValues {
	return scanValues{
		"wf-1", "Onboarding", "Desc", "manual", "go",
		true, workflowGraphJSON(), now, now,
		"logic", "hr.onboard", "published", "rev-1",
		"user-1",
	}
}

func TestScanWorkflowHydratesGraphFields(t *testing.T) {
	now := time.Now().UTC()
	wf, err := scanWorkflow(context.Background(), workflowScanValues(now))
	if err != nil {
		t.Fatalf("scanWorkflow: %v", err)
	}
	if wf.ID != "wf-1" || wf.Kind != "logic" || wf.LogicKey != "hr.onboard" || wf.CreatedBy != "user-1" {
		t.Fatalf("unexpected workflow metadata: %+v", wf)
	}
	if len(wf.Nodes) != 1 || len(wf.Edges) != 1 {
		t.Fatalf("graph not hydrated: nodes=%d edges=%d", len(wf.Nodes), len(wf.Edges))
	}
	if wf.Status != "published" || wf.Representation != "process" || strings.Join(wf.Tags, ",") != "ops,approval" {
		t.Fatalf("canvas fields not applied: %+v", wf)
	}
}

func TestScanWorkflowForTriggerSyncAddsScope(t *testing.T) {
	now := time.Now().UTC()
	values := append(workflowScanValues(now), "tenant-1", "company-1")
	wf, err := scanWorkflowForTriggerSync(context.Background(), values)
	if err != nil {
		t.Fatalf("scanWorkflowForTriggerSync: %v", err)
	}
	if wf.TenantID != "tenant-1" || wf.CompanyID != "company-1" {
		t.Fatalf("scope not hydrated: %+v", wf)
	}
}

func TestScanExecutionDecodesPayloads(t *testing.T) {
	now := time.Now().UTC()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"})
	exec, err := scanExecution(ctx, scanValues{
		"exec-1", "wf-1", wftypes.StatusExecuting, "",
		[]byte(`[{"nodeId":"n1","status":"success"}]`),
		workflowGraphJSON(),
		"def-1", "go1",
		7, now, now, now, now,
		"Onboarding", "manual", "retry-0", []byte(`{"parameters":{"order_id":"o-1"},"triggerKind":"erp_event"}`), "dedupe-1",
		"Customer", "c-1", "customer.created", "Giza Traders",
	})
	if err != nil {
		t.Fatalf("scanExecution: %v", err)
	}
	if exec.ID != "exec-1" || exec.Definition == nil || len(exec.Definition.Nodes) != 1 {
		t.Fatalf("definition not decoded: %+v", exec)
	}
	if exec.Input == nil || exec.Input.Parameters["order_id"] != "o-1" || exec.Input.TriggerKind != wftypes.TriggerKindERPEvent {
		t.Fatalf("run input not decoded: %+v", exec.Input)
	}
	if len(exec.NodeExecutions) != 1 || exec.DeduplicationKey != "dedupe-1" || exec.RetryOf != "retry-0" {
		t.Fatalf("execution payload not decoded: %+v", exec)
	}
	if exec.TenantID != "tenant-1" || exec.CompanyID != "company-1" {
		t.Fatalf("execution scope not restored: %+v", exec)
	}
	if exec.EntityType != "Customer" || exec.EntityID != "c-1" || exec.WorkflowTrigger != "customer.created" || exec.EntityName != "Giza Traders" {
		t.Fatalf("record and trigger not read: %+v", exec)
	}
}

func TestScanTemplateDecodesTagsAndGraph(t *testing.T) {
	now := time.Now().UTC()
	tpl, err := scanTemplate(scanValues{
		"tpl-1", "Approval", "Desc", "sparkles",
		[]byte(`["ops","approval"]`), "manual",
		workflowGraphJSON(), now, now,
	})
	if err != nil {
		t.Fatalf("scanTemplate: %v", err)
	}
	if tpl.ID != "tpl-1" || len(tpl.Tags) != 2 || len(tpl.Nodes) != 1 || len(tpl.Edges) != 1 {
		t.Fatalf("unexpected template: %+v", tpl)
	}
}

func TestScanHelpersRejectMalformedJSON(t *testing.T) {
	now := time.Now().UTC()
	values := workflowScanValues(now)
	values[6] = []byte(`{"nodes":`)
	if _, err := scanWorkflow(context.Background(), values); err == nil {
		t.Fatal("expected malformed workflow graph to fail")
	}
	if _, err := scanExecution(context.Background(), scanValues{
		"exec-1", "wf-1", wftypes.StatusExecuting, "",
		[]byte(`[`), []byte(`{}`), "", "",
		0, nil, nil, now, now,
		"", "", "", []byte(nil), "", "", "", "",
	}); err == nil {
		t.Fatal("expected malformed node executions to fail")
	}
	if _, err := scanExecution(context.Background(), scanValues{
		"exec-1", "wf-1", wftypes.StatusExecuting, "",
		[]byte(`[]`), []byte(`{}`), "", "",
		0, nil, nil, now, now,
		"", "", "", []byte(`{"parameters":`), "", "", "", "",
	}); err == nil {
		t.Fatal("expected a malformed run input to fail")
	}
	if _, err := scanTemplate(scanValues{
		"tpl-1", "Approval", "Desc", "sparkles",
		[]byte(`[`), "manual", []byte(`{}`), now, now,
	}); err == nil {
		t.Fatal("expected malformed template tags to fail")
	}
}

func TestRepositorySmallHelpers(t *testing.T) {
	if nullable("") != nil || nullable("x") != "x" {
		t.Fatalf("nullable string mismatch")
	}
	if nullableInt(0) != nil || *nullableInt(7) != 7 {
		t.Fatalf("nullable int mismatch")
	}
	if nullableJSON(nil) != nil || string(nullableJSON([]byte(`{}`)).([]byte)) != "{}" {
		t.Fatalf("nullable json mismatch")
	}
	got, err := DecodeStringMap([]byte(`{"a":"b"}`))
	if err != nil || got["a"] != "b" {
		t.Fatalf("decodeStringMap mismatch: %#v err=%v", got, err)
	}
	if got := OrEmptyStringMap(nil); len(got) != 0 {
		t.Fatalf("orEmptyStringMap mismatch: %#v", got)
	}
	if got := executionMode(""); got != wftypes.ExecutionModeManual {
		t.Fatalf("executionMode empty = %q, want %q", got, wftypes.ExecutionModeManual)
	}
	if got := executionMode(wftypes.ExecutionModeTest); got != wftypes.ExecutionModeTest {
		t.Fatalf("executionMode test = %q", got)
	}
	if raw, err := marshalRunInput(nil); raw != nil || err != nil {
		t.Fatalf("a run without input stores NULL, got %q (err %v)", raw, err)
	}
	if raw, err := marshalRunInput(&wftypes.RunInput{}); raw != nil || err != nil {
		t.Fatalf("an empty run input stores NULL, got %q (err %v)", raw, err)
	}
}

// The run list names each run's record from the few payload keys that name
// it, not by loading the run's whole input.
func TestExecutionListReadsOnlyTheRecordNameKeys(t *testing.T) {
	if strings.Contains(strings.ReplaceAll(executionListCols, executionEntityNameCol, ""), "input_params") {
		t.Fatalf("the run list must not select the run input: %s", executionListCols)
	}
	for _, key := range wftypes.RecordNameKeys {
		if !strings.Contains(executionEntityNameCol, "->>'"+key+"'") {
			t.Fatalf("record name key %q is not read: %s", key, executionEntityNameCol)
		}
	}
	if !strings.HasPrefix(executionEntityNameCol, "COALESCE(") {
		t.Fatalf("the record name must fall back to empty: %s", executionEntityNameCol)
	}
}
