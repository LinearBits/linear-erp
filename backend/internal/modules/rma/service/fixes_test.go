package service

import (
	"context"
	"strings"
	"testing"

	rmatypes "github.com/LinearBits/linear-erp/internal/modules/rma/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestEntityRmaItemPolicyFlagsIncludeStandardIsolationAndArchivable(t *testing.T) {
	spec := rmatypes.PluginSpec()
	for _, entity := range spec.Entities {
		if entity.Name != rmatypes.EntityRmaItem {
			continue
		}
		want := pluginkit.FlagStandardIsolation | pluginkit.FlagArchivable
		if entity.PolicyFlags != want {
			t.Fatalf("EntityRmaItem.PolicyFlags = %v, want %v", entity.PolicyFlags, want)
		}
		return
	}
	t.Fatal("EntityRmaItem not found in PluginSpec")
}

func TestNormalizeItemUpdate_ClearsSourceLineWhenProductOrVariantChanges(t *testing.T) {
	ctx := context.Background()
	deps, repo := depstest.Stored(t, rmatypes.EntityRmaRequest,
		map[string]any{"id": "rma-1", "reason": "Defective", "status": "draft"},
	)
	repo.Seed("Product", map[string]any{"id": "p1", "name": "Lamp", "sku": "L-1"})
	repo.Seed("Product", map[string]any{"id": "p2", "name": "Desk", "sku": "D-1"})
	repo.Seed(rmatypes.EntityRmaItem, map[string]any{
		"id": "i-1", "rma_request_id": "rma-1", "product_id": "p1", "product_variant_id": "v1",
		"quantity": 1.0, "unit_price": 10.0, "source_line": 2,
	})
	svc := New(deps)

	samePatch := map[string]any{"product_id": "p1", "product_variant_id": "v1", "condition": "damaged"}
	if err := svc.normalizeItemUpdate(ctx, "i-1", samePatch); err != nil {
		t.Fatal(err)
	}
	if _, exists := samePatch["source_line"]; exists {
		t.Fatalf("expected source_line untouched when product/variant unchanged: %#v", samePatch)
	}

	variantPatch := map[string]any{"product_variant_id": "v2"}
	if err := svc.normalizeItemUpdate(ctx, "i-1", variantPatch); err != nil {
		t.Fatal(err)
	}
	if val, exists := variantPatch["source_line"]; !exists || val != nil {
		t.Fatalf("expected source_line cleared in NormalizeUpdate patch on variant change: %#v", variantPatch)
	}

	prodPatch := map[string]any{"product_id": "p2"}
	if err := svc.normalizeItemUpdate(ctx, "i-1", prodPatch); err != nil {
		t.Fatal(err)
	}
	if val, exists := prodPatch["source_line"]; !exists || val != nil {
		t.Fatalf("expected source_line cleared in NormalizeUpdate patch on product change: %#v", prodPatch)
	}
}

func TestPlanSettlement_RejectsVariantMismatchAndInvalidSourceLine(t *testing.T) {
	doc := &plugincaps.ReturnDocument{
		Number: "INV-1",
		Lines:  []plugincaps.ReturnSourceLine{{Line: 0, ProductID: "lamp", VariantID: "red"}},
	}
	wrongVariant := map[string]any{
		"id": "i1", "product_id": "lamp", "product_variant_id": "blue",
		"source_line": 0, "quantity": 1.0,
		"received": []any{map[string]any{"quantity": 1, "condition": "new", "disposition": "restock"}},
	}
	if _, err := planSettlement([]map[string]any{wrongVariant}, doc, true); err == nil || !strings.Contains(err.Error(), "not matched") {
		t.Fatalf("expected variant mismatch error, got %v", err)
	}

	fractionalLine := map[string]any{
		"id": "i2", "product_id": "lamp",
		"source_line": 0.5, "quantity": 1.0,
		"received": []any{map[string]any{"quantity": 1, "condition": "new", "disposition": "restock"}},
	}
	if _, err := planSettlement([]map[string]any{fractionalLine}, doc, true); err == nil || !strings.Contains(err.Error(), "not matched") {
		t.Fatalf("expected non-integer source_line error, got %v", err)
	}
}

func TestRefuseStandingResult_BlocksReopenWhenReplacementOrderStandsWithoutCreditNote(t *testing.T) {
	ctx := context.Background()
	deps, repo := depstest.Stored(t, "SalesOrder",
		map[string]any{"id": "so-1", "status": "confirmed"},
		map[string]any{"id": "so-cancel", "status": "cancelled"},
	)
	_ = repo
	svc := New(deps)

	err := svc.refuseStandingResult(ctx, map[string]any{
		"replacement_order_id":     "so-1",
		"replacement_order_number": "SO-100",
	})
	if err == nil || !apperr.IsConflict(err) || !strings.Contains(err.Error(), "SO-100") {
		t.Fatalf("expected conflict for active replacement order without credit_note_id, got %v", err)
	}

	if err := svc.refuseStandingResult(ctx, map[string]any{
		"replacement_order_id":     "so-cancel",
		"replacement_order_number": "SO-101",
	}); err != nil {
		t.Fatalf("expected cancelled replacement order to allow reopen, got %v", err)
	}
}

func TestLessOpenRequests_IgnoresNegativeOrFractionalSourceLineSafely(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	deps, repo := depstest.Stored(t, rmatypes.EntityRmaRequest,
		map[string]any{"id": "rma-1", "tenant_id": "t1", "company_id": "c1", "sale_id": "sale-1", "status": "approved"},
	)
	repo.Seed(rmatypes.EntityRmaItem,
		map[string]any{"id": "i1", "tenant_id": "t1", "company_id": "c1", "rma_request_id": "rma-1", "source_line": -1, "quantity": 1.0},
		map[string]any{"id": "i2", "tenant_id": "t1", "company_id": "c1", "rma_request_id": "rma-1", "source_line": 0.5, "quantity": 1.0},
	)
	svc := New(deps)
	doc := &plugincaps.ReturnDocument{ReturnSource: plugincaps.ReturnSource{SaleID: "sale-1"}, Lines: []plugincaps.ReturnSourceLine{{Line: 0, Returnable: 2}}}
	if err := svc.lessOpenRequests(ctx, doc, ""); err != nil {
		t.Fatalf("lessOpenRequests returned error: %v", err)
	}
	if doc.Lines[0].Returnable != 2 {
		t.Fatalf("expected returnable untouched, got %v", doc.Lines[0].Returnable)
	}
}

func TestCheckReceivedParts_RejectsNegativeOrDuplicateBatch(t *testing.T) {
	item := returnedLine(0)
	if _, err := checkReceivedParts(item, []receivedPartInput{{
		Quantity: 1, Condition: "new", Disposition: "restock",
		Batches: []plugincaps.StockBatch{{BatchNumber: "B1", Quantity: -1}},
	}}); err == nil || !strings.Contains(err.Error(), "valid batch quantity") {
		t.Fatalf("expected negative batch quantity rejection, got %v", err)
	}
	if _, err := checkReceivedParts(item, []receivedPartInput{{
		Quantity: 2, Condition: "new", Disposition: "restock",
		Batches: []plugincaps.StockBatch{{BatchNumber: "B1", Quantity: 1}, {BatchNumber: "B1", Quantity: 1}},
	}}); err == nil || !strings.Contains(err.Error(), "listed twice") {
		t.Fatalf("expected duplicate batch rejection, got %v", err)
	}
}
