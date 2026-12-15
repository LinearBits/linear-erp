package erp

import (
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/internal/frontendtest"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
)

// TestTriggerSamples_CoverEveryKnownEvent: a workflow on any ERP event can be
// test-run with a sample of that event, and no sample names an event that
// cannot fire.
func TestTriggerSamples_CoverEveryKnownEvent(t *testing.T) {
	samples := frontendtest.TriggerSamples(t)
	for event := range KnownEvents {
		if len(samples[event]) == 0 {
			t.Errorf("%s: no sample trigger event", event)
		}
	}
	for event, list := range samples {
		erpEvent := KnownEvents[event]
		seen := map[string]bool{}
		for _, sample := range list {
			where := event + "/" + sample.ID
			if sample.ID == "" || seen[sample.ID] || sample.Label == "" {
				t.Errorf("%s: a sample needs a unique id and a label", where)
			}
			seen[sample.ID] = true
			if !erpEvent {
				if sample.Trigger.Kind == "erp_event" {
					t.Errorf("%s: %s is not an ERP event a workflow can start on", where, event)
				}
				continue
			}
			if sample.Trigger.Kind != "erp_event" || sample.Trigger.EventType != event {
				t.Errorf("%s: an ERP sample must be kind erp_event for its own event, got %q %q", where, sample.Trigger.Kind, sample.Trigger.EventType)
			}
			if len(sample.Trigger.Payload) == 0 {
				t.Errorf("%s: empty payload", where)
			}
			// A real event loses these fields before a workflow sees it
			// (redact.EventPayload); a sample offering one would be a field
			// no live run has.
			if clean := redact.EventPayload(sample.Trigger.Payload); !reflect.DeepEqual(clean, sample.Trigger.Payload) {
				t.Errorf("%s: the sample carries fields a workflow never receives: %v, want %v", where, sample.Trigger.Payload, clean)
			}
		}
	}
}
