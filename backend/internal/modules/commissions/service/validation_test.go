package service

import (
	"context"
	"encoding/json"
	"testing"
)

func TestNormalizeCommissionRuleCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("valid rule fields", func(t *testing.T) {
		data := map[string]any{
			"name":            "Q2 Sales Bonus",
			"commission_type": "Percentage",
			"rate_percent":    float64(5.5),
			"status":          "Active",
		}
		err := NormalizeCommissionRuleCreate(ctx, data)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["status"] != "active" {
			t.Errorf("expected status to be active, got %v", data["status"])
		}
		if data["commission_type"] != "percentage" {
			t.Errorf("expected commission_type to be percentage, got %v", data["commission_type"])
		}
	})

	t.Run("missing rule name", func(t *testing.T) {
		data := map[string]any{
			"commission_type": "percentage",
		}
		err := NormalizeCommissionRuleCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("invalid commission type", func(t *testing.T) {
		data := map[string]any{
			"name":            "Rule",
			"commission_type": "unknown",
		}
		err := NormalizeCommissionRuleCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("negative rate percent", func(t *testing.T) {
		data := map[string]any{
			"name":         "Rule",
			"rate_percent": float64(-1.5),
		}
		err := NormalizeCommissionRuleCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("invalid rate percent format", func(t *testing.T) {
		data := map[string]any{
			"name":         "Rule",
			"rate_percent": "not-a-number",
		}
		err := NormalizeCommissionRuleCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error for invalid rate_percent format, got nil")
		}
	})

	t.Run("invalid status", func(t *testing.T) {
		data := map[string]any{
			"name":   "Rule",
			"status": "pending",
		}
		err := NormalizeCommissionRuleCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("defaults type and status", func(t *testing.T) {
		data := map[string]any{"name": " Rule ", "rate_percent": json.Number("12.5")}
		if err := NormalizeCommissionRuleCreate(ctx, data); err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["name"] != "Rule" || data["commission_type"] != "percentage" || data["rate_percent"] != 12.5 || data["status"] != "draft" {
			t.Fatalf("unexpected normalization: %+v", data)
		}
	})

	t.Run("fixed amount allows rate over one hundred", func(t *testing.T) {
		data := map[string]any{"name": "Rule", "commission_type": "fixed_amount", "rate_percent": 150}
		if err := NormalizeCommissionRuleCreate(ctx, data); err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["rate_percent"] != 150.0 {
			t.Fatalf("unexpected rate: %+v", data)
		}
	})

	t.Run("percentage rate over one hundred fails", func(t *testing.T) {
		data := map[string]any{"name": "Rule", "commission_type": "percentage", "rate_percent": 150}
		if err := NormalizeCommissionRuleCreate(ctx, data); err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	// Every sale is a till sale: a rule names POS or no channel at all.
	t.Run("sales channel is pos or any", func(t *testing.T) {
		for raw, want := range map[string]string{" POS ": "pos", "": "", "Any": "", "all": ""} {
			data := map[string]any{"name": "Rule", "sales_channel": raw}
			if err := NormalizeCommissionRuleCreate(ctx, data); err != nil || data["sales_channel"] != want {
				t.Fatalf("channel %q: err = %v, stored %q, want %q", raw, err, data["sales_channel"], want)
			}
		}
		for _, channel := range []string{"online", "sales_order", "web"} {
			if err := NormalizeCommissionRuleCreate(ctx, map[string]any{"name": "Rule", "sales_channel": channel}); err == nil {
				t.Fatalf("a rule for %q, which no sale is recorded in, was accepted", channel)
			}
		}
	})
}

func TestNormalizeCommissionRulePatchChecksTheChannelItSets(t *testing.T) {
	ctx := context.Background()
	if err := NormalizeCommissionRulePatch(ctx, map[string]any{"sales_channel": "online"}); err == nil {
		t.Fatal("moving a rule to a channel no sale is recorded in was accepted")
	}
	data := map[string]any{"sales_channel": "POS"}
	if err := NormalizeCommissionRulePatch(ctx, data); err != nil || data["sales_channel"] != "pos" {
		t.Fatalf("patch = %+v, err = %v", data, err)
	}
	// The merged document a stored "online" rule is checked as on any edit.
	if err := NormalizeCommissionRuleUpdate(ctx, map[string]any{"name": "Web rule", "sales_channel": "online"}); err != nil {
		t.Fatalf("a rule saved with another channel must still save other changes: %v", err)
	}
}

func TestNormalizeCommissionRuleUpdate(t *testing.T) {
	ctx := context.Background()

	data := map[string]any{"status": "Inactive", "rate_percent": "7.5"}
	err := NormalizeCommissionRuleUpdate(ctx, data)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if data["status"] != "inactive" {
		t.Fatalf("expected inactive status, got %v", data["status"])
	}
	if data["rate_percent"] != 7.5 {
		t.Fatalf("expected rate_percent normalized, got %T:%v", data["rate_percent"], data["rate_percent"])
	}
	if _, ok := data["commission_type"]; ok {
		t.Fatal("expected commission_type not to be injected")
	}

	for name, tc := range map[string]struct {
		data    map[string]any
		wantErr bool
		check   func(t *testing.T, data map[string]any)
	}{
		"trim name": {data: map[string]any{"name": " Rule "}, check: func(t *testing.T, data map[string]any) {
			if data["name"] != "Rule" {
				t.Fatalf("unexpected name: %+v", data)
			}
		}},
		"empty name": {data: map[string]any{"name": " "}, wantErr: true},
		"empty type": {data: map[string]any{"commission_type": " "}, wantErr: true},
		"bad type":   {data: map[string]any{"commission_type": "bad"}, wantErr: true},
		"blank rate": {data: map[string]any{"rate_percent": " "}, check: func(t *testing.T, data map[string]any) {
			if _, ok := data["rate_percent"]; ok {
				t.Fatalf("expected blank rate removal: %+v", data)
			}
		}},
		"bad rate":                 {data: map[string]any{"rate_percent": []string{"x"}}, wantErr: true},
		"negative rate":            {data: map[string]any{"rate_percent": -1}, wantErr: true},
		"over percentage":          {data: map[string]any{"commission_type": "percentage", "rate_percent": 101}, wantErr: true},
		"empty status":             {data: map[string]any{"status": " "}, wantErr: true},
		"bad status":               {data: map[string]any{"status": "pending"}, wantErr: true},
		"pos channel with earn_on": {data: map[string]any{"sales_channel": "pos", "earn_on": "paid"}, wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			err := NormalizeCommissionRuleUpdate(ctx, tc.data)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if tc.check != nil {
				tc.check(t, tc.data)
			}
		})
	}
}

func TestNormalizeCommissionEntryCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("valid entry fields", func(t *testing.T) {
		data := map[string]any{
			"employee_id":       "emp-123",
			"commission_amount": float64(120.5),
			"status":            "Pending",
		}
		err := NormalizeCommissionEntryCreate(ctx, data)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["status"] != "pending" {
			t.Errorf("expected status to be pending, got %v", data["status"])
		}
	})

	t.Run("missing required fields - employee_id", func(t *testing.T) {
		data := map[string]any{
			"commission_amount": float64(10),
		}
		err := NormalizeCommissionEntryCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error for missing employee_id, got nil")
		}
	})

	t.Run("missing required fields - commission_amount", func(t *testing.T) {
		data := map[string]any{
			"employee_id": "emp-123",
		}
		err := NormalizeCommissionEntryCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error for missing commission_amount, got nil")
		}
	})

	t.Run("invalid commission amount format", func(t *testing.T) {
		data := map[string]any{
			"employee_id":       "emp-123",
			"commission_amount": "not-a-number",
		}
		err := NormalizeCommissionEntryCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error for invalid commission_amount format, got nil")
		}
	})

	// A negative manual adjustment takes back commission paid in error.
	t.Run("negative commission amount", func(t *testing.T) {
		data := map[string]any{
			"employee_id":       "emp-123",
			"commission_amount": float64(-5.2),
		}
		if err := NormalizeCommissionEntryCreate(ctx, data); err != nil || data["commission_amount"] != -5.2 {
			t.Fatalf("negative adjustment: %+v, err = %v", data, err)
		}
	})

	t.Run("zero commission amount", func(t *testing.T) {
		data := map[string]any{"employee_id": "emp-123", "commission_amount": "0"}
		if err := NormalizeCommissionEntryCreate(ctx, data); err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("invalid status", func(t *testing.T) {
		data := map[string]any{
			"employee_id":       "emp-123",
			"commission_amount": float64(10),
			"status":            "draft",
		}
		err := NormalizeCommissionEntryCreate(ctx, data)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("trims employee and defaults status", func(t *testing.T) {
		data := map[string]any{"employee_id": " emp ", "commission_amount": json.Number("10")}
		if err := NormalizeCommissionEntryCreate(ctx, data); err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if data["employee_id"] != "emp" || data["commission_amount"] != 10.0 || data["status"] != "pending" {
			t.Fatalf("unexpected normalization: %+v", data)
		}
	})

	t.Run("blank amount is required", func(t *testing.T) {
		data := map[string]any{"employee_id": "emp", "commission_amount": " "}
		if err := NormalizeCommissionEntryCreate(ctx, data); err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

func TestNormalizeCommissionEntryUpdate(t *testing.T) {
	ctx := context.Background()

	data := map[string]any{"commission_amount": "120.25", "status": "Approved"}
	err := NormalizeCommissionEntryUpdate(ctx, data)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if data["commission_amount"] != 120.25 {
		t.Fatalf("expected commission_amount normalized, got %T:%v", data["commission_amount"], data["commission_amount"])
	}
	if data["status"] != "approved" {
		t.Fatalf("expected approved status, got %v", data["status"])
	}
	if _, ok := data["employee_id"]; ok {
		t.Fatal("expected employee_id not to be injected")
	}

	for name, tc := range map[string]struct {
		data    map[string]any
		wantErr bool
	}{
		"trim employee":   {data: map[string]any{"employee_id": " emp "}},
		"empty employee":  {data: map[string]any{"employee_id": " "}, wantErr: true},
		"nil amount":      {data: map[string]any{"commission_amount": nil}, wantErr: true},
		"blank amount":    {data: map[string]any{"commission_amount": " "}, wantErr: true},
		"bad amount":      {data: map[string]any{"commission_amount": []string{"x"}}, wantErr: true},
		"zero amount":     {data: map[string]any{"commission_amount": 0}, wantErr: true},
		"negative amount": {data: map[string]any{"employee_id": " emp ", "commission_amount": -1}},
		"empty status":    {data: map[string]any{"status": " "}, wantErr: true},
		"bad status":      {data: map[string]any{"status": "draft"}, wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			err := NormalizeCommissionEntryUpdate(ctx, tc.data)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if tc.data["employee_id"] != "emp" {
				t.Fatalf("unexpected normalization: %+v", tc.data)
			}
		})
	}
}
