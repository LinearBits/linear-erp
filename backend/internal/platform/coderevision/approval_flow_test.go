package coderevision

import (
	"testing"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
)

// Behavioral coverage of the submitter!=approver rule lives in
// approval_behavior_test.go (TestApprove_RejectsSameSubmitter).

func TestConfigRevisionRBAC_PlatformAdminCanApprove(t *testing.T) {
	if !platformauth.HasPermission("platform_admin", "config_revision", platformauth.ActionApprove) {
		t.Fatal("platform_admin should approve config revisions")
	}
}

func TestResourceTypesForUnifiedVersioning(t *testing.T) {
	types := map[string]string{
		"platform_logic":    ResourcePlatformLogicTemplate,
		"platform_workflow": ResourcePlatformWorkflowTemplate,
		"feature_flags":     ResourceFeatureFlagBundle,
		"plugin_settings":   ResourcePluginSettings,
		"company_logic":     ResourceLogic,
	}
	for name, rt := range types {
		if rt == "" {
			t.Fatalf("%s resource type must not be empty", name)
		}
	}
}
