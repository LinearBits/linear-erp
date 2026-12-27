package entitypolicy

import "testing"

func TestParentPermissionResources_ReportLedgers(t *testing.T) {
	if got := ParentPermissionResources("TransactionLedger"); len(got) != 1 || got[0] != "report" {
		t.Fatalf("TransactionLedger parents = %v, want [report]", got)
	}
	got := ParentPermissionResources("CashierLedger")
	if len(got) != 2 || got[0] != "pos" || got[1] != "report" {
		t.Fatalf("CashierLedger parents = %v, want [pos report]", got)
	}
}

// A quotation is its own resource: selling at the till (sale:create) does not
// open quotations.
func TestParentPermissionResources_QuotationHasNoSaleFallback(t *testing.T) {
	if got := ParentPermissionResources("Quotation"); len(got) != 0 {
		t.Fatalf("Quotation parents = %v, want none", got)
	}
}

func TestParentPermissionResources_SubEntityFallbacks(t *testing.T) {
	cases := map[string]string{
		"SubscriptionPlan":       "customersubscriptions",
		"DecisionTable":          "workflowlogic",
		"TenantWorkflowTemplate": "workflow",
		"TaskTemplate":           "task",
		"TemplatePartial":        "template",
		"WebhookDeliveryQueue":   "systemsetting",
		"WebhookLog":             "systemsetting",
		"CompanySettings":        "systemsetting",
		"UserPreference":         "systemsetting",
	}
	for entity, want := range cases {
		got := ParentPermissionResources(entity)
		if len(got) != 1 || got[0] != want {
			t.Fatalf("%s parents = %v, want [%s]", entity, got, want)
		}
	}
}

func TestParentPermissionResources_DocumentVersionsFollowTheirArticle(t *testing.T) {
	if got := ParentPermissionResources("DocumentVersion"); len(got) != 1 || got[0] != "document" {
		t.Fatalf("DocumentVersion parents = %v, want [document]", got)
	}
}
