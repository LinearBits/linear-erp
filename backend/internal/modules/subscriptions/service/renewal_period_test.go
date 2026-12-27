package service

import (
	"testing"
	"time"
)

func day(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

func TestAdvanceBillingDate(t *testing.T) {
	cases := []struct {
		from, cycle, want string
	}{
		{"2026-01-15", "monthly", "2026-02-15"},
		{"2026-01-31", "monthly", "2026-02-28"},
		{"2026-02-28", "monthly", "2026-03-31"}, // month end stays on month ends
		{"2026-01-30", "monthly", "2026-02-28"},
		{"2028-01-31", "monthly", "2028-02-29"},
		{"2026-11-30", "quarterly", "2027-02-28"},
		{"2026-03-10", "quarterly", "2026-06-10"},
		{"2028-02-29", "annually", "2029-02-28"},
		{"2026-09-25", "annually", "2027-09-25"},
	}
	for _, tc := range cases {
		got, err := advanceBillingDate(day(tc.from), day(tc.from), tc.cycle)
		if err != nil || !got.Equal(day(tc.want)) {
			t.Errorf("advance(%s, %s) = %s, %v; want %s", tc.from, tc.cycle, got.Format(time.DateOnly), err, tc.want)
		}
	}
	if _, err := advanceBillingDate(day("2026-01-01"), day("2026-01-01"), "weekly"); err == nil {
		t.Error("unknown cycle must fail")
	}
}

func TestCompanyToday(t *testing.T) {
	now := time.Date(2026, 9, 25, 22, 30, 0, 0, time.UTC)
	cases := []struct{ tz, want string }{
		{"", "2026-09-25"},
		{"Not/AZone", "2026-09-25"},
		{"Africa/Cairo", "2026-09-26"},     // UTC+3
		{"America/New_York", "2026-09-25"}, // UTC-4
		{"Pacific/Kiritimati", "2026-09-26"},
	}
	for _, tc := range cases {
		if got := companyToday(now, tc.tz); !got.Equal(day(tc.want)) {
			t.Errorf("companyToday(%q) = %s, want %s", tc.tz, got.Format(time.DateOnly), tc.want)
		}
	}
}

func TestPlanRenewal(t *testing.T) {
	ptr := func(s string) *time.Time { d := day(s); return &d }
	type period struct{ start, end string }
	cases := []struct {
		name        string
		status      string
		next        *time.Time
		cycle       string
		today       string
		overdue     bool
		limit       int
		wantStatus  string
		wantPeriods []period
		wantNext    string
	}{
		{name: "not yet due", status: "active", next: ptr("2026-10-01"), cycle: "monthly", today: "2026-09-30",
			limit: 24, wantStatus: "active", wantNext: "2026-10-01"},
		{name: "due today bills one period in advance", status: "active", next: ptr("2026-09-25"), cycle: "monthly", today: "2026-09-25",
			limit: 24, wantStatus: "active", wantPeriods: []period{{"2026-09-25", "2026-10-24"}}, wantNext: "2026-10-25"},
		{name: "rerun after advance bills nothing", status: "active", next: ptr("2026-10-25"), cycle: "monthly", today: "2026-09-25",
			limit: 24, wantStatus: "active", wantNext: "2026-10-25"},
		{name: "missed periods are caught up", status: "active", next: ptr("2026-07-01"), cycle: "monthly", today: "2026-09-15",
			limit: 24, wantStatus: "active",
			wantPeriods: []period{{"2026-07-01", "2026-07-31"}, {"2026-08-01", "2026-08-31"}, {"2026-09-01", "2026-09-30"}},
			wantNext:    "2026-10-01"},
		{name: "catch-up is bounded per run", status: "active", next: ptr("2026-07-01"), cycle: "monthly", today: "2026-09-15",
			limit: 2, wantStatus: "active",
			wantPeriods: []period{{"2026-07-01", "2026-07-31"}, {"2026-08-01", "2026-08-31"}}, wantNext: "2026-09-01"},
		{name: "quarterly", status: "active", next: ptr("2026-09-01"), cycle: "quarterly", today: "2026-09-01",
			limit: 24, wantStatus: "active", wantPeriods: []period{{"2026-09-01", "2026-11-30"}}, wantNext: "2026-12-01"},
		{name: "annually", status: "active", next: ptr("2026-09-01"), cycle: "annually", today: "2026-09-02",
			limit: 24, wantStatus: "active", wantPeriods: []period{{"2026-09-01", "2027-08-31"}}, wantNext: "2027-09-01"},
		{name: "no schedule starts today", status: "active", next: nil, cycle: "monthly", today: "2026-09-25",
			limit: 24, wantStatus: "active", wantPeriods: []period{{"2026-09-25", "2026-10-24"}}, wantNext: "2026-10-25"},
		{name: "unpaid past grace turns overdue and is not renewed", status: "active", next: ptr("2026-09-01"), cycle: "monthly",
			today: "2026-09-10", overdue: true, limit: 24, wantStatus: "overdue", wantNext: "2026-09-01"},
		{name: "overdue stays overdue while unpaid", status: "overdue", next: ptr("2026-09-01"), cycle: "monthly",
			today: "2026-09-20", overdue: true, limit: 24, wantStatus: "overdue", wantNext: "2026-09-01"},
		{name: "paid overdue returns to active and bills due periods", status: "overdue", next: ptr("2026-09-01"), cycle: "monthly",
			today: "2026-09-20", limit: 24, wantStatus: "active", wantPeriods: []period{{"2026-09-01", "2026-09-30"}}, wantNext: "2026-10-01"},
		{name: "paused is never billed", status: "paused", next: ptr("2026-09-01"), cycle: "monthly", today: "2026-09-20",
			limit: 24, wantStatus: "paused", wantNext: "2026-09-01"},
		{name: "cancelled is never billed", status: "cancelled", next: ptr("2026-09-01"), cycle: "monthly", today: "2026-09-20",
			overdue: true, limit: 24, wantStatus: "cancelled", wantNext: "2026-09-01"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			anchor := day(tc.today)
			if tc.next != nil {
				anchor = *tc.next
			}
			plan, err := planRenewal(tc.status, tc.next, anchor, tc.cycle, day(tc.today), tc.overdue, tc.limit)
			if err != nil {
				t.Fatal(err)
			}
			if plan.Status != tc.wantStatus {
				t.Errorf("status = %s, want %s", plan.Status, tc.wantStatus)
			}
			if got := plan.NextBilling.Format(time.DateOnly); got != tc.wantNext {
				t.Errorf("next = %s, want %s", got, tc.wantNext)
			}
			if len(plan.Periods) != len(tc.wantPeriods) {
				t.Fatalf("periods = %+v, want %+v", plan.Periods, tc.wantPeriods)
			}
			for i, p := range tc.wantPeriods {
				if !plan.Periods[i].Start.Equal(day(p.start)) || !plan.Periods[i].End.Equal(day(p.end)) {
					t.Errorf("period %d = %s, want %s – %s", i, plan.Periods[i].Label(), p.start, p.end)
				}
			}
		})
	}
	if _, err := planRenewal("active", ptr("2026-09-01"), day("2026-09-01"), "fortnightly", day("2026-09-01"), false, 24); err == nil {
		t.Error("unknown billing cycle must fail when a period is due")
	}
}

