package service

import (
	"context"
	"strings"
	"testing"
)

func TestClosedSessionExpectedCashUsesSavedCloseBalance(t *testing.T) {
	svc := &DefaultService{}
	got, err := svc.computeSessionExpectedCash(context.Background(), map[string]any{
		"id": "historical-session", "status": "closed", "expected_balance": "14294.98",
	})
	if err != nil || got != 14294.98 {
		t.Fatalf("saved close balance = %v, err = %v", got, err)
	}
	if _, err := svc.computeSessionExpectedCash(context.Background(), map[string]any{
		"id": "bad-session", "status": "closed", "expected_balance": "invalid",
	}); err == nil {
		t.Fatal("accepted an invalid saved expected balance")
	}
}

func TestScanSessionRowsCappedRejectsOverflow(t *testing.T) {
	for _, count := range []int{2, 3} {
		rows := []int{1, 2, 3}[:count]
		got, err := scanSessionRowsCapped(2, "Payment", func(limit, offset int32) ([]int, error) {
			if int(offset) >= len(rows) {
				return nil, nil
			}
			end := min(int(offset+limit), len(rows))
			return rows[offset:end], nil
		})
		if count == 2 && (err != nil || len(got) != 2) {
			t.Fatalf("exact cap: rows = %v, error = %v", got, err)
		}
		if count == 3 && (err == nil || !strings.Contains(err.Error(), "Payment rows exceed") || len(got) != 2) {
			t.Fatalf("overflow: rows = %v, error = %v", got, err)
		}
	}
}

func TestSaleIsRefundUsesExplicitSignals(t *testing.T) {
	if !saleIsRefund(map[string]any{"payment_method": "card-refund", "is_refund": true}) {
		t.Fatal("expected is_refund flag to classify refund")
	}
	if saleIsRefund(map[string]any{"payment_method": "card-refund", "total": 10}) {
		t.Fatal("card-refund without refund signals must not be classified as refund")
	}
}
