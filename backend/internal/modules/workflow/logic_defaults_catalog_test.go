package workflow

import (
	"testing"

	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	logicdefaults "github.com/LinearBits/linear-erp/internal/modules/workflow/logic_defaults"
)

func TestExtendedLogicCatalog_AllKeysHavePlatformDefaults(t *testing.T) {
	for _, entry := range workflowcatalog.ExtendedLogicCatalog() {
		jdm, ok := logicdefaults.PlatformDefaultTableJDM(entry.Key)
		if !ok || len(jdm) == 0 {
			t.Fatalf("missing platform JDM for extended catalog key %q", entry.Key)
		}
	}
}

func TestLogicCatalog_AllPrimaryKeysHavePlatformDefaults(t *testing.T) {
	extended := make(map[string]struct{})
	for _, e := range workflowcatalog.ExtendedLogicCatalog() {
		extended[e.Key] = struct{}{}
	}
	for _, entry := range LogicCatalog() {
		if _, ok := extended[entry.Key]; ok {
			continue
		}
		jdm, ok := logicdefaults.PlatformDefaultTableJDM(entry.Key)
		if !ok || len(jdm) == 0 {
			t.Fatalf("missing platform JDM for primary catalog key %q", entry.Key)
		}
	}
}

func TestRunLogicGoldenFixtures_ExtendedKeys(t *testing.T) {
	s := newUnitService()
	for _, entry := range workflowcatalog.ExtendedLogicCatalog() {
		if err := s.runLogicGoldenFixtures(t.Context(), entry.Key, embeddedLogicBundle(entry.Key)); err != nil {
			t.Fatalf("%s: %v", entry.Key, err)
		}
	}
}
