package workflow

import (
	"testing"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
)

func TestLogicRBAC_ManagerViewOnly(t *testing.T) {
	if !platformauth.HasPermission("manager", logicResource, platformauth.ActionView) {
		t.Fatal("manager should view workflowlogic")
	}
	if platformauth.HasPermission("manager", logicResource, platformauth.ActionPublish) {
		t.Fatal("manager should not publish workflowlogic")
	}
	if platformauth.HasPermission("manager", logicResource, platformauth.ActionEdit) {
		t.Fatal("manager should not edit workflowlogic")
	}
	// Managers retain workflow designer access separately.
	if !platformauth.HasPermission("manager", "workflow", platformauth.ActionEdit) {
		t.Fatal("manager should still edit workflows")
	}
}

func TestLogicRBAC_AdminCanPublish(t *testing.T) {
	if !platformauth.HasPermission("admin", logicResource, platformauth.ActionPublish) {
		t.Fatal("admin should publish workflowlogic via wildcard actions")
	}
}

func TestLogicRBAC_PlatformAdminOnly(t *testing.T) {
	if !platformauth.HasPermission("platform_admin", logicResource, platformauth.ActionPlatform) {
		t.Fatal("platform_admin should edit platform logic defaults")
	}
	if platformauth.HasPermission("company_admin", logicResource, platformauth.ActionPlatform) {
		t.Fatal("company_admin should not edit platform logic defaults")
	}
	if platformauth.HasPermission("manager", logicResource, platformauth.ActionPlatform) {
		t.Fatal("manager should not edit platform logic defaults")
	}
}
