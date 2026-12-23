package service

import (
	"context"
	"strings"
	"testing"
	"time"
)

func day(t *testing.T, v string) time.Time {
	t.Helper()
	at, err := time.Parse(time.DateOnly, v)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

func TestPeriodEnd(t *testing.T) {
	for _, tc := range []struct {
		start  string
		months int
		want   string
	}{
		{"2027-01-01", 12, "2027-12-31"},
		{"2027-03-01", 12, "2028-02-29"},
		{"2027-01-15", 1, "2027-02-14"},
		{"2027-01-31", 1, "2027-02-28"},
		{"2028-01-30", 1, "2028-02-29"},
		{"2027-02-28", 12, "2028-02-27"},
		{"2026-12-31", 6, "2027-06-30"},
		{"2027-10-31", 1, "2027-11-30"},
	} {
		if got := periodEnd(day(t, tc.start), tc.months).Format(time.DateOnly); got != tc.want {
			t.Errorf("%s for %d months ends %s, want %s", tc.start, tc.months, got, tc.want)
		}
	}
}

func TestRenewalStart(t *testing.T) {
	today := day(t, "2027-06-10")
	at := func(v string) *time.Time { d := day(t, v); return &d }
	for name, tc := range map[string]struct {
		end   *time.Time
		grace int
		want  string
	}{
		"never had an end":         {nil, 0, "2027-06-10"},
		"still running":            {at("2027-06-30"), 0, "2027-07-01"},
		"ends today":               {at("2027-06-10"), 0, "2027-06-11"},
		"ended, no grace":          {at("2027-06-09"), 0, "2027-06-10"},
		"ended within the grace":   {at("2027-06-01"), 14, "2027-06-02"},
		"ended on the last grace":  {at("2027-05-27"), 14, "2027-05-28"},
		"ended a day past grace":   {at("2027-05-26"), 14, "2027-06-10"},
		"ended long ago, no grace": {at("2025-01-01"), 0, "2027-06-10"},
	} {
		if got := renewalStart(tc.end, today, tc.grace).Format(time.DateOnly); got != tc.want {
			t.Errorf("%s: starts %s, want %s", name, got, tc.want)
		}
	}
}

func TestTierTerms(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		data map[string]any
		want string
	}{
		"price and period":       {map[string]any{"name": "Gold", "price": "120", "period_months": 12}, ""},
		"neither":                {map[string]any{"name": "Gold", "price": "", "period_months": nil}, ""},
		"free with a period":     {map[string]any{"name": "Gold", "price": 0, "period_months": 1}, ""},
		"a price for no period":  {map[string]any{"name": "Gold", "price": 5}, "how many months"},
		"a price below zero":     {map[string]any{"name": "Gold", "price": -1, "period_months": 1}, "zero or more"},
		"half a month":           {map[string]any{"name": "Gold", "period_months": 1.5}, "whole months"},
		"more than ten years":    {map[string]any{"name": "Gold", "period_months": 121}, "1 to 120"},
		"a period of no months":  {map[string]any{"name": "Gold", "period_months": 0}, "1 to 120"},
		"a price that is a word": {map[string]any{"name": "Gold", "price": "ten", "period_months": 1}, "zero or more"},
	} {
		err := NormalizeMembershipTierCreate(ctx, tc.data)
		if (err == nil) != (tc.want == "") || (err != nil && !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s: %v, want %q", name, err, tc.want)
		}
	}
	if err := CheckTierTerms(ctx, map[string]any{"price": "80.0000", "period_months": nil}); err == nil {
		t.Error("an update that clears the period of a priced tier was taken")
	}
}
