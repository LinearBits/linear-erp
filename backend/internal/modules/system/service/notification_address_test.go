package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestNotificationLinksOpenInsideTheERPApp(t *testing.T) {
	for link, want := range map[string]string{
		"/operations/approvals?record=1": "/erp/operations/approvals?record=1",
		"/erp/pos/approvals":             "/erp/pos/approvals",
		"/erp":                           "/erp",
		"/erpnext":                       "/erp/erpnext",
		"":                               "",
		"//evil.example":                 "//evil.example",
	} {
		if got := siteLink(link); got != want {
			t.Errorf("siteLink(%q) = %q, want %q", link, got, want)
		}
	}
	for link, want := range map[string]string{
		"/erp/operations/approvals?record=1": "/operations/approvals?record=1",
		"/operations/approvals":              "/operations/approvals",
		"/erpnext":                           "/erpnext",
	} {
		if got := appLink(link); got != want {
			t.Errorf("appLink(%q) = %q, want %q", link, got, want)
		}
	}
}

// Who a notification reaches and under which product it is filed is the
// server's to say, never the client's.
func TestNotificationAddressIsNotTheClients(t *testing.T) {
	data := map[string]any{
		"title": "T", "message": "M", "profile_id": "someone-else", "source_module": "billing",
		"event_type": "invoice.paid", "dedupe_key": "k", "action_url": "/hr/leave",
	}
	if err := normalizeNotificationCreate(data); err != nil {
		t.Fatal(err)
	}
	addressNotification(context.Background(), pluginkit.ServiceDeps{}, data)
	for _, key := range []string{"profile_id", "source_module", "dedupe_key"} {
		if v, ok := data[key]; ok {
			t.Errorf("client set %s = %v", key, v)
		}
	}
	if data["event_type"] != notificationEventType || data["action_url"] != "/erp/hr/leave" {
		t.Errorf("addressed = %v", data)
	}
}
