package plugincaps_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestPOSHoldReference(t *testing.T) {
	if got := plugincaps.POSHoldReference("s1", "2"); got != "s1#2" {
		t.Fatalf("tab reference = %q", got)
	}
	if got := plugincaps.POSHoldReference("s1", ""); got != "s1" {
		t.Fatalf("session reference = %q", got)
	}
	if got := plugincaps.POSHoldReference("", "2"); got != "" {
		t.Fatalf("no session = %q", got)
	}
	for ref, want := range map[string]string{"s1#2": "s1", "s1": "s1", "": ""} {
		if got := plugincaps.POSHoldSession(ref); got != want {
			t.Fatalf("POSHoldSession(%q) = %q, want %q", ref, got, want)
		}
	}
}
