package finance

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteKeepsFiscalPeriodsOpen(t *testing.T) {
	if err := entitypolicy.PrepareGenericCreate("FiscalPeriod", map[string]any{"status": "open"}); err != nil {
		t.Fatalf("creating an open period: %v", err)
	}
	for _, status := range []string{"closed", "locked"} {
		if err := entitypolicy.PrepareGenericCreate("FiscalPeriod", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected a generic create as %s to fail", status)
		}
	}
	open := map[string]any{"status": "open"}
	if err := entitypolicy.PrepareGenericUpdate("FiscalPeriod", open, map[string]any{"status": "open"}); err != nil {
		t.Fatalf("echoing open: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("FiscalPeriod", open, map[string]any{"status": "closed"}); err == nil {
		t.Fatal("expected closing by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("FiscalPeriod", map[string]any{"status": "closed"}, map[string]any{"status": "open"}); err == nil {
		t.Fatal("expected reopening by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("FiscalPeriod", map[string]any{"status": "closed"}, map[string]any{"status": "locked"}); err == nil {
		t.Fatal("expected locking by a direct update to fail")
	}
	if err := entitypolicy.CheckGenericDelete("FiscalPeriod", map[string]any{"status": "locked"}); err == nil {
		t.Fatal("expected a locked period to be kept")
	}
}
