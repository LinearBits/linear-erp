package service

import (
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// announcements are the record changes a module tells while a test runs.
type announcements struct{ *testutil.EventRecorder }

func recordAnnouncements(t *testing.T) announcements {
	t.Helper()
	recorder := testutil.NewEventRecorder()
	registry, previous := crud.NewServiceRegistry(), crud.DefaultRegistry()
	registry.SetOutbox(testutil.BusOutbox{Bus: recorder.Bus})
	crud.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	return announcements{recorder}
}

// want fails unless exactly these changes of a record type were told, each as
// what happened and the status the record moved to. It returns the last record.
func (a announcements) want(t *testing.T, entity string, changes ...string) map[string]any {
	t.Helper()
	var told []string
	var last map[string]any
	for _, event := range a.Events() {
		if event.Payload["entity_type"] != entity {
			continue
		}
		change, status := events.RecordChangeOf(event)
		told, last = append(told, strings.TrimSpace(change+" "+status)), event.Payload
	}
	if !slices.Equal(told, changes) {
		t.Fatalf("%s: told %q, want %q", entity, told, changes)
	}
	return last
}
