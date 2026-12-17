package workflow

import (
	"testing"

	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	logicdefaults "github.com/LinearBits/linear-erp/internal/modules/workflow/logic_defaults"
)

func TestLogicCatalog_HasExpectedPrimaryAndExtendedScope(t *testing.T) {
	const (
		expectedPrimary  = 13
		expectedExtended = 18
	)

	all := LogicCatalog()
	extended := workflowcatalog.ExtendedLogicCatalog()
	if len(extended) != expectedExtended {
		t.Fatalf("extended logic catalog count = %d, want %d", len(extended), expectedExtended)
	}
	if len(all)-len(extended) != expectedPrimary {
		t.Fatalf("primary logic catalog count = %d, want %d", len(all)-len(extended), expectedPrimary)
	}
	if len(all) != expectedPrimary+expectedExtended {
		t.Fatalf("logic catalog count = %d, want %d", len(all), expectedPrimary+expectedExtended)
	}

	seen := make(map[string]struct{}, len(all))
	for _, entry := range all {
		if entry.Key == "" {
			t.Fatal("logic catalog contains empty key")
		}
		if _, ok := seen[entry.Key]; ok {
			t.Fatalf("logic catalog contains duplicate key %q", entry.Key)
		}
		seen[entry.Key] = struct{}{}
	}
}

func TestLogicCatalog_AllKeysHavePlatformDefaults(t *testing.T) {
	for _, entry := range LogicCatalog() {
		jdm, ok := logicdefaults.PlatformDefaultTableJDM(entry.Key)
		if !ok || len(jdm) == 0 {
			t.Fatalf("missing platform JDM for catalog key %q", entry.Key)
		}
		rep := entry.Representation
		if rep == "hybrid" || rep == "graph" || rep == "process" {
			if _, ok := platformDefaultGraph(entry.Key); !ok {
				t.Fatalf("missing platform graph for hybrid/process key %q", entry.Key)
			}
		}
	}
}
