package jobs

import (
	"testing"
	"time"
)

// "Overdue" follows the company's calendar. Cairo is UTC+2 (+3 in summer): its
// day starts while the server's (UTC) day is still yesterday.
func TestDueDayPassedUsesTheCompanyCalendar(t *testing.T) {
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Skip("no tz database")
	}
	// Due 13 Oct, stored as the company's local midnight (12 Oct 21:00 UTC in summer time).
	dueLocalMidnight := time.Date(2026, 10, 13, 0, 0, 0, 0, cairo)
	// Due 13 Oct, stored as a plain date (UTC midnight).
	dueUTCMidnight := time.Date(2026, 10, 13, 0, 0, 0, 0, time.UTC)

	for _, due := range []time.Time{dueLocalMidnight, dueUTCMidnight} {
		// 13 Oct 23:30 in Cairo: still the due day.
		if dueDayPassed(due, time.Date(2026, 10, 13, 23, 30, 0, 0, cairo), cairo) {
			t.Errorf("due %s: flagged overdue on its own due day", due)
		}
		// 14 Oct 00:30 in Cairo (13 Oct 21:30 UTC): the due day is over there,
		// although the server's UTC day is still the 13th.
		if !dueDayPassed(due, time.Date(2026, 10, 14, 0, 30, 0, 0, cairo), cairo) {
			t.Errorf("due %s: not overdue after the company's day ended", due)
		}
	}
	// The old rule compared with the UTC day: an invoice due 13 Oct at the
	// company's local midnight was flagged from 00:00 UTC on the 13th.
	if dueDayPassed(dueLocalMidnight, time.Date(2026, 10, 13, 9, 0, 0, 0, cairo), cairo) {
		t.Error("an invoice due today (local midnight) is overdue in the morning of its due day")
	}
}

// A plain date is that day everywhere: in Chicago, where UTC midnight is still
// the evening before, an invoice due 13 Oct is not late on the 13th.
func TestDueDayPassedWestOfLondon(t *testing.T) {
	chicago, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Skip("no tz database")
	}
	due := time.Date(2026, 10, 13, 0, 0, 0, 0, time.UTC)
	if dueDayPassed(due, time.Date(2026, 10, 13, 20, 0, 0, 0, chicago), chicago) {
		t.Error("late on the day it is due")
	}
	if !dueDayPassed(due, time.Date(2026, 10, 14, 0, 5, 0, 0, chicago), chicago) {
		t.Error("not late the day after")
	}
}

func TestTaskPastDue(t *testing.T) {
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Skip("no tz database")
	}
	dateOnly := time.Date(2026, 10, 13, 0, 0, 0, 0, time.UTC) // "due 13 Oct"
	if taskPastDue(dateOnly, time.Date(2026, 10, 13, 9, 0, 0, 0, cairo), cairo) {
		t.Error("a task due today (date only) is overdue at 09:00 of that day")
	}
	if !taskPastDue(dateOnly, time.Date(2026, 10, 14, 0, 5, 0, 0, cairo), cairo) {
		t.Error("a task due yesterday (date only) is not overdue")
	}
	withTime := time.Date(2026, 10, 13, 15, 0, 0, 0, cairo) // due 15:00
	if taskPastDue(withTime, time.Date(2026, 10, 13, 14, 59, 0, 0, cairo), cairo) {
		t.Error("a task due at 15:00 is overdue at 14:59")
	}
	if !taskPastDue(withTime, time.Date(2026, 10, 13, 15, 1, 0, 0, cairo), cairo) {
		t.Error("a task due at 15:00 is not overdue at 15:01")
	}
	if !taskPastDue(withTime, time.Date(2026, 10, 13, 15, 1, 0, 0, cairo), nil) {
		t.Error("a nil location reads as UTC")
	}
}
