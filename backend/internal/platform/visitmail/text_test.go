package visitmail

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/sms"
)

func TestTextOf(t *testing.T) {
	const when = "Mon 4 Jan, 10:00"
	link := "https://shop.example.com/erp/book/manage#" + strings.Repeat("k", 43)
	for _, tc := range []struct {
		message, link, hint, want string
	}{
		{msgConfirmation, "", sms.StopHint, "Nile Repairs: Suit fitting is booked for Mon 4 Jan, 10:00. Reply STOP to opt out."},
		{msgChange, "", sms.StopHint, "Nile Repairs: Suit fitting is now on Mon 4 Jan, 10:00. Reply STOP to opt out."},
		{msgReminder, "", "", "Nile Repairs: Reminder: Suit fitting on Mon 4 Jan, 10:00."},
		{msgCancellation, link, sms.StopHint, "Nile Repairs: Suit fitting on Mon 4 Jan, 10:00 is cancelled. Reply STOP to opt out."},
		// The link comes before the hint, and the hint is left out when both do not fit.
		{msgConfirmation, link, sms.StopHint, "Nile Repairs: Suit fitting is booked for Mon 4 Jan, 10:00. Change: " + link},
	} {
		got := TextOf(tc.message, "Nile Repairs", "Suit fitting", when, tc.link, tc.hint)
		if got != tc.want {
			t.Errorf("%s:\n%s\nwant\n%s", tc.message, got, tc.want)
		}
		if !sms.FitsOne(got) {
			t.Errorf("%s is longer than one message: %q", tc.message, got)
		}
	}

	// A long link is left out and the text still says how to stop.
	long := TextOf(msgConfirmation, "Nile Repairs", "Suit fitting", when, link+strings.Repeat("x", 80), sms.StopHint)
	if long != "Nile Repairs: Suit fitting is booked for Mon 4 Jan, 10:00. Reply STOP to opt out." {
		t.Errorf("long link: %q", long)
	}
	// Another script counts 70 to a message: the first part is never dropped.
	arabic := TextOf(msgConfirmation, "ورشة النيل", "قص شعر", when, link, sms.StopHint)
	if !strings.HasPrefix(arabic, "ورشة النيل: قص شعر is booked for") || strings.Contains(arabic, "https://") {
		t.Errorf("arabic: %q", arabic)
	}
}
