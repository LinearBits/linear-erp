package workflow

import (
	"errors"
	"strings"
	"testing"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// The skipped run of a tick that could not start quotes a refusal meant for a
// person and keeps a server failure to itself.
func TestUnstartedTickReason(t *testing.T) {
	at := time.Date(2026, 10, 12, 9, 0, 0, 0, time.UTC)
	refused := unstartedTickReason(at, apperr.Forbidden("workflow \"Weekly\" cannot run on its own: it has no owner."))
	if !strings.Contains(refused, "09:00 on Mon 12 Oct") || !strings.Contains(refused, "it has no owner. The schedule continues") {
		t.Fatalf("a refusal is quoted once, as a sentence: %q", refused)
	}
	failed := unstartedTickReason(at, errors.New("pq: connection refused 10.0.0.4"))
	if strings.Contains(failed, "10.0.0.4") || !strings.Contains(failed, "the server could not start it") {
		t.Fatalf("a server failure is not shown to the reader: %q", failed)
	}
}
