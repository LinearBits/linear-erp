package ai

import (
	"testing"
)

func TestCategoryOf(t *testing.T) {
	grades := []string{"A", "A*", "Misc.", "Billing"}
	for answer, want := range map[string]string{
		"A":           "A",
		"A*":          "A*",
		"a*":          "A*",
		"Misc.":       "Misc.",
		"misc":        "Misc.",
		"\"Billing\"": "Billing",
		"Billing.\nBecause the text asks about an invoice.": "Billing",
		"  billing  ": "Billing",
	} {
		if got, ok := categoryOf(answer, grades); !ok || got != want {
			t.Errorf("answer %q: got %q (%t), want %q", answer, got, ok, want)
		}
	}
	for _, answer := range []string{"", "Shipping", "Billing or Misc.", "B"} {
		if got, ok := categoryOf(answer, grades); ok {
			t.Errorf("answer %q was taken for %q", answer, got)
		}
	}
	// Two names that differ only by what a model may add or drop are not
	// told apart by a bare answer.
	if got, ok := categoryOf("urgent", []string{"Urgent.", "'Urgent'", "Later"}); ok {
		t.Errorf("an ambiguous answer was taken for %q", got)
	}
}

func TestExtractedNumbersAreKeptAsWritten(t *testing.T) {
	object, ok := jsonObject("Here it is:\n```json\n" +
		`{"order": 90071992547409931, "total": 1250.50, "count": 3, "ratio": 1e2, "paid": true, "note": "  net 30 ", "tags": ["a"], "blank": " ", "none": null}` +
		"\n```")
	if !ok {
		t.Fatal("the object was not found")
	}
	want := map[string]any{
		// Past what a float holds exactly: an identifier, kept digit for digit.
		"order": "90071992547409931",
		"total": 1250.5,
		"count": float64(3),
		"ratio": float64(100),
		"paid":  true,
		"note":  "net 30",
	}
	for key, value := range want {
		got, kept := scalar(object[key])
		if !kept || got != value {
			t.Errorf("%s: got %#v (%t), want %#v", key, got, kept, value)
		}
	}
	for _, key := range []string{"tags", "blank", "none"} {
		if got, kept := scalar(object[key]); kept {
			t.Errorf("%s: %#v is not a field value", key, got)
		}
	}
	// Two objects are two answers: neither is taken.
	for _, answer := range []string{"", "no object here", "} {", `{"a": `, `{"a":1} or {"a":2}`, `{"a":1}{"a":2}`} {
		if _, ok := jsonObject(answer); ok {
			t.Errorf("%q was read as an object", answer)
		}
	}
}
