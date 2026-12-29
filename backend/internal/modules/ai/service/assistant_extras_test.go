package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestSanitizeERPPath(t *testing.T) {
	allowed := []string{
		"/erp/finance/bills",
		"/erp/purchasing/orders",
		"/erp/sales/invoices",
		"/erp/overview/reports",
	}
	for _, p := range allowed {
		got, ok := sanitizeERPPath(p)
		if !ok || got != p {
			t.Errorf("expected %q allowed, got %q (%v)", p, got, ok)
		}
	}
	rejected := []string{
		"",
		"https://evil.example/erp/sales",
		"javascript:alert(1)",
		"//evil.example/erp/sales",
		"/erp/../admin/erp",
		"/erp/sales?redirect=https://evil.example",
		"/admin/erp",
		"/erp/",
	}
	for _, p := range rejected {
		if got, ok := sanitizeERPPath(p); ok {
			t.Errorf("expected %q rejected, got %q", p, got)
		}
	}
}

func TestAssistantExtrasTools(t *testing.T) {
	extras := &assistExtras{}
	anomaly := flagAnomalyTool{extras: extras}
	proposal := proposeActionTool{extras: extras}

	if _, err := anomaly.Execute(context.Background(), json.RawMessage(`{"title":"Overdue spike","detail":"AR over 90 days rose 34%.","severity":"bad","metric":"+34%","target_path":"/erp/finance/receivables"}`)); err != nil {
		t.Fatalf("flag_anomaly failed: %v", err)
	}
	if _, err := anomaly.Execute(context.Background(), json.RawMessage(`{"title":"Bad link","detail":"x","severity":"warn","target_path":"https://evil.example"}`)); err == nil {
		t.Fatal("expected flag_anomaly to reject external URL")
	}
	if _, err := proposal.Execute(context.Background(), json.RawMessage(`{"title":"Draft PO","description":"Restock SKU-1","entity":"PurchaseOrder","target_path":"/erp/purchasing/orders","prefill":{"sku":"SKU-1","qty":"50"}}`)); err != nil {
		t.Fatalf("propose_action failed: %v", err)
	}
	if _, err := proposal.Execute(context.Background(), json.RawMessage(`{"title":"Evil","description":"x","target_path":"//evil.example"}`)); err == nil {
		t.Fatal("expected propose_action to reject protocol-relative path")
	}

	callouts, proposals := extras.snapshot()
	if len(callouts) != 1 || callouts[0].Severity != "bad" || callouts[0].Metric != "+34%" {
		t.Fatalf("unexpected callouts: %+v", callouts)
	}
	if len(proposals) != 1 || proposals[0].Entity != "PurchaseOrder" || proposals[0].Prefill["sku"] != "SKU-1" {
		t.Fatalf("unexpected proposals: %+v", proposals)
	}
}

func TestAssistantIncludesExtrasAndKeepsLLMGate(t *testing.T) {
	erp := newERPFixture()
	svc, _, calls := assistant(t, erp, everything,
		turn(asksFor("c1", "flag_anomaly", `{"title":"High AP score","detail":"Bill B-9 flagged at 0.91","severity":"bad","metric":"91%","target_path":"/erp/finance/bills"}`)),
		turn(asksFor("c2", "propose_action", `{"title":"Review bill B-9","description":"Confirm duplicate risk before paying.","entity":"Bill","target_path":"/erp/finance/bills"}`)),
		turn(answers("Flagged one high-risk bill and drafted a review link. Nothing was changed.")),
	)
	resp, err := svc.Assist(tenantCtx(), question("Any AP anomalies?"))
	if err != nil {
		t.Fatalf("assist failed: %v", err)
	}
	if len(resp.Callouts) != 1 || len(resp.Proposals) != 1 {
		t.Fatalf("expected 1 callout and 1 proposal, got %d/%d", len(resp.Callouts), len(resp.Proposals))
	}
	names := toolNames((*calls)[0].body)
	if !strings.Contains(strings.Join(names, ","), "flag_anomaly") || !strings.Contains(strings.Join(names, ","), "propose_action") {
		t.Fatalf("expected extra tools in request, got %v", names)
	}
}
