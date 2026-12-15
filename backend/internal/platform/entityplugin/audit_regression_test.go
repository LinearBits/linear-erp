package entityplugin_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

func TestCurrencyRejectsNonLettersAndNonStrings(t *testing.T) {
	for _, value := range []any{"123", "U$D", "éé", 123, true} {
		if err := entityplugin.NormalizeCurrency(map[string]any{"currency": value}, true); err == nil {
			t.Errorf("currency %v accepted", value)
		}
	}
}

func TestDateOnlyRejectsMalformedTimestamp(t *testing.T) {
	for _, value := range []string{"2026-10-02Tgarbage", "2026-10-02T25:00:00Z", "2026-10-02T12:00:00Zsuffix"} {
		if _, err := entityplugin.ParseDateOnly(value, "date"); err == nil {
			t.Errorf("date %q accepted", value)
		}
	}
	if _, err := entityplugin.ParseDateOnly("2026-10-02T12:00:00.123+03:00", "date"); err != nil {
		t.Fatal(err)
	}
}
