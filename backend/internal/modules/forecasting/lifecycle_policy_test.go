package forecasting_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteKeepsForecastModelsDraft(t *testing.T) {
	if err := entitypolicy.PrepareGenericCreate("ForecastModel", map[string]any{"status": "draft"}); err != nil {
		t.Fatalf("creating a draft: %v", err)
	}
	for _, status := range []string{"trained", "published"} {
		if err := entitypolicy.PrepareGenericCreate("ForecastModel", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected a generic create as %s to fail", status)
		}
	}
	draft := map[string]any{"status": "draft"}
	if err := entitypolicy.PrepareGenericUpdate("ForecastModel", draft, map[string]any{"status": "draft"}); err != nil {
		t.Fatalf("echoing draft: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("ForecastModel", draft, map[string]any{"status": "trained"}); err == nil {
		t.Fatal("expected training by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("ForecastModel", map[string]any{"status": "trained"}, map[string]any{"status": "published"}); err == nil {
		t.Fatal("expected publishing by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("ForecastModel", map[string]any{"status": "published"}, map[string]any{"status": "draft"}); err == nil {
		t.Fatal("expected a published model to stay published")
	}
}
