package service

import (
	"context"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/workflowsettings"
)

type capturedNotes struct{ created []map[string]any }

func (c *capturedNotes) Create(_ context.Context, data map[string]any) (map[string]any, error) {
	c.created = append(c.created, data)
	return data, nil
}

// failedRunNotifier is a notifier over fakes: the owner of every workflow is
// "owner-1", who is active unless ownerGone; role lookups answer admin-1 and
// admin-2, and admin-2 already holds this event's notification.
func failedRunNotifier(notify string, notes *capturedNotes, askedRoles *[]string, ownerGone bool) workflowRunNotifier {
	return workflowRunNotifier{
		settings: func(context.Context, string) (workflowsettings.Settings, error) {
			s := workflowsettings.Defaults()
			s.FailedRunNotify = notify
			return s, nil
		},
		recipients: func(_ context.Context, roles []string) ([]string, error) {
			*askedRoles = roles
			return []string{"admin-1", "admin-2"}, nil
		},
		owner:  func(context.Context, string) (string, error) { return "owner-1", nil },
		active: func(_ context.Context, userID string) bool { return userID == "owner-1" && !ownerGone },
		notes:  notes,
		exists: func(_ context.Context, userID, _ string) bool { return userID == "admin-2" },
	}
}

var failedRunEvent = events.Event{
	Type: workflowRunFailedEvent, TenantID: "t1", CompanyID: "c1", EntityID: "run-9", DedupKey: "evt-1",
	Payload: map[string]any{"execution_id": "run-9", "workflow_id": "wf-1", "workflow_name": "Low stock alert", "error": "email step: no recipient"},
}

func recipientsOf(notes *capturedNotes) []string {
	var out []string
	for _, n := range notes.created {
		out = append(out, n["auth_user_id"].(string))
	}
	return out
}

// A failed background run reaches a human without any setting: its owner gets
// a bell notification that names the workflow, says what went wrong and opens
// the run.
func TestFailedRunNotifiesTheWorkflowOwner(t *testing.T) {
	notes := &capturedNotes{}
	var roles []string
	if err := failedRunNotifier(workflowsettings.NotifyOff, notes, &roles, false).onFailed(context.Background(), failedRunEvent); err != nil {
		t.Fatal(err)
	}
	if roles != nil {
		t.Fatalf("with the setting off no role is looked up, asked for %v", roles)
	}
	if got := recipientsOf(notes); !reflect.DeepEqual(got, []string{"owner-1"}) {
		t.Fatalf("recipients = %v, want the owner", got)
	}
	got := notes.created[0]
	if got["title"] != "Low stock alert failed" || got["action_url"] != "/workflow/executions/run-9" || got["type"] != "workflow" ||
		got["entity_type"] != "WorkflowExecution" || got["entity_id"] != "run-9" {
		t.Fatalf("notification = %v", got)
	}
	// The client renders the alert in the reader's language from these.
	meta, _ := got["metadata"].(map[string]any)
	params, _ := meta["params"].(map[string]any)
	if meta["title_key"] != "notifications.workflow.failed.title" || meta["message_key"] != "notifications.workflow.failed.message" ||
		params["workflow"] != "Low stock alert" || params["error"] != "email step: no recipient." || meta["execution_id"] != "run-9" {
		t.Fatalf("metadata = %v", meta)
	}
	if msg, _ := got["message"].(string); msg != "email step: no recipient. Open the run to see which step failed and retry it once the cause is fixed." {
		t.Fatalf("message = %q", msg)
	}
}

// When the owner can no longer act in the company, the company's
// administrators hear instead: a failing workflow must reach somebody.
func TestFailedRunReachesTheAdminsWhenTheOwnerIsGone(t *testing.T) {
	notes := &capturedNotes{}
	var roles []string
	if err := failedRunNotifier(workflowsettings.NotifyOff, notes, &roles, true).onFailed(context.Background(), failedRunEvent); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(roles, []string{"company_admin"}) {
		t.Fatalf("recipient roles = %v", roles)
	}
	// admin-2 already has this event's notification (an at-least-once retry).
	if got := recipientsOf(notes); !reflect.DeepEqual(got, []string{"admin-1"}) {
		t.Fatalf("recipients = %v, want the administrators without the owner", got)
	}
}

// The company's setting adds administrators or managers on top of the owner,
// each person once.
func TestFailedRunSettingAddsRolesOnTopOfTheOwner(t *testing.T) {
	notes := &capturedNotes{}
	var roles []string
	if err := failedRunNotifier(workflowsettings.NotifyAdmins, notes, &roles, false).onFailed(context.Background(), failedRunEvent); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(roles, []string{"company_admin"}) {
		t.Fatalf("recipient roles = %v", roles)
	}
	if got := recipientsOf(notes); !reflect.DeepEqual(got, []string{"owner-1", "admin-1"}) {
		t.Fatalf("recipients = %v", got)
	}
	notes = &capturedNotes{}
	if err := failedRunNotifier(workflowsettings.NotifyManagers, notes, &roles, true).onFailed(context.Background(), failedRunEvent); err != nil {
		t.Fatal(err)
	}
	// Managers by setting, administrators because the owner is gone.
	if !reflect.DeepEqual(roles, []string{"manager", "company_admin"}) {
		t.Fatalf("managers option with the owner gone asked for %v", roles)
	}
}
