package service

import (
	"strings"
	"testing"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Every conversion (POS end-of-day, convertCurrency) reads the dated
// exchange-rate table the ledger posts at: the pair in either direction,
// else the cross rate through the company base currency.
func TestExchangeRate_ReadsTheDatedRateTable(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedFXCompany(mock) // base EGP; USD/EGP 48 (08-01), EGP/USD 0.02 (08-15), USD/EGP 55 (09-10)
	mock.Seed("ExchangeRate", map[string]any{"id": "r4", "tenant_id": "t1", "company_id": "c1",
		"from_currency": "EUR", "to_currency": "EGP", "rate": 60.0, "effective_date": "2026-09-01"})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	day := func(s string) time.Time { d, _ := time.Parse("2006-01-02", s); return d }

	cases := []struct {
		from, to string
		date     string
		want     float64
	}{
		{"USD", "USD", "2026-09-20", 1},
		{"usd", "egp", "2026-09-20", 55},
		{"EGP", "USD", "2026-09-20", 1.0 / 55},
		{"USD", "EGP", "2026-08-20", 50},
		{"EUR", "USD", "2026-09-20", 60.0 / 55},
	}
	for _, c := range cases {
		got, err := svc.ExchangeRate(ctx, c.from, c.to, day(c.date))
		if err != nil || got < c.want-1e-9 || got > c.want+1e-9 {
			t.Fatalf("%s->%s on %s = %v, %v; want %v", c.from, c.to, c.date, got, err, c.want)
		}
	}
	if _, err := svc.ExchangeRate(ctx, "GBP", "EGP", day("2026-09-20")); err == nil || !apperr.IsBadRequest(err) {
		t.Fatalf("a pair without a rate must be refused, got %v", err)
	}
	if _, err := svc.ExchangeRate(ctx, "EUR", "EGP", day("2026-08-20")); err == nil {
		t.Fatal("a rate dated after the conversion date must not be used")
	}
}

// A direct rate that has gone stale does not block the conversion while both
// currencies still have a current rate against the base: the cross rate is
// used. Without one, the caller is told the direct rate is too old.
func TestExchangeRate_StaleDirectRateFallsBackToTheCrossRate(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedFXCompany(mock) // base EGP; USD/EGP 55 from 09-10
	mock.Seed("ExchangeRate", map[string]any{"id": "r4", "tenant_id": "t1", "company_id": "c1",
		"from_currency": "EUR", "to_currency": "EGP", "rate": 60.0, "effective_date": "2026-09-01"})
	mock.Seed("ExchangeRate", map[string]any{"id": "r5", "tenant_id": "t1", "company_id": "c1",
		"from_currency": "EUR", "to_currency": "USD", "rate": 1.5, "effective_date": "2026-06-01"})
	mock.Seed("ExchangeRate", map[string]any{"id": "r6", "tenant_id": "t1", "company_id": "c1",
		"from_currency": "GBP", "to_currency": "USD", "rate": 1.3, "effective_date": "2026-06-01"})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	day := func(s string) time.Time { d, _ := time.Parse("2006-01-02", s); return d }

	got, err := svc.ExchangeRate(ctx, "EUR", "USD", day("2026-09-20"))
	if want := 60.0 / 55; err != nil || got < want-1e-9 || got > want+1e-9 {
		t.Fatalf("EUR->USD with a stale direct rate = %v, %v; want the cross rate %v", got, err, want)
	}
	// While the direct rate is current it is the one used.
	if got, err := svc.ExchangeRate(ctx, "EUR", "USD", day("2026-06-10")); err != nil || got != 1.5 {
		t.Fatalf("EUR->USD on a current direct rate = %v, %v; want 1.5", got, err)
	}
	// GBP has no rate against the base: the stale direct rate is what is wrong.
	_, err = svc.ExchangeRate(ctx, "GBP", "USD", day("2026-09-20"))
	if err == nil || !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "older than") {
		t.Fatalf("a stale rate with no cross rate must say the rate is too old, got %v", err)
	}
}
