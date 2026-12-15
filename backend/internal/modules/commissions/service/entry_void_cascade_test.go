package service

import (
	"testing"

	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
)

// Voiding a sale entry by hand voids the return clawbacks taken from it, and
// reverses an approved one's accrual, so none is deducted later.
func TestVoidSaleEntryVoidsItsReturnClawbacks(t *testing.T) {
	f := newFakeCRUD()
	f.rows["Employee"] = employees()
	sale := scopedEntry("e1", "sale", "approved", 100, map[string]any{"approved_at": "2026-09-24T10:00:00Z"})
	pending := scopedEntry("c1", "return_clawback", "pending", -20, map[string]any{"source_entry_id": "e1", "return_id": "r1"})
	approved := scopedEntry("c2", "return_clawback", "approved", -30, map[string]any{"source_entry_id": "e1", "return_id": "r2"})
	other := scopedEntry("c3", "return_clawback", "pending", -5, map[string]any{"source_entry_id": "e9", "return_id": "r3"})
	f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{sale, pending, approved, other}
	fin := &fakeFinance{}
	out, err := actionService(f, fin, true).VoidCommissionEntries(scopedCtx("mgr"), VoidCommissionEntriesInput{IDs: []string{"e1"}, Reason: "wrong rep"})
	if err != nil || !out.Results[0].OK {
		t.Fatalf("void = %+v, %v", out, err)
	}
	for _, row := range []map[string]any{sale, pending, approved} {
		if row["status"] != "voided" {
			t.Fatalf("entry %v status = %v, want voided", row["id"], row["status"])
		}
	}
	if other["status"] != "pending" {
		t.Fatalf("another entry's clawback was voided: %v", other)
	}
	keys := map[string]bool{}
	for _, j := range fin.posted {
		keys[j.DedupeKey] = true
	}
	if len(fin.posted) != 2 || !keys["commission-void:c2"] || !keys["commission-void:e1"] {
		t.Fatalf("journals = %+v, want the sale's and the approved clawback's reversals", fin.posted)
	}
}

// A paid clawback is money already taken: the sale entry is not voided.
func TestVoidSaleEntryRefusedWhenAClawbackIsPaid(t *testing.T) {
	f := newFakeCRUD()
	f.rows["Employee"] = employees()
	sale := scopedEntry("e1", "sale", "approved", 100, map[string]any{"approved_at": "2026-09-24T10:00:00Z"})
	paid := scopedEntry("c1", "return_clawback", "paid", -20, map[string]any{"source_entry_id": "e1", "return_id": "r1"})
	f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{sale, paid}
	fin := &fakeFinance{}
	out, err := actionService(f, fin, true).VoidCommissionEntries(scopedCtx("mgr"), VoidCommissionEntriesInput{IDs: []string{"e1"}, Reason: "wrong rep"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Results[0].OK || sale["status"] != "approved" || len(fin.posted) != 0 {
		t.Fatalf("void = %+v, sale %v, journals %d; want refused", out.Results[0], sale["status"], len(fin.posted))
	}
}
