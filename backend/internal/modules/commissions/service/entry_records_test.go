package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type answeringOutbox struct{ answer error }

func (o answeringOutbox) Enqueue(context.Context, events.Event) error { return o.answer }

// A commission a rule of the company refuses is not earned, and asking again
// changes nothing. A rule that cannot be asked holds the sale back until it can.
func TestBookEntryTellsARefusalFromAFailure(t *testing.T) {
	previous := crud.DefaultRegistry()
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	for name, tc := range map[string]struct {
		answer        error
		booked, fails bool
	}{
		"nobody objects":             {nil, true, false},
		"a rule refuses it":          {apperr.Validation("The owner says no."), false, false},
		"the rule cannot be asked":   {apperr.ServiceUnavailable("the rule cannot be asked"), false, true},
		"the event cannot be stored": {context.DeadlineExceeded, false, true},
	} {
		registry := crud.NewServiceRegistry()
		registry.SetOutbox(answeringOutbox{tc.answer})
		crud.SetDefaultRegistryForTest(registry)
		booked, err := testService(newFakeCRUD()).bookEntry(scopedCtx("mgr"), map[string]any{"employee_id": "emp-2", "commission_amount": 10.0})
		if (booked != nil) != tc.booked || (err != nil) != tc.fails {
			t.Errorf("%s: booked %v, error %v", name, booked, err)
		}
	}
}