func TestRenewalAnchorSurvivesShortMonthsAndRestartsOnSkippedPeriods(t *testing.T) {
	for _, tt := range []struct{ anchor, next, cycle, want string }{
		{"2026-01-30", "2026-02-28", "monthly", "2026-03-30"},
		{"2026-01-31", "2026-02-28", "monthly", "2026-03-31"},
		{"2028-02-28", "2031-02-28", "annually", "2032-02-28"},
		{"2028-02-29", "2031-02-28", "annually", "2032-02-29"},
	} {
		next := day(tt.next)
		start := day(tt.anchor)
		plan, err := planRenewal("active", &next, start, tt.cycle, next, false, 1)
		if err != nil || plan.NextBilling.Format(time.DateOnly) != tt.want {
			t.Errorf("%+v: next %v, err %v", tt, plan.NextBilling, err)
		}
	}
	jan30, feb27, feb28 := day("2026-01-30"), day("2026-02-27"), day("2026-02-28")
	if got := renewalAnchor(nil, &jan30, &feb27, feb28); !got.Equal(jan30) {
		t.Errorf("legacy continuous billing anchor = %v, want January 30", got)
	}
	resume := day("2026-03-12")
	if got := renewalAnchor(&jan30, &jan30, &feb27, resume); !got.Equal(resume) {
		t.Errorf("resumed billing anchor = %v, want March 12", got)
	}
}

