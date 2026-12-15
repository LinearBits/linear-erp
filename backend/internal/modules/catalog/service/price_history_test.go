package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type publishedPriceEvent struct {
	eventType           events.Type
	companyID, entityID string
	payload             map[string]any
}

type priceEventRecorder struct{ events []publishedPriceEvent }

func (r *priceEventRecorder) PublishEventTx(_ context.Context, eventType events.Type, _, companyID, entityID string, payload map[string]any) error {
	r.events = append(r.events, publishedPriceEvent{eventType, companyID, entityID, payload})
	return nil
}

func TestRecordPriceChange(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	stored := map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "price": 10.0, "cost_price": "6"}

	for name, tc := range map[string]struct {
		patch  map[string]any
		record bool
	}{
		"no price fields":   {patch: map[string]any{"name": "Beans"}},
		"unchanged price":   {patch: map[string]any{"price": "10.00", "cost_price": 6}},
		"new selling price": {patch: map[string]any{"price": 12.5}, record: true},
		"new cost price":    {patch: map[string]any{"cost_price": 7}, record: true},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &stubCatalogEntityRepo{get: map[string]map[string]any{"Product": stored}, created: map[string]map[string]any{}}
			pub := &priceEventRecorder{}
			svc := &DefaultService{repo: repo, publish: pub}
			if err := svc.recordPriceChange(ctx, "p1", tc.patch); err != nil {
				t.Fatal(err)
			}
			row, ok := repo.created["PriceHistory"]
			if ok != tc.record {
				t.Fatalf("recorded = %v, want %v", ok, tc.record)
			}
			if published := len(pub.events) == 1; published != tc.record {
				t.Fatalf("published %v, want one event = %v", pub.events, tc.record)
			}
			if !tc.record {
				return
			}
			if ev := pub.events[0]; ev.eventType != events.ProductPriceChanged || ev.entityID != "p1" || ev.companyID != "c1" || ev.payload["old_price"] != 10.0 {
				t.Fatalf("unexpected price event %#v", ev)
			}
			if row["product_id"] != "p1" || row["company_id"] != "c1" || row["changed_by"] != "u1" || row["old_price"] != 10.0 || row["old_margin"] != 40.0 {
				t.Fatalf("unexpected history row %#v", row)
			}
		})
	}

	t.Run("margins", func(t *testing.T) {
		repo := &stubCatalogEntityRepo{get: map[string]map[string]any{"Product": stored}, created: map[string]map[string]any{}}
		svc := &DefaultService{repo: repo, publish: &priceEventRecorder{}}
		if err := svc.recordPriceChange(ctx, "p1", map[string]any{"price": 12.5, "cost_price": 7.5}); err != nil {
			t.Fatal(err)
		}
		row := repo.created["PriceHistory"]
		if row["new_price"] != 12.5 || row["new_cost_price"] != 7.5 || row["new_margin"] != 40.0 {
			t.Fatalf("unexpected history row %#v", row)
		}
	})
}

// A margin fits its numeric(14,4) column however far the cost is above the price.
func TestMarginPercentFitsItsColumn(t *testing.T) {
	if got := marginPercent(0.01, 2_000_000); got != -maxMarginPercent {
		t.Fatalf("margin = %v, want %v", got, -maxMarginPercent)
	}
	if got := marginPercent(20, 15); got != 25 {
		t.Fatalf("margin = %v, want 25", got)
	}
}
