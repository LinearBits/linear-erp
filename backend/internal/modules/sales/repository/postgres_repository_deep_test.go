package repository

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/store"
)

func TestPgtextOptional_TableDriven(t *testing.T) {
	tests := []struct {
		name  string
		input string
		valid bool
	}{
		{"empty", "", false},
		{"whitespace", "  ", false},
		{"value", "tenant-1", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := postgres.TextOptional(tc.input)
			if got.Valid != tc.valid {
				t.Fatalf("Valid=%v want %v for %q", got.Valid, tc.valid, tc.input)
			}
		})
	}
}

func TestNumericFromFloat64_TableDriven(t *testing.T) {
	tests := []struct {
		name  string
		input float64
	}{
		{"zero", 0},
		{"subtotal", 99.99},
		{"tax", 8.875},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := postgres.NumericFromFloat64(tc.input)
			if !got.Valid {
				t.Fatalf("expected valid numeric for %f", tc.input)
			}
		})
	}
}

func TestSaleInsertArgs_TableDriven(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name       string
		sale       *salestypes.Sale
		wantID     string
		wantNumber string
	}{
		{
			name: "full sale",
			sale: &salestypes.Sale{
				BaseModel: store.BaseModel{
					ID:        "sale-1",
					TenantID:  "t1",
					CompanyID: "c1",
					CreatedAt: now,
				},
				SaleNumber: "SO-100",
				Subtotal:   100,
				Tax:        8,
				Total:      108,
			},
			wantID:     "sale-1",
			wantNumber: "SO-100",
		},
		{
			name: "minimal sale",
			sale: &salestypes.Sale{
				BaseModel: store.BaseModel{ID: "sale-2"},
				Total:     10,
			},
			wantID: "sale-2",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			args := saleInsertArgs(tc.sale, []byte(`{}`))
			if args.ID != tc.wantID {
				t.Fatalf("ID=%q want %q", args.ID, tc.wantID)
			}
			if tc.wantNumber != "" && args.SaleNumber.String != tc.wantNumber {
				t.Fatalf("SaleNumber=%q want %q", args.SaleNumber.String, tc.wantNumber)
			}
			if !args.ExchangeRate.Valid {
				t.Fatal("expected exchange rate")
			}
		})
	}
}

func TestNumericOne_TableDriven(t *testing.T) {
	n := postgres.NumericOne()
	if !n.Valid {
		t.Fatal("expected valid numeric one")
	}
}
