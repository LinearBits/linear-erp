package service

import "testing"

func TestHolidayNamesTheDay(t *testing.T) {
	data := map[string]any{"name": " National Day ", "holiday_date": "2026-10-06T00:00:00Z", "notes": "Closed"}
	if err := normalizeCompanyHoliday(data, true); err != nil {
		t.Fatal(err)
	}
	if data["name"] != "National Day" || data["holiday_date"] != "2026-10-06" {
		t.Fatalf("holiday = %v", data)
	}
	if err := normalizeCompanyHoliday(map[string]any{"holiday_date": "2026-10-06"}, true); err == nil {
		t.Fatal("a holiday needs a name")
	}
	if err := normalizeCompanyHoliday(map[string]any{"name": "Day"}, true); err == nil {
		t.Fatal("a holiday needs a date")
	}
	if err := normalizeCompanyHoliday(map[string]any{"name": "Day", "holiday_date": "2026-10-06", "status": "paid"}, true); err == nil {
		t.Fatal("a payroll status must be refused")
	}
	if err := normalizeCompanyHoliday(map[string]any{"name": "Day", "holiday_date": "2026-10-06", "is_working_day": true}, true); err == nil {
		t.Fatal("a working-day flag must be refused")
	}
	if err := normalizeCompanyHoliday(map[string]any{"notes": "Half staff"}, false); err != nil {
		t.Fatalf("notes: %v", err)
	}
}
