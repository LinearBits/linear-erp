package service

import (
	"strings"
	"testing"
	"time"
)

func TestNotificationChannelsFollowPreferences(t *testing.T) {
	now := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	if c := channelsFor(nil, "mention", now); !c.inApp || c.email {
		t.Fatalf("no preferences: in app only, got %+v", c)
	}
	prefs := []byte(`{"inApp":{"mention":false,"workflow":true},"email":{"workflow":true}}`)
	if c := channelsFor(prefs, "mention", now); c.inApp || c.email {
		t.Fatalf("muted mention, got %+v", c)
	}
	if c := channelsFor(prefs, "Workflow", now); !c.inApp || !c.email {
		t.Fatalf("workflow in app and by email, got %+v", c)
	}
	dnd := []byte(`{"email":{"workflow":true},"dnd":{"enabled":true,"until":"2026-10-09T13:00:00Z"}}`)
	if c := channelsFor(dnd, "workflow", now); c.email {
		t.Fatal("do not disturb holds email back")
	}
	if c := channelsFor(dnd, "workflow", now.Add(2*time.Hour)); !c.email {
		t.Fatal("do not disturb ends at until")
	}
	if c := channelsFor([]byte(`not json`), "x", now); !c.inApp {
		t.Fatal("bad preferences fall back to in app")
	}
}

func TestPayslipNotificationsEmailUnlessTurnedOff(t *testing.T) {
	now := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	if c := channelsFor(nil, "payslip", now); !c.inApp || !c.email {
		t.Fatalf("no preferences: payslip emails, got %+v", c)
	}
	if c := channelsFor([]byte(`{"email":{"payslip":false}}`), "payslip", now); c.email {
		t.Fatalf("payslip email turned off, got %+v", c)
	}
	if c := channelsFor([]byte(`{"dnd":{"enabled":true}}`), "payslip", now); c.email {
		t.Fatalf("do not disturb holds the payslip email, got %+v", c)
	}
}

// Collaboration sends mention and task_assigned notifications under the keys
// the preferences page stores: in the app unless turned off, by email once
// turned on.
func TestMentionAndTaskAssignedFollowTheirPreferenceKeys(t *testing.T) {
	now := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	prefs := []byte(`{"inApp":{"mention":false},"email":{"task_assigned":true}}`)
	if c := channelsFor(prefs, "mention", now); c.inApp || c.email {
		t.Fatalf("mention muted in the app, got %+v", c)
	}
	if c := channelsFor(prefs, "task_assigned", now); !c.inApp || !c.email {
		t.Fatalf("task_assigned in the app and by email, got %+v", c)
	}
	if c := channelsFor(nil, "task_assigned", now); !c.inApp || c.email {
		t.Fatalf("task_assigned by default: in the app only, got %+v", c)
	}
}

func TestPayslipPeriod(t *testing.T) {
	day := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, time.UTC) }
	if got := payslipPeriod(day(10, 1), day(10, 31)); got != "October 2026" {
		t.Fatalf("calendar month = %q", got)
	}
	if got := payslipPeriod(day(10, 1), day(10, 15)); got != "1 Oct – 15 Oct 2026" {
		t.Fatalf("half month = %q", got)
	}
}

// Notification links are paths of the ERP web app under its /erp mount: the
// pages a person lands on from the inbox's Open and from an email. The
// payslip is read on HR → Me (web hr module, page "me"), email choices are
// made on Collaboration → Notification preferences (web collaboration
// module, page "notification-preferences"). Settings has no my-profile page
// and there is no notifications module.
func TestNotificationLinksOpenPagesTheWebAppHas(t *testing.T) {
	if myPayslipsURL != "/hr/me" {
		t.Fatalf("payslip link = %q, want /hr/me", myPayslipsURL)
	}
	if !strings.HasPrefix(notificationSettingsPath, "/collaboration/notification-preferences") {
		t.Fatalf("notification settings link = %q, want the collaboration preferences page", notificationSettingsPath)
	}
}
