package visitmail

import (
	"strings"
	"testing"
	"time"
)

func TestCalendarFileEscapesAndFolds(t *testing.T) {
	start := time.Date(2027, 3, 1, 9, 0, 0, 0, time.FixedZone("EET", 2*3600))
	event := calendarEvent{
		uid: "appointment-1@linear-erp", summary: "Cut; colour, wash\r\nATTENDEE:mailto:x@example.com", location: strings.Repeat("Tahrir ", 30),
		organizer: "hello@example.com", start: start, end: start.Add(time.Hour), stamp: start.Add(-time.Hour),
	}
	file := string(event.attachment().Content)
	for _, line := range strings.Split(strings.TrimSuffix(file, "\r\n"), "\r\n") {
		if len(line) > 75 {
			t.Errorf("line of %d bytes: %s", len(line), line)
		}
		if strings.HasPrefix(line, "ATTENDEE") {
			t.Errorf("a title wrote its own line: %s", line)
		}
	}
	for _, want := range []string{"METHOD:PUBLISH", "DTSTART:20270301T070000Z", "DTEND:20270301T080000Z", `Cut\; colour\, wash`} {
		if !strings.Contains(file, want) {
			t.Errorf("no %q in\n%s", want, file)
		}
	}
	event.cancelled = true
	if file := string(event.attachment().Content); !strings.Contains(file, "METHOD:CANCEL") || !strings.Contains(file, "STATUS:CANCELLED") {
		t.Errorf("cancelled:\n%s", file)
	}
}

func TestLinkLikeNamesAreNotRepeated(t *testing.T) {
	for _, name := range []string{"Win at evil.example", "www.evil.io", "a@b", "http://x", "<b>x", "Забери приз.рф", "www。evil。com", "evil．com", "You won, call 0100 555 0199", "اتصل ٠١٠٠٥٥٥٠١٩٩"} {
		if !linkLike.MatchString(name) {
			t.Errorf("%q would be mailed", name)
		}
	}
	for _, name := range []string{"Mona", "J. R. Smith", "O'Neil-Haddad", "منى", "د.أحمد", "Louis XIV", "Table 12"} {
		if linkLike.MatchString(name) {
			t.Errorf("%q is a name", name)
		}
	}
}
