package visitmail

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/platform/email"
)

// calendarEvent is a visit as a calendar file, so the customer keeps it in
// their own calendar. The uid is the visit's: a later file for a new time or a
// cancellation replaces the entry an earlier one made.
type calendarEvent struct {
	uid, summary, location, organizer string
	start, end, stamp                 time.Time
	cancelled                         bool
}

func (e calendarEvent) attachment() email.Attachment {
	method, status := "PUBLISH", "CONFIRMED"
	if e.cancelled {
		method, status = "CANCEL", "CANCELLED"
	}
	const utc = "20060102T150405Z"
	lines := []string{
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//Linear ERP//Bookings//EN", "CALSCALE:GREGORIAN", "METHOD:" + method,
		"BEGIN:VEVENT",
		"UID:" + icsText(e.uid),
		// Seconds since 1970 only ever grow, as the sequence of a changed event must.
		"SEQUENCE:" + strconv.FormatInt(e.stamp.Unix(), 10),
		"DTSTAMP:" + e.stamp.UTC().Format(utc),
		"DTSTART:" + e.start.UTC().Format(utc),
		"DTEND:" + e.end.UTC().Format(utc),
		"SUMMARY:" + icsText(e.summary),
	}
	if e.location != "" {
		lines = append(lines, "LOCATION:"+icsText(e.location))
	}
	if e.organizer != "" {
		lines = append(lines, "ORGANIZER:mailto:"+e.organizer)
	}
	lines = append(lines, "STATUS:"+status, "END:VEVENT", "END:VCALENDAR")
	var b strings.Builder
	for _, line := range lines {
		foldLine(&b, line)
	}
	return email.Attachment{
		Filename: "booking.ics", ContentType: "text/calendar; charset=utf-8; method=" + method, Content: []byte(b.String()),
	}
}

var icsEscaper = strings.NewReplacer("\\", "\\\\", ";", "\\;", ",", "\\,", "\r\n", "\\n", "\n", "\\n", "\r", "")

func icsText(s string) string { return icsEscaper.Replace(s) }

// foldLine writes one content line in pieces of at most 75 bytes (RFC 5545
// 3.1), never splitting a character.
func foldLine(b *strings.Builder, line string) {
	const limit = 75
	room := limit
	for _, r := range line {
		n := utf8.RuneLen(r)
		if n < 0 {
			continue
		}
		if n > room {
			b.WriteString("\r\n ")
			room = limit - 1
		}
		b.WriteRune(r)
		room -= n
	}
	b.WriteString("\r\n")
}
