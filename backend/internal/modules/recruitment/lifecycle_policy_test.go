package recruitment_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteKeepsHiringOnTheAction(t *testing.T) {
	if err := entitypolicy.PrepareGenericCreate("JobApplication", map[string]any{"status": "applied"}); err != nil {
		t.Fatalf("creating an application: %v", err)
	}
	for _, status := range []string{"screening", "interview", "offer", "rejected", "hired"} {
		if err := entitypolicy.PrepareGenericCreate("JobApplication", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected a generic create as %s to fail", status)
		}
	}
	applied := map[string]any{"status": "applied"}
	if err := entitypolicy.PrepareGenericUpdate("JobApplication", applied, map[string]any{"status": "interview"}); err != nil {
		t.Fatalf("moving an application along the pipeline: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("JobApplication", map[string]any{"status": "offer"}, map[string]any{"status": "hired"}); err == nil {
		t.Fatal("expected hiring by a direct update to fail")
	}
	if err := entitypolicy.CheckGenericDelete("JobApplication", map[string]any{"status": "hired"}); err == nil {
		t.Fatal("expected a hired application to be kept")
	}
}

func TestGenericWriteKeepsJobPostingStatusesStored(t *testing.T) {
	if err := entitypolicy.PrepareGenericCreate("JobPosting", map[string]any{"name": "Cashier"}); err != nil {
		t.Fatalf("creating a posting without a status: %v", err)
	}
	for _, status := range []string{"draft", "active", "inactive"} {
		if err := entitypolicy.PrepareGenericCreate("JobPosting", map[string]any{"status": status}); err != nil {
			t.Fatalf("creating a %s posting: %v", status, err)
		}
	}
	for _, status := range []string{"open", "closed", "published"} {
		if err := entitypolicy.PrepareGenericCreate("JobPosting", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected a posting created as %s to fail", status)
		}
		if err := entitypolicy.PrepareGenericUpdate("JobPosting", map[string]any{"status": "draft"}, map[string]any{"status": status}); err == nil {
			t.Fatalf("expected moving a posting to %s to fail", status)
		}
	}
}
