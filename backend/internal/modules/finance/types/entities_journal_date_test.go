package types

import (
	"encoding/json"
	"testing"
	"time"
)

func TestJournalUnmarshalJournalDate(t *testing.T) {
	for raw, want := range map[string]string{
		`{"id":"j","journal_date":"2026-03-10"}`:           "2026-03-10T00:00:00Z",
		`{"id":"j","journal_date":"2026-03-10T00:00:00Z"}`: "2026-03-10T00:00:00Z",
	} {
		var j Journal
		if err := json.Unmarshal([]byte(raw), &j); err != nil || j.ID != "j" || j.JournalDate.Format(time.RFC3339) != want {
			t.Errorf("%s: %v %+v", raw, err, j.JournalDate)
		}
	}
	var j Journal
	if err := json.Unmarshal([]byte(`{"id":"j"}`), &j); err != nil || j.JournalDate != nil {
		t.Errorf("no date: %v %v", err, j.JournalDate)
	}
}
