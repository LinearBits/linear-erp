package supportsla

import (
	"testing"
	"time"
)

func TestOf(t *testing.T) {
	opened := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	at := func(h int) time.Time { return opened.Add(time.Duration(h) * time.Hour) }
	for name, tc := range map[string]struct {
		row               map[string]any
		reply, resolution time.Time
		role              string
	}{
		"priority":            {map[string]any{"opened_at": opened, "priority": "Urgent"}, at(1), at(4), ""},
		"no priority":         {map[string]any{"created_at": "2026-12-01T09:00:00Z"}, at(24), at(72), ""},
		"opened wins":         {map[string]any{"opened_at": opened, "created_at": at(5), "priority": "low"}, at(24), at(120), ""},
		"no opening time":     {map[string]any{"priority": "high"}, time.Time{}, time.Time{}, ""},
		"stored policy":       {map[string]any{"opened_at": opened, "raw_payload": map[string]any{"sla_policy": map[string]any{"first_response_due_at": "2026-12-01T11:00:00Z", "resolution_due_at": "2026-12-01T21:00:00Z", "escalation_role": "supervisor"}}}, at(2), at(12), "supervisor"},
		"stored hours":        {map[string]any{"opened_at": opened, "priority": "urgent", "raw_payload": `{"sla_policy":{"resolution_hours":8}}`}, at(1), at(8), ""},
		"no policy, a source": {map[string]any{"opened_at": opened, "priority": "high", "raw_payload": map[string]any{"source": "phone"}}, at(4), at(24), ""},
	} {
		got := Of(tc.row)
		if !got.FirstReply.Equal(tc.reply) || !got.Resolution.Equal(tc.resolution) || got.EscalationRole != tc.role {
			t.Errorf("%s: %+v, want %s %s %q", name, got, tc.reply, tc.resolution, tc.role)
		}
	}
}

func TestClampOpenedAt(t *testing.T) {
	created := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	earlier := created.Add(-time.Hour)
	later := created.Add(time.Hour)

	doc := map[string]any{"created_at": created, "opened_at": later}
	ClampOpenedAt(doc)
	if got := doc["opened_at"]; got != created.Format(time.RFC3339Nano) {
		t.Fatalf("clamped opened_at = %v, want %v", got, created.Format(time.RFC3339Nano))
	}

	retro := map[string]any{"created_at": created, "opened_at": earlier}
	ClampOpenedAt(retro)
	if got := retro["opened_at"]; got != earlier {
		t.Fatalf("earlier opened_at mutated to %v", got)
	}
}
