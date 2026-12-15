package entityplugin_test

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

func TestNormalizeDatePeriod_RejectsMalformedValues(t *testing.T) {
	for _, field := range []string{"start_date", "end_date"} {
		for _, raw := range []any{true, 42, []string{"2026-03-01"}, "2026-02-30", "2027-02-29"} {
			data := map[string]any{field: raw}
			if err := entityplugin.NormalizeDatePeriod(data, "start_date", "end_date"); err == nil {
				t.Fatalf("accepted %s = %#v", field, raw)
			}
		}
	}
}

func TestNormalizeDatePeriod_HandlesStoredDatesAndClearing(t *testing.T) {
	data := map[string]any{
		"start_date": time.Date(2028, 2, 29, 0, 0, 0, 0, time.UTC),
		"end_date":   " 2028-03-01T00:00:00+02:00 ",
	}
	if err := entityplugin.NormalizeDatePeriod(data, "start_date", "end_date"); err != nil {
		t.Fatal(err)
	}
	if data["start_date"] != "2028-02-29" || data["end_date"] != "2028-03-01" {
		t.Fatalf("calendar dates shifted: %#v", data)
	}
	data["end_date"] = " "
	if err := entityplugin.NormalizeDatePeriod(data, "start_date", "end_date"); err != nil || data["end_date"] != nil {
		t.Fatalf("clearing end_date: %#v, %v", data, err)
	}
}