func TestOverdueCutoffAndGraceDays(t *testing.T) {
	cases := []struct {
		raw   string
		today string
		due   string
		want  bool // due invoice is overdue today
	}{
		{"", "2026-09-08", "2026-09-01", false}, // default 7: day 7 is still in grace
		{"", "2026-09-09", "2026-09-01", true},  // more than 7 days after due
		{"0", "2026-09-02", "2026-09-01", true},
		{"0", "2026-09-01", "2026-09-01", false},
		{"30", "2026-09-30", "2026-09-01", false},
		{"30", "2026-10-02", "2026-09-01", true},
		{"-3", "2026-09-09", "2026-09-01", true}, // invalid → default 7
		{"abc", "2026-09-08", "2026-09-01", false},
	}
	for _, tc := range cases {
		cutoff := overdueCutoff(day(tc.today), graceDays(tc.raw))
		if got := day(tc.due).Before(cutoff); got != tc.want {
			t.Errorf("grace %q today %s due %s: overdue = %v, want %v", tc.raw, tc.today, tc.due, got, tc.want)
		}
	}
	// An invoice is due on a calendar date (stored as its UTC midnight): the
	// day it stops being in grace is the same east and west of UTC.
	noon := time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC)
	for _, zone := range []string{"Africa/Cairo", "America/New_York"} {
		today := companyToday(noon, zone)
		if day("2026-09-08").Before(overdueCutoff(today, 0)) {
			t.Errorf("%s: an invoice due today is overdue with no grace", zone)
		}
		if day("2026-09-01").Before(overdueCutoff(today, 7)) {
			t.Errorf("%s: an invoice is overdue on the last day of its grace", zone)
		}
		if !day("2026-08-31").Before(overdueCutoff(today, 7)) {
			t.Errorf("%s: an invoice past its grace is not overdue", zone)
		}
	}
}

func TestRenewalInvoicePayload(t *testing.T) {
	sub := &lockedSubscription{
		Amount: 49.5, Currency: "EGP", CustomerID: "cust-1", CustomerName: "Acme",
		PlanName: "Gold", SubscriptionNumber: "SUB-7",
	}
	issued := day("2026-09-25")
	p := renewalInvoicePayload("sub-1", sub, billingPeriod{Start: day("2026-09-25"), End: day("2026-10-24")}, issued)
	if p["status"] != "sent" || p["invoice_type"] != "sales" || p["subscription_id"] != "sub-1" ||
		p["customer_id"] != "cust-1" || p["currency"] != "EGP" {
		t.Fatalf("payload = %#v", p)
	}
	if p["due_at"] != issued || p["invoice_date"] != issued {
		t.Fatalf("invoice must be dated and due on the issue day: %#v", p)
	}
	items := p["items"].([]map[string]any)
	if len(items) != 1 || items[0]["description"] != "Gold SUB-7 (2026-09-25 – 2026-10-24)" || items[0]["unit_price"] != 49.5 {
		t.Fatalf("items = %#v", items)
	}
	if name, ok := p["customer_name"]; ok {
		t.Fatalf("finance names the customer by their card, not as %v", name)
	}
	if _, ok := renewalInvoicePayload("sub-1", &lockedSubscription{Amount: 1}, billingPeriod{}, issued)["currency"]; ok {
		t.Fatal("a blank currency must be left to finance")
	}
}
