package seed

import (
	"fmt"
	"strings"
	"testing"
)

func TestGiftCardSeedContractChecksPINScopeAndLedgerBalance(t *testing.T) {
	root := t.TempDir()
	writeScopedSeedFile(t, root, giftCardsCRMFile, `[
		{"id":"card-1","tenant_id":"tenant-1","company_id":"company-1","card_number":"GC-1","currency":"EGP","status":"ACTIVE","initial_balance":25,"balance":25}
	]`)
	writeScopedSeedFile(t, root, giftCardLedgersFile, `[
		{"id":"issue-1","tenant_id":"tenant-1","company_id":"company-1","gift_card_id":"card-1","transaction_type":"ISSUE","amount":25,"balance_after":25,"created_at":"2026-01-01T00:00:00Z"}
	]`)
	hash := "$2a$" + strings.Repeat("x", 56)
	writeScopedSeedFile(t, root, giftCardPinsFile, fmt.Sprintf(`[
		{"gift_card_id":"card-1","tenant_id":"tenant-1","company_id":"company-1","pin_hash":%q}
	]`, hash))
	if err := validateGiftCardSeedContract(root, "development"); err != nil {
		t.Fatalf("valid card seed: %v", err)
	}
	writeScopedSeedFile(t, root, giftCardLedgersFile, `[
		{"id":"issue-1","tenant_id":"tenant-1","company_id":"company-1","gift_card_id":"card-1","transaction_type":"ISSUE","amount":25,"balance_after":20,"created_at":"2026-01-01T00:00:00Z"}
	]`)
	if err := validateGiftCardSeedContract(root, "development"); err == nil || !strings.Contains(err.Error(), "broken balance_after") {
		t.Fatalf("expected ledger continuity failure, got %v", err)
	}
	writeScopedSeedFile(t, root, giftCardLedgersFile, `[
		{"id":"issue-1","tenant_id":"tenant-1","company_id":"company-1","gift_card_id":"card-1","transaction_type":"ISSUE","amount":25,"balance_after":25,"created_at":"2026-01-01T00:00:00Z"}
	]`)
	writeScopedSeedFile(t, root, giftCardPinsFile, fmt.Sprintf(`[
		{"gift_card_id":"card-1","tenant_id":"tenant-1","company_id":"company-2","pin_hash":%q}
	]`, hash))
	if err := validateGiftCardSeedContract(root, "development"); err == nil || !strings.Contains(err.Error(), "same company") {
		t.Fatalf("expected PIN scope failure, got %v", err)
	}
}
