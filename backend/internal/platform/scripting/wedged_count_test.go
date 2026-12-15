package scripting

import (
	"context"
	"errors"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

// A script stopped by its time limit is interrupted and returns: it is not a
// leaked goroutine. Every timeout used to be counted, and logged, as "wedged".
func TestTimeoutOfAnInterruptibleScriptIsNotCountedAsWedged(t *testing.T) {
	before := testutil.ToFloat64(scriptExecutionsWedged)
	_, err := NewJSExecutor().RunWithTimeoutMs(context.Background(), "while (true) {}", map[string]any{}, 50)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
	if after := testutil.ToFloat64(scriptExecutionsWedged); after != before {
		t.Fatalf("wedged executions went from %v to %v for a script the interrupt stopped", before, after)
	}
}
