package timesheets_test

import (
	"testing"

	timesheetstypes "github.com/LinearBits/linear-erp/internal/modules/timesheets/types"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestGenericWriteKeepsTimesheetsDraft(t *testing.T) {
	if err := entitypolicy.PrepareGenericCreate("Timesheet", map[string]any{"status": "draft"}); err != nil {
		t.Fatalf("creating a draft: %v", err)
	}
	for _, status := range []string{"submitted", "approved", "rejected", "archived"} {
		if err := entitypolicy.PrepareGenericCreate("Timesheet", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected a generic create as %s to fail", status)
		}
	}
	if err := entitypolicy.PrepareGenericUpdate("Timesheet", map[string]any{"status": "rejected"}, map[string]any{"status": "draft"}); err == nil {
		t.Fatal("expected returning a rejected timesheet to draft to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("Timesheet", map[string]any{"status": "draft"}, map[string]any{"status": "submitted"}); err == nil {
		t.Fatal("expected submitting by a direct update to fail")
	}
}

// A timesheet entry is hours someone is paid for: it is removed by a guarded
// delete only. Archive, restore and void run no guard, and changed the hours
// of an approved timesheet after its review.
func TestTimesheetEntriesAreNeitherArchivableNorVoidable(t *testing.T) {
	for _, e := range timesheetstypes.PluginSpec().Entities {
		if e.Name != timesheetstypes.EntityTimesheetEntry {
			continue
		}
		if e.PolicyFlags&(pluginkit.FlagArchivable|pluginkit.FlagVoidable) != 0 || e.PolicyFlags&pluginkit.FlagStandardIsolation != pluginkit.FlagStandardIsolation {
			t.Fatalf("TimesheetEntry policy flags = %b, want tenant+company isolation only", e.PolicyFlags)
		}
		return
	}
	t.Fatal("TimesheetEntry is not in the plugin spec")
}
