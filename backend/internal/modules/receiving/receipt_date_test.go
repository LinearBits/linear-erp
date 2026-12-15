package receiving

import (
	"testing"
	"time"
)

// A received date is that day in the company's time zone, wherever the
// server runs: Cairo's 12 October starts at 21:00 UTC on the 11th (summer).
func TestReceiptDate_IsTheCompanyDay(t *testing.T) {
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Skip("no tz database")
	}
	got, err := receiptDate("2024-06-15", cairo)
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2024, 6, 15, 0, 0, 0, 0, cairo); !got.Equal(want) {
		t.Fatalf("got %s want %s", got, want)
	}
	if y, m, d := got.In(cairo).Date(); y != 2024 || m != 6 || d != 15 {
		t.Fatalf("company day = %d-%d-%d", y, m, d)
	}
}

func TestReceiptDate_RefusesADayTheCompanyHasNotReached(t *testing.T) {
	loc := time.FixedZone("ahead", 14*3600)
	tomorrow := time.Now().In(loc).AddDate(0, 0, 1).Format(time.DateOnly)
	if _, err := receiptDate(tomorrow, loc); err == nil {
		t.Fatal("a future received date was accepted")
	}
	today := time.Now().In(loc).Format(time.DateOnly)
	if _, err := receiptDate(today, loc); err != nil {
		t.Fatalf("today in the company's zone was refused: %v", err)
	}
	if _, err := receiptDate("12/10/2026", loc); err == nil {
		t.Fatal("a date that is not YYYY-MM-DD was accepted")
	}
	if got, err := receiptDate("", nil); err != nil || got.IsZero() {
		t.Fatalf("empty date: %v %v", got, err)
	}
}
