package workflow

import "testing"

func TestRunLogicGoldenFixtures_PromotionsStackPolicy(t *testing.T) {
	s := newUnitService()
	if err := s.runLogicGoldenFixtures(t.Context(), "promotions.stack_policy", embeddedLogicBundle("promotions.stack_policy")); err != nil {
		t.Fatal(err)
	}
}

func TestListPlatformLogicCatalog(t *testing.T) {
	s := newUnitService()
	entries := s.ListPlatformLogicCatalog(t.Context())
	if len(entries) < 3 {
		t.Fatalf("expected at least 3 catalog entries, got %d", len(entries))
	}
	if entries[0].Source != logicSourcePlatform {
		t.Fatalf("expected platform source on catalog row")
	}
}
