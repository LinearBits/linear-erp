package service

import (
	"context"
	"testing"
)

func TestCustomerSegmentSaveDropsMetrics(t *testing.T) {
	data := map[string]any{
		"name":                "  High Value  ",
		"code":                "high value",
		"customer_count":      40,
		"avg_ltv":             1200.0,
		"avg_order_frequency": 3.0,
	}
	if err := normalizeCustomerSegmentCreate(context.Background(), data); err != nil {
		t.Fatal(err)
	}
	if data["name"] != "High Value" || data["code"] != "HIGH_VALUE" || data["status"] != "active" {
		t.Fatalf("normalized = %#v", data)
	}
	for _, field := range segmentMetricFields {
		if _, ok := data[field]; ok {
			t.Fatalf("%s was kept", field)
		}
	}
	off := map[string]any{"name": "At Risk", "code": "AT_RISK", "status": "inactive"}
	if err := normalizeCustomerSegmentCreate(context.Background(), off); err != nil {
		t.Fatal(err)
	}
	if off["status"] != "inactive" {
		t.Fatalf("status = %#v", off["status"])
	}
	if err := normalizeCustomerSegmentCreate(context.Background(), map[string]any{"name": "X", "code": "X", "status": "draft"}); err == nil {
		t.Fatal("draft is not a segment status")
	}
	renamed := map[string]any{"name": "  Loyal  ", "customer_count": 9}
	if err := normalizeCustomerSegmentUpdate(context.Background(), "s1", renamed); err != nil {
		t.Fatal(err)
	}
	if renamed["name"] != "Loyal" {
		t.Fatalf("name = %#v", renamed["name"])
	}
	if _, ok := renamed["customer_count"]; ok {
		t.Fatal("an update must not set the customer count")
	}
	if _, ok := renamed["status"]; ok {
		t.Fatal("an update that omits status must leave it")
	}
}
