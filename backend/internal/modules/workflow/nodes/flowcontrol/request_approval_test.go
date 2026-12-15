package flowcontrol

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

func TestRequestApprovalParksForTheNamedApprover(t *testing.T) {
	env := nodes.Env{ERPTrigger: &nodes.ERPTriggerData{ActorID: "submitter"}}
	res, _ := RequestApprovalNode{}.Execute(nodes.NodeContext{Env: env, Inputs: map[string]any{
		"title": "Approve expense", "approverType": "role", "approverRole": "Supervisor",
	}})
	park, ok := nodes.ParkOf(res.Outputs)
	if !ok {
		t.Fatalf("outputs = %+v, want a park", res.Outputs)
	}
	decoded, ok := nodes.DecodeRunPark(park)
	if !ok || decoded.Approval.Approver != "supervisor" || decoded.Approval.RequesterIDs[0] != "submitter" {
		t.Fatalf("park = %+v", decoded)
	}
	for _, inputs := range []map[string]any{
		{"approverRole": "supervisor"},
		{"title": "x"},
		{"title": "x", "approverType": "user"},
		{"title": "x", "approverType": "team", "approverRole": "a"},
	} {
		if res, _ := (RequestApprovalNode{}).Execute(nodes.NodeContext{Inputs: inputs}); res.Error == "" {
			t.Fatalf("inputs %v were accepted", inputs)
		}
	}
	out := ApprovalDecisionOutputs("rejected", " too much ", "u-9", "apr-1")
	if out[RejectedOutput] != true || out[ApprovedOutput] != nil || out["reason"] != "too much" {
		t.Fatalf("decision outputs = %+v", out)
	}
}

// An overdue request goes to the escalation role; hours round up.
func TestRequestApprovalCarriesItsEscalation(t *testing.T) {
	res, _ := RequestApprovalNode{}.Execute(nodes.NodeContext{Inputs: map[string]any{
		"title": "Approve", "approverRole": "manager", "escalateAfterHours": "1.5", "escalateToRole": "Company_admin",
	}})
	park, _ := nodes.ParkOf(res.Outputs)
	decoded, ok := nodes.DecodeRunPark(park)
	if !ok || decoded.Approval.EscalateAfterHours != 2 || decoded.Approval.EscalateToRole != "company_admin" {
		t.Fatalf("park = %+v", decoded)
	}
	if res, _ := (RequestApprovalNode{}).Execute(nodes.NodeContext{Inputs: map[string]any{
		"title": "x", "approverRole": "manager", "escalateAfterHours": 4,
	}}); res.Error == "" {
		t.Fatal("an escalation without a role was accepted")
	}
}

// A delay the run cannot hold parks it until the time is up.
func TestLongDelayParksTheRun(t *testing.T) {
	res, _ := DelayNode{}.Execute(nodes.NodeContext{Inputs: map[string]any{delayInput: float64(2 * time.Hour / time.Millisecond)}})
	park, ok := nodes.ParkOf(res.Outputs)
	if !ok {
		t.Fatalf("outputs = %+v", res.Outputs)
	}
	decoded, ok := nodes.DecodeRunPark(park)
	if !ok || decoded.WaitingFor != nodes.ParkForTime || time.Until(decoded.ResumeAt) < 119*time.Minute {
		t.Fatalf("park = %+v", decoded)
	}
	if planned, err := (DelayNode{}).PlannedWait(map[string]any{delayInput: float64(2 * time.Hour / time.Millisecond)}); err != nil || planned != 0 {
		t.Fatalf("a parked delay holds no worker: %v %v", planned, err)
	}
}
