package service

import (
	"context"
	"testing"

	rmatypes "github.com/LinearBits/linear-erp/internal/modules/rma/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// A decided request keeps the lines it was decided on: none added, removed,
// moved in or re-quantified; the inspection fields stay editable.
func TestRmaItemGuardFreezesLinesOfDecidedRequests(t *testing.T) {
	ctx := context.Background()
	deps, repo := depstest.Stored(t, rmatypes.EntityRmaRequest,
		map[string]any{"id": "rma-draft", "reason": "Defective", "status": "draft"},
		map[string]any{"id": "rma-submitted", "reason": "Defective", "status": "submitted"},
		map[string]any{"id": "rma-approved", "reason": "Defective", "status": "approved"},
		map[string]any{"id": "rma-rejected", "reason": "Defective", "status": "rejected"},
	)
	line := func(id, request string) map[string]any {
		return map[string]any{"id": id, "rma_request_id": request, "product_id": "p1", "quantity": 1.0, "unit_price": 10.0, "line_total": 10.0}
	}
	repo.Seed(rmatypes.EntityRmaItem, line("i-draft", "rma-draft"), line("i-approved", "rma-approved"), line("i-rejected", "rma-rejected"))
	svc := New(deps)
	with := func(base map[string]any, k string, v any) map[string]any {
		out := map[string]any{k: v}
		for key, val := range base {
			if key != k {
				out[key] = val
			}
		}
		return out
	}

	for _, request := range []string{"rma-draft", "rma-submitted"} {
		if err := svc.guardItemCreate(ctx, line("new", request)); err != nil {
			t.Fatalf("adding a line to %s: %v", request, err)
		}
	}
	for _, request := range []string{"rma-approved", "rma-rejected"} {
		if err := svc.guardItemCreate(ctx, line("new", request)); !apperr.IsConflict(err) {
			t.Fatalf("adding a line to %s = %v, want conflict", request, err)
		}
	}
	if err := svc.guardItemCreate(ctx, line("new", "rma-missing")); !apperr.IsBadRequest(err) {
		t.Fatalf("adding a line to an unknown request = %v, want validation error", err)
	}

	if err := svc.guardItemUpdate(ctx, "i-draft", with(line("i-draft", "rma-draft"), "quantity", 5.0)); err != nil {
		t.Fatalf("changing a draft request's line: %v", err)
	}
	if err := svc.guardItemUpdate(ctx, "i-draft", line("i-draft", "rma-approved")); !apperr.IsConflict(err) {
		t.Fatalf("moving a line into an approved request = %v, want conflict", err)
	}
	for _, id := range []string{"i-approved", "i-rejected"} {
		stored := line(id, "rma-"+id[2:])
		if err := svc.guardItemUpdate(ctx, id, with(stored, "quantity", 50.0)); !apperr.IsConflict(err) {
			t.Fatalf("changing the quantity of %s = %v, want conflict", id, err)
		}
		if err := svc.guardItemUpdate(ctx, id, with(stored, "rma_request_id", "rma-draft")); !apperr.IsConflict(err) {
			t.Fatalf("moving %s to another request = %v, want conflict", id, err)
		}
		// The edit form resends every field; unchanged ones are no change.
		if err := svc.guardItemUpdate(ctx, id, with(with(stored, "quantity", "1"), "disposition", "scrap")); err != nil {
			t.Fatalf("recording the inspection of %s: %v", id, err)
		}
		if err := svc.guardItemDelete(ctx, id); !apperr.IsConflict(err) {
			t.Fatalf("deleting %s = %v, want conflict", id, err)
		}
	}
	if err := svc.guardItemDelete(ctx, "i-draft"); err != nil {
		t.Fatalf("deleting a draft request's line: %v", err)
	}
}

// The edit form sends only what changed: a new quantity alone, or a new unit
// price alone, is priced with the stored other one.
func TestRmaItemEditOfQuantityOrPriceAloneRepricesTheLine(t *testing.T) {
	ctx := context.Background()
	deps, repo := depstest.Stored(t, rmatypes.EntityRmaRequest,
		map[string]any{"id": "rma-draft", "reason": "Defective", "status": "draft"},
	)
	repo.Seed(rmatypes.EntityRmaItem, map[string]any{
		"id": "i-1", "rma_request_id": "rma-draft", "product_id": "p1", "quantity": 2.0, "unit_price": 7.5, "line_total": 15.0,
	})
	svc := New(deps)

	qty := map[string]any{"quantity": "4"}
	if err := svc.normalizeItemUpdate(ctx, "i-1", qty); err != nil {
		t.Fatalf("changing only the quantity: %v", err)
	}
	if qty["line_total"] != 30.0 {
		t.Fatalf("line total = %v, want 30", qty["line_total"])
	}

	price := map[string]any{"unit_price": 10.0}
	if err := svc.normalizeItemUpdate(ctx, "i-1", price); err != nil {
		t.Fatalf("changing only the unit price: %v", err)
	}
	if price["line_total"] != 20.0 {
		t.Fatalf("line total = %v, want 20", price["line_total"])
	}

	note := map[string]any{"description": "Scratched lid"}
	if err := svc.normalizeItemUpdate(ctx, "i-1", note); err != nil {
		t.Fatal(err)
	}
	if _, has := note["line_total"]; has {
		t.Fatalf("an edit that changes neither must not rewrite the total: %#v", note)
	}

	if err := svc.normalizeItemUpdate(ctx, "i-missing", map[string]any{"quantity": 1.0}); !apperr.IsNotFound(err) {
		t.Fatalf("an unknown line = %v, want not found", err)
	}
}
