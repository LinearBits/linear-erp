package entitypolicy

import (
	"sync"
	"testing"
)

func TestDeleteStrategyFor_voidableNeverHardDeleted(t *testing.T) {
	Register("strategy_voidable", Behavior{TenantScoped: true, CompanyScoped: true, Voidable: true})
	if got := DeleteStrategyFor("strategy_voidable"); got != DeleteRejectVoid {
		t.Fatalf("voidable entity strategy = %v; want DeleteRejectVoid", got)
	}
	// A voidable entity that also happens to be soft-deletable must still be
	// protected as void-only (transactional integrity wins).
	Register("strategy_voidable_soft", Behavior{Voidable: true, SoftDeletable: true})
	if got := DeleteStrategyFor("strategy_voidable_soft"); got != DeleteRejectVoid {
		t.Fatalf("voidable+soft strategy = %v; want DeleteRejectVoid", got)
	}
}

func TestDeleteStrategyFor_archivableOnlyRedirectsToArchive(t *testing.T) {
	Register("strategy_archivable", Behavior{TenantScoped: true, CompanyScoped: true, Archivable: true})
	if got := DeleteStrategyFor("strategy_archivable"); got != DeleteRejectArchive {
		t.Fatalf("archivable-only entity strategy = %v; want DeleteRejectArchive", got)
	}
}

func TestDeleteStrategyFor_softAndHard(t *testing.T) {
	Register("strategy_soft", Behavior{SoftDeletable: true})
	if got := DeleteStrategyFor("strategy_soft"); got != DeleteSoft {
		t.Fatalf("soft-deletable strategy = %v; want DeleteSoft", got)
	}
	// Unknown/plain entity: hard delete is permitted.
	if got := DeleteStrategyFor("strategy_unknown_plain_entity"); got != DeleteHard {
		t.Fatalf("plain entity strategy = %v; want DeleteHard", got)
	}
}

func TestGetBehavior_unknownDefaultsToTenantAndCompanyScoped(t *testing.T) {
	t.Parallel()
	b := GetBehavior("unknownentity")
	if !b.TenantScoped || !b.CompanyScoped {
		t.Fatalf("unknown entity behavior = %#v; want TenantScoped && CompanyScoped", b)
	}
	if b.Voidable || b.Archivable || b.SoftDeletable || b.Global {
		t.Fatalf("unknown entity should not carry lifecycle traits: %#v", b)
	}
}

// TestRegisterGetBehavior_concurrent exercises the RWMutex under -race.
func TestRegisterGetBehavior_concurrent(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); Register("race_entity", Behavior{TenantScoped: true}) }()
		go func() { defer wg.Done(); _ = GetBehavior("race_entity") }()
	}
	wg.Wait()
}
