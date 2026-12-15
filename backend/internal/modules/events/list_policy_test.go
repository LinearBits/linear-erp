package events_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

// The box office reads one event's sessions in running order, and its open
// events by name: the list policy has to allow those reads.
func TestBoxOfficeReadsAreAllowedByTheListPolicy(t *testing.T) {
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	if err := entitypolicy.ValidateFilterFields("EventSession", map[string]any{"event_id": "e1"}); err != nil {
		t.Errorf("sessions of one event: %v", err)
	}
	if !entitypolicy.IsAllowedSortField("EventSession", "starts_at") {
		t.Error("sessions cannot be sorted by starts_at")
	}
	if err := entitypolicy.ValidateFilterFields("EventSession", map[string]any{"status": "scheduled"}); err != nil {
		t.Errorf("the default filters are kept: %v", err)
	}
	if !entitypolicy.IsAllowedSortField("EventSession", "name") {
		t.Error("the default sorts are kept")
	}
	open := map[string]any{"status": map[string]any{"$in": []string{"published", "active"}}}
	if err := entitypolicy.ValidateFilterFields("Event", open); err != nil {
		t.Errorf("open events: %v", err)
	}
	if !entitypolicy.IsAllowedSortField("Event", "name") {
		t.Error("events cannot be sorted by name")
	}
}
