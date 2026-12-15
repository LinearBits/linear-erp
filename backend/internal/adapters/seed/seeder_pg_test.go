package seed

import "testing"

func TestToPGValue_P0NotNullNumericsDefaultZero(t *testing.T) {
	t.Parallel()
	cols := []string{"amount", "subtotal", "tax", "refund_total", "annual_amount", "salvage_value", "total_amount", "predicted_value", "records_total", "records_success", "records_failed"}
	for _, col := range cols {
		got := toPGValue(nil, col)
		if got != float64(0) {
			t.Errorf("toPGValue(nil, %q) = %v, want 0", col, got)
		}
	}
}

func TestToPGValue_NotNullBooleanDefaultsFalse(t *testing.T) {
	t.Parallel()
	cols := []string{"is_sample", "converted_to_invoice", "is_auto_generated"}
	for _, col := range cols {
		got := toPGValue(nil, col)
		if got != false {
			t.Errorf("toPGValue(nil, %q) = %v, want false", col, got)
		}
	}
}

func TestToPGValue_NotNullBooleanDefaultsTrue(t *testing.T) {
	t.Parallel()
	cols := []string{"track_inventory", "available_in_pos"}
	for _, col := range cols {
		got := toPGValue(nil, col)
		if got != true {
			t.Errorf("toPGValue(nil, %q) = %v, want true", col, got)
		}
	}
}

func TestToPGValue_P0NotNullTextDefaults(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"currency":       "USD",
		"return_type":    "refund",
		"billing_cycle":  "monthly",
		"method":         "straight_line",
		"payment_method": "cash",
	}
	for col, want := range cases {
		got := toPGValue(nil, col)
		if got != want {
			t.Errorf("toPGValue(nil, %q) = %v, want %q", col, got, want)
		}
	}
}
