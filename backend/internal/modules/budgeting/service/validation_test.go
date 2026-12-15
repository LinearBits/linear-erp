package service

import (
	"context"
	"testing"
)

func validBudgetLine() map[string]any {
	return map[string]any{
		"name":         "Marketing",
		"budget_id":    "b1",
		"account_id":   "acc-6100",
		"amount":       float64(5000),
		"period_start": "2026-01-01",
		"period_end":   "2026-12-31",
	}
}

func TestNormalizeBudgetLineCreate(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name    string
		mutate  func(map[string]any)
		wantErr bool
	}{
		{name: "valid", mutate: func(map[string]any) {}},
		{name: "explicit draft", mutate: func(d map[string]any) { d["status"] = "Draft" }},
		{name: "cannot start approved", mutate: func(d map[string]any) { d["status"] = "approved" }, wantErr: true},
		{name: "cannot start locked", mutate: func(d map[string]any) { d["status"] = "locked" }, wantErr: true},
		{name: "missing name", mutate: func(d map[string]any) { delete(d, "name") }, wantErr: true},
		{name: "missing budget", mutate: func(d map[string]any) { delete(d, "budget_id") }, wantErr: true},
		{name: "missing account", mutate: func(d map[string]any) { d["account_id"] = " " }, wantErr: true},
		{name: "missing period start", mutate: func(d map[string]any) { delete(d, "period_start") }, wantErr: true},
		{name: "missing period end", mutate: func(d map[string]any) { delete(d, "period_end") }, wantErr: true},
		{name: "period reversed", mutate: func(d map[string]any) { d["period_end"] = "2025-12-31" }, wantErr: true},
		{name: "missing amount", mutate: func(d map[string]any) { delete(d, "amount") }, wantErr: true},
		{name: "negative amount", mutate: func(d map[string]any) { d["amount"] = float64(-50) }, wantErr: true},
		{name: "non-numeric amount", mutate: func(d map[string]any) { d["amount"] = "lots" }, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := validBudgetLine()
			tc.mutate(data)
			err := NormalizeBudgetLineCreate(ctx, data)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if err == nil && data["status"] != "draft" {
				t.Fatalf("status = %v, want draft", data["status"])
			}
		})
	}

	t.Run("currency left to the base-currency default", func(t *testing.T) {
		data := validBudgetLine()
		if err := NormalizeBudgetLineCreate(ctx, data); err != nil {
			t.Fatal(err)
		}
		if _, ok := data["currency"]; ok {
			t.Errorf("a missing currency must be left to the database, got %v", data["currency"])
		}
	})
}

func TestNormalizeBudgetLineUpdate(t *testing.T) {
	ctx := context.Background()

	t.Run("partial amount update", func(t *testing.T) {
		data := map[string]any{"amount": "2500.50", "currency": "eur"}
		if err := NormalizeBudgetLineUpdate(ctx, data); err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["amount"] != 2500.50 || data["currency"] != "EUR" {
			t.Fatalf("normalized = %v", data)
		}
		if _, ok := data["status"]; ok {
			t.Fatal("expected status not to be injected")
		}
	})

	t.Run("clearing a required field", func(t *testing.T) {
		if err := NormalizeBudgetLineUpdate(ctx, map[string]any{"account_id": ""}); err == nil {
			t.Fatal("expected clearing the account to fail")
		}
	})

	t.Run("validates supplied period date", func(t *testing.T) {
		if err := NormalizeBudgetLineUpdate(ctx, map[string]any{"period_start": "not-a-date"}); err == nil {
			t.Fatal("expected invalid period_start to fail")
		}
	})
}
