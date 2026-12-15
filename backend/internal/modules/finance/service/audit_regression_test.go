package service

import (
	"math"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

func TestAuditLedgerMinorAcceptsLargeWholeCurrencyAmounts(t *testing.T) {
	for _, tc := range []struct {
		amount   float64
		decimals int
		want     int64
	}{
		{134217728.02, 2, 13421772802},
		{300000000.03, 2, 30000000003},
		{134217728.003, 3, 134217728003},
		{0.1 + 0.2, 2, 30},
		{float64(math.MinInt64), 0, math.MinInt64},
		{math.Nextafter(-float64(math.MinInt64), 0), 0, math.MaxInt64 - 1023},
	} {
		if got, ok := ledgerMinor(tc.amount, tc.decimals); !ok || got != tc.want {
			t.Fatalf("ledgerMinor(%v,%d)=%d,%v want %d,true", tc.amount, tc.decimals, got, ok, tc.want)
		}
	}
	lines := []types.TransactionLedger{{AccountID: "cash", Debit: 134217728.02}, {AccountID: "sales", Credit: 134217728.02}}
	if err := verifyLedgerEntriesBalanced(lines, 2); err != nil {
		t.Fatalf("valid large journal: %v", err)
	}
}

func TestAuditLedgerMinorRejectsInvalidPrecisionAndRange(t *testing.T) {
	for _, tc := range []struct {
		amount   float64
		decimals int
	}{
		{math.NaN(), 2}, {math.Inf(1), 2}, {math.MaxFloat64, 2},
		{-float64(math.MinInt64), 0}, {math.Nextafter(float64(math.MinInt64), math.Inf(-1)), 0},
		{0.001, 2}, {1.5, 0}, {1.2345, 3}, {1, -1}, {1, moneyPrecisionBeyondSupported},
	} {
		if _, ok := ledgerMinor(tc.amount, tc.decimals); ok {
			t.Fatalf("accepted ledgerMinor(%v,%d)", tc.amount, tc.decimals)
		}
	}
	large := float64(math.MaxInt64 / 2)
	lines := []types.TransactionLedger{{AccountID: "cash", Debit: large}, {AccountID: "cash", Debit: large}, {AccountID: "sales", Credit: large}, {AccountID: "sales", Credit: large}}
	if err := verifyLedgerEntriesBalanced(lines, 0); err == nil {
		t.Fatal("overflowing balanced totals were accepted")
	}
}

func TestPostedJournalTotalsFitNumericColumn(t *testing.T) {
	for _, tc := range []struct {
		decimals int
		valid    float64
	}{
		{0, 9_999_999_999},
		{2, 9_999_999_999.99},
		{4, 9_999_999_999.9999},
	} {
		tooLarge := []types.TransactionLedger{{AccountID: "cash", Debit: 1e10}, {AccountID: "sales", Credit: 1e10}}
		if err := verifyLedgerEntriesBalanced(tooLarge, tc.decimals); err == nil {
			t.Errorf("%d-decimal journal above numeric(14,4) was accepted", tc.decimals)
		}
		valid := []types.TransactionLedger{{AccountID: "cash", Debit: tc.valid}, {AccountID: "sales", Credit: tc.valid}}
		if err := verifyLedgerEntriesBalanced(valid, tc.decimals); err != nil {
			t.Errorf("%d-decimal journal below numeric(14,4) was rejected: %v", tc.decimals, err)
		}
	}
}

func TestLocalAccountingDayAtUTCMidnight(t *testing.T) {
	instant := time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC)
	west := time.FixedZone("west", -7*60*60)
	if got := localAccountingDay(instant, west).Format(time.DateOnly); got != "2026-10-04" {
		t.Fatalf("west company day = %s, want 2026-10-04", got)
	}
	east := time.FixedZone("east", 3*60*60)
	if got := localAccountingDay(instant.Add(-30*time.Minute), east).Format(time.DateOnly); got != "2026-10-05" {
		t.Fatalf("east company day = %s, want 2026-10-05", got)
	}
}

func TestInvoicePostingDateKeepsDateProvenance(t *testing.T) {
	instant := time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name         string
		raw          map[string]any
		wantDate     string
		wantExplicit bool
	}{
		{"invoice date", map[string]any{"invoice_date": "2026-10-04", "created_at": instant}, "2026-10-04", true},
		{"creation timestamp", map[string]any{"created_at": instant}, "2026-10-05", false},
		{"invalid invoice date", map[string]any{"invoice_date": "invalid", "created_at": instant}, "2026-10-05", false},
		{"fallback timestamp", nil, "2026-10-05", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			date, explicit := invoicePostingDate(tc.raw, instant)
			if got := date.Format(time.DateOnly); got != tc.wantDate || explicit != tc.wantExplicit {
				t.Fatalf("date = %s, explicit = %t; want %s, %t", got, explicit, tc.wantDate, tc.wantExplicit)
			}
		})
	}
}

const moneyPrecisionBeyondSupported = 5
