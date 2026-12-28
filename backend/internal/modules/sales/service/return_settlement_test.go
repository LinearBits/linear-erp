package service

import (
	"errors"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// A clerk who settles a return request has no credit note on screen: the
// refusal says who can settle it, and still names the rule that asks for them.
func TestManagerHasTo_SaysItOfTheStepOnScreen(t *testing.T) {
	asks := apperr.Validation("This credit note needs a supervisor: over 50" + draftAdvice).
		WithDetails(map[string]any{"rule": "finance.credit_note_policy"})
	var said *apperr.AppError
	if !errors.As(managerHasTo("settle this return request", asks), &said) {
		t.Fatal("the refusal is gone")
	}
	details, _ := said.Details.(map[string]any)
	if said.Message != "This credit note needs a supervisor: over 50. Ask a manager to settle this return request" ||
		said.Status != asks.Status || details["rule"] != "finance.credit_note_policy" {
		t.Errorf("told %+v", said)
	}
	for _, other := range []error{apperr.Validation("This invoice is already credited"), errors.New("no database")} {
		if got := managerHasTo("settle this return request", other); !errors.Is(got, other) {
			t.Errorf("%v became %v", other, got)
		}
	}
}
