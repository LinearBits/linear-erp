package entitypolicy

import "testing"

func TestPrepareGenericCreate_ClientID(t *testing.T) {
	ok := map[string]any{"id": "0b8f6a2e-6c1d-4c55-9a3e-1f2d3c4b5a69", "name": "x"}
	if err := PrepareGenericCreate("Product", ok); err != nil || ok["id"] == nil {
		t.Fatalf("a uuid id must be kept: %v %v", err, ok)
	}
	blank := map[string]any{"id": "  ", "name": "x"}
	if err := PrepareGenericCreate("Product", blank); err != nil || blank["id"] != nil {
		t.Fatalf("a blank id is dropped so the server assigns one: %v %v", err, blank)
	}
	for _, bad := range []any{"a/b c", "-no-owner-", 42.0} {
		if err := PrepareGenericCreate("Product", map[string]any{"id": bad}); err == nil {
			t.Errorf("id %v must be refused", bad)
		}
	}
}

func TestPrepareGenericCreate_ClientNotification(t *testing.T) {
	ok := map[string]any{"auth_user_id": "u2", "type": "task_assigned", "action_url": "/collaboration/tasks", "is_system": true}
	if err := PrepareGenericCreate("Notification", ok); err != nil || ok["is_system"] != nil {
		t.Fatalf("a task notification with an app path must pass without is_system: %v %v", err, ok)
	}
	if err := PrepareGenericCreate("Notification", map[string]any{"action_url": "ARAgingReport"}); err != nil {
		t.Fatalf("a route name is an app page: %v", err)
	}
	for _, bad := range []map[string]any{
		{"action_url": "https://evil.example/login"},
		{"action_url": "//evil.example"},
		{"action_url": "javascript:alert(1)"},
		{"type": "system", "title": "Your session expired"},
	} {
		if err := PrepareGenericCreate("Notification", bad); err == nil {
			t.Errorf("client notification %v must be refused", bad)
		}
	}
	if err := PrepareGenericUpdate("Notification", map[string]any{}, map[string]any{"action_url": "https://x.example"}); err == nil {
		t.Error("an update cannot point a notification at another site")
	}
}
