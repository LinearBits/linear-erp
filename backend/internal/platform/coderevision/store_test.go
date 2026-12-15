package coderevision

import (
	"testing"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
)

func TestConfigRevisionRBAC_TenantAdminCanSubmitAndApprove(t *testing.T) {
	if !platformauth.HasPermission("tenant_admin", "config_revision", platformauth.ActionPublish) {
		t.Fatal("tenant_admin should submit config revisions")
	}
	if !platformauth.HasPermission("tenant_admin", "config_revision", platformauth.ActionApprove) {
		t.Fatal("tenant_admin should approve config revisions")
	}
}

func TestConfigRevisionRBAC_ManagerViewOnly(t *testing.T) {
	if !platformauth.HasPermission("manager", "config_revision", platformauth.ActionView) {
		t.Fatal("manager should view config revisions via workflowlogic view fallback")
	}
}

func TestRevisionStatusConstants(t *testing.T) {
	if StatusPendingApproval != "pending_approval" {
		t.Fatalf("unexpected pending status: %s", StatusPendingApproval)
	}
	if ScopePlatform != "platform" {
		t.Fatalf("unexpected scope: %s", ScopePlatform)
	}
}
