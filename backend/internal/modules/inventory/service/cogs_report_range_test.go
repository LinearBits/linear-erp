package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
)

// The report's days are the company's days: a sale at 23:30 in Cairo on the
// 15th (20:30 UTC in summer) belongs to the 15th, and one at 00:30 on the 16th
// (21:30 UTC on the 15th) does not.
func TestCOGSReportRange_UsesTheCompanyDay(t *testing.T) {
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Skip("no tz database")
	}
	from, to, err := cogsReportRange(types.GetCOGSReportRequest{DateFrom: "2024-06-15", DateTo: "2024-06-15"}, cairo)
	if err != nil {
		t.Fatal(err)
	}
	inside := time.Date(2024, 6, 15, 23, 30, 0, 0, cairo)
	after := time.Date(2024, 6, 16, 0, 30, 0, 0, cairo)
	before := time.Date(2024, 6, 14, 23, 30, 0, 0, cairo)
	in := func(t time.Time) bool { return !t.Before(*from) && t.Before(*to) }
	if !in(inside) || in(after) || in(before) {
		t.Fatalf("range [%s, %s) misplaces the company day", from, to)
	}
	if _, _, err := cogsReportRange(types.GetCOGSReportRequest{DateFrom: "2024-06-16", DateTo: "2024-06-15"}, cairo); err == nil {
		t.Fatal("a range that ends before it starts was accepted")
	}
	if from, to, err := cogsReportRange(types.GetCOGSReportRequest{}, nil); err != nil || from != nil || to != nil {
		t.Fatalf("an open range: %v %v %v", from, to, err)
	}
}
