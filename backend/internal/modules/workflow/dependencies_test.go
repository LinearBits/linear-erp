package workflow

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/erp"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func startsOn(event, record string) *wftypes.Workflow {
	return &wftypes.Workflow{Nodes: []wftypes.Node{{
		ID: "start", Type: "receive-erp-event",
		Inputs: []wftypes.Parameter{{Name: "eventName", Value: event}, {Name: "entityType", Value: record}},
	}}}
}

func TestAWorkflowOnARecordOnlyWorkflowsKnowOf_CanBePublished(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	off := ""
	svc := &Service{pluginEnabled: func(_ context.Context, _, app string) (bool, error) { return app != off, nil }}
	for _, record := range recordfields.Announced() {
		wf := startsOn("entity.created", record.Type)
		off = ""
		if issues := svc.ValidateWorkflowDependencies(ctx, wf); len(issues) > 0 {
			t.Errorf("%s: %+v", record.Type, issues)
		}
		wf.Nodes[0].Type = "erp-find-entity"
		if issues := svc.ValidateWorkflowDependencies(ctx, wf); len(issues) == 0 {
			t.Errorf("a step that looks %s up can be published, and no step can read one", record.Type)
		}
		wf.Nodes[0].Type = "receive-erp-event"
		if record.Module == "auth" || record.Module == "system" {
			continue // these cannot be turned off
		}
		off = record.Module
		if issues := svc.ValidateWorkflowDependencies(ctx, wf); len(issues) != 1 || issues[0].NodeID != "start" {
			t.Errorf("%s with %s turned off: %+v", record.Type, off, issues)
		}
	}
}

// TestEveryEventNamesItsApp keeps the designer honest about an app that is
// turned off: a trigger that names none would never start and nobody would say
// why.
func TestEveryEventNamesItsApp(t *testing.T) {
	core := map[string]bool{
		"approval": true, "auth": true, "company": true, "entity": true, "session": true, "transaction": true, "user": true,
	}
	for _, event := range slices.Sorted(maps.Keys(erp.KnownEvents)) {
		subject, _, _ := strings.Cut(event, ".")
		if app := moduleForEvent(event); (app == "") != core[subject] {
			t.Errorf("%s belongs to the app %q", event, app)
		}
	}
}
