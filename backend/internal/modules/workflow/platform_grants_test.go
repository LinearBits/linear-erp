package workflow

import (
	"testing"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
)

// Listing a rule on the marketplace (offered to every tenant) and reading
// platform template drafts take the platform grant (checkLogicPlatform,
// checkPlatformTemplateRead). Only platform administrators hold it: no tenant
// role, the owner included, may share a rule with other tenants or read
// unapproved platform templates.
func TestPlatformGrantsStayWithPlatformAdmins(t *testing.T) {
	for _, role := range []string{"owner", "admin", "tenant_admin", "company_admin", "manager", "supervisor", "cashier"} {
		for _, resource := range []string{logicResource, "workflowtemplates"} {
			if platformauth.HasPermission(role, resource, platformauth.ActionPlatform) {
				t.Errorf("%s holds %s:platform", role, resource)
			}
		}
	}
	if !platformauth.HasPermission("platform_admin", logicResource, platformauth.ActionPlatform) {
		t.Fatal("platform_admin must hold workflowlogic:platform")
	}
}
