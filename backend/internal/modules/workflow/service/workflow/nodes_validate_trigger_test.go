package workflowsvc

import (
	"context"
	"strings"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
)

func eventTriggerNode(eventName, entityType string) wftypes.Node {
	return wftypes.Node{ID: "trigger", Type: "receive-erp-event", Inputs: []wftypes.Parameter{
		{Name: "eventName", Value: eventName},
		{Name: "entityType", Value: entityType},
	}}
}

func issueByCode(issues []wftypes.GraphIssue, code string) *wftypes.GraphIssue {
	for i := range issues {
		if issues[i].Code == code {
			return &issues[i]
		}
	}
	return nil
}

// A trigger that listens for an event the ERP never publishes used to be
// saved and then dropped in silence by the event listener: the workflow looked
// live and never ran. Saving it is refused, with the event named.
func TestValidateGraphRefusesAnUnknownTriggerEvent(t *testing.T) {
	svc := New(Config{Repo: newMemoryRepo(), Exec: stubGraphExecutor{}})
	issues, err := svc.ValidateGraph(context.Background(), []wftypes.Node{eventTriggerNode("sale.exploded", "")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	issue := issueByCode(issues, wftypes.IssueUnknownTriggerEvent)
	if issue == nil || issue.Severity != wftypes.IssueSeverityError || issue.NodeID != "trigger" || issue.Field != "eventName" ||
		issue.Params["eventName"] != "sale.exploded" || !strings.Contains(issue.Message, `"sale.exploded"`) || !strings.Contains(issue.Message, "would never start") {
		t.Fatalf("unknown event issue = %+v (all: %+v)", issue, issues)
	}
	if err := svc.CheckGraph(context.Background(), []wftypes.Node{eventTriggerNode("sale.exploded", "")}, nil); err == nil {
		t.Fatal("the save gate must refuse an unknown trigger event")
	}

	// A known event passes; a templated event name is judged when the run starts.
	for _, name := range []string{"sale.created", "entity.status_changed", "{{ json.event }}", ""} {
		issues, _ := svc.ValidateGraph(context.Background(), []wftypes.Node{eventTriggerNode(name, "")}, nil)
		if issueByCode(issues, wftypes.IssueUnknownTriggerEvent) != nil {
			t.Fatalf("event %q was refused: %+v", name, issues)
		}
	}
}

// A record-type filter must name a type the ERP has, or no event could ever
// pass it.
func TestValidateGraphRefusesAnUnknownRecordType(t *testing.T) {
	entityregistry.Register(entityregistry.EntityDefinition{Name: "WorkflowValidateProbe", TableName: "workflow_validate_probes"})
	svc := New(Config{Repo: newMemoryRepo(), Exec: stubGraphExecutor{}})

	issues, err := svc.ValidateGraph(context.Background(), []wftypes.Node{eventTriggerNode("entity.status_changed", "Unicorn")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	issue := issueByCode(issues, wftypes.IssueUnknownRecordType)
	if issue == nil || issue.Severity != wftypes.IssueSeverityError || issue.Field != "entityType" || issue.Params["entityType"] != "Unicorn" ||
		!strings.Contains(issue.Message, `"Unicorn"`) {
		t.Fatalf("unknown record type issue = %+v (all: %+v)", issue, issues)
	}
	for _, recordType := range []string{"WorkflowValidateProbe", "workflowvalidateprobe", "Attachment", "", "{{ json.type }}"} {
		issues, _ := svc.ValidateGraph(context.Background(), []wftypes.Node{eventTriggerNode("entity.status_changed", recordType)}, nil)
		if issueByCode(issues, wftypes.IssueUnknownRecordType) != nil {
			t.Fatalf("record type %q was refused: %+v", recordType, issues)
		}
	}
}
