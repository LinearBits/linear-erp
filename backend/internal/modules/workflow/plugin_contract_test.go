package workflow

import (
	"slices"
	"testing"
)

func TestWorkflowManifest_DeclaresDatabaseRequiredFields(t *testing.T) {
	expected := map[string][]string{
		"workflowexecution":      {"workflow_id"},
		"decisiontable":          {"logic_key"},
		"tenantlogictemplate":    {"logic_key", "name"},
		"tenantworkflowtemplate": {"template_key", "name"},
	}
	for _, entity := range workflowManifest.Entities {
		fields, ok := expected[entity.Name]
		if !ok {
			continue
		}
		for _, field := range fields {
			if !slices.Contains(entity.RequiredFields, field) {
				t.Errorf("%s missing required field %s", entity.Name, field)
			}
		}
		delete(expected, entity.Name)
	}
	if len(expected) != 0 {
		t.Fatalf("workflow manifest missing entities: %v", expected)
	}
}

func TestWorkflowManifest_ExecutionLifecycleUsesDomainStatuses(t *testing.T) {
	for _, entity := range workflowManifest.Entities {
		if entity.Name != "workflowexecution" {
			continue
		}
		if entity.DefaultStatus != "pending" || !entity.ReadOnly || !slices.Contains(entity.AllowedStatuses, "completed") {
			t.Fatalf("unexpected execution lifecycle: default=%q readOnly=%v statuses=%v", entity.DefaultStatus, entity.ReadOnly, entity.AllowedStatuses)
		}
		return
	}
	t.Fatal("workflowexecution entity missing")
}
