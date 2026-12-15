package erp

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// readBackFails serves the first read of a record (the visibility check) and
// fails every later one.
type readBackFails struct {
	stubCRUD
	reads int
}

func (r *readBackFails) Get(context.Context, string, string) (map[string]any, error) {
	r.reads++
	if r.reads > 1 {
		return nil, errors.New("connection reset")
	}
	return map[string]any{"id": "e1"}, nil
}

// A failure before the action runs wrote nothing and may be retried; one that
// comes after the ERP function went through must not be, or a retry would
// approve (or post, or reimburse) the record a second time.
func TestRecordActionSaysWhetherItsFailureWroteAnything(t *testing.T) {
	inputs := map[string]any{"entityType": "Expense", "entityId": "e1", "action": "approve"}

	refused := runRecordAction(t, nodes.Env{CRUD: &stubCRUD{}, Functions: &stubFunctions{err: errors.New("needs expense:approve")}}, inputs)
	if refused.Error == "" || !refused.NotDelivered {
		t.Fatalf("a refused action wrote nothing: error=%q notDelivered=%v", refused.Error, refused.NotDelivered)
	}

	fn := &stubFunctions{results: map[string]any{"approveExpense": map[string]any{}}}
	performed := runRecordAction(t, nodes.Env{CRUD: &readBackFails{}, Functions: fn}, inputs)
	if performed.Error == "" || performed.NotDelivered || len(fn.calls) != 1 {
		t.Fatalf("an action that went through may not be repeated: error=%q notDelivered=%v calls=%v", performed.Error, performed.NotDelivered, fn.calls)
	}
}
