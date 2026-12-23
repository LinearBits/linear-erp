package online

import (
	"testing"
	"time"
)

func clockTimes(times []time.Time) string {
	s := ""
	for _, t := range times {
		s += t.Format("15:04 ")
	}
	return s
}

func TestStartsFollowHoursNoticeAndWhoIsFree(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	monday := time.Date(2027, 3, 1, 0, 0, 0, 0, loc)
	at := func(h, m int) time.Time { return time.Date(2027, 3, 1, h, m, 0, 0, loc) }
	base := offer{
		service: "cut", length: 45 * time.Minute, capacity: 1, step: 30 * time.Minute, loc: loc, staff: []string{"sara", "omar"},
		hours:    []Hours{{Day: 1, From: "09:00", To: "11:00"}, {Day: 1, From: "14:00", To: "15:00"}, {Day: 2, From: "09:00", To: "10:00"}},
		earliest: at(0, 0), latest: at(23, 0),
	}
	for _, tc := range []struct {
		name string
		edit func(*offer)
		want string
	}{
		{"a visit must end by closing time", func(*offer) {}, "09:00 09:30 10:00 14:00 "},
		{"notice", func(o *offer) { o.earliest = at(9, 40) }, "10:00 14:00 "},
		{"one of two is busy", func(o *offer) {
			o.taken = []session{{staff: "sara", service: "color", start: at(9, 0), end: at(11, 0)}}
		}, "09:00 09:30 10:00 14:00 "},
		{"both are busy with other services", func(o *offer) {
			o.taken = []session{{staff: "sara", service: "color", start: at(9, 0), end: at(10, 0)}, {staff: "omar", service: "wash", start: at(9, 0), end: at(10, 0)}}
		}, "10:00 14:00 "},
		{"a booking nobody was named for takes somebody", func(o *offer) {
			o.staff = []string{"sara"}
			o.taken = []session{{service: "color", start: at(9, 0), end: at(10, 0)}}
		}, "10:00 14:00 "},
		{"somebody who is not on the page does not matter", func(o *offer) {
			o.taken = []session{{staff: "lina", start: at(9, 0), end: at(15, 0)}}
		}, "09:00 09:30 10:00 14:00 "},
		{"a holiday", func(o *offer) { o.closed = map[string]bool{"2027-03-01": true} }, ""},
	} {
		o := base
		tc.edit(&o)
		if got := clockTimes(o.starts(monday)); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestAGroupServiceFillsOneSessionFirst(t *testing.T) {
	start := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	o := offer{service: "yoga", length: time.Hour, capacity: 2, step: time.Hour, loc: time.UTC, staff: []string{"sara", "omar"},
		taken: []session{{staff: "omar", service: "yoga", start: start, end: start.Add(time.Hour)}}}
	if got := o.freeStaff(start); got != "omar" {
		t.Fatalf("second guest goes to %q, want the running session", got)
	}
	o.taken = append(o.taken, o.taken[0])
	if got := o.freeStaff(start); got != "sara" {
		t.Fatalf("third guest goes to %q, want a new session", got)
	}
}

func TestSkippedHourIsNotOffered(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2027, 3, 28, 0, 0, 0, 0, loc)
	o := offer{service: "s", length: 30 * time.Minute, step: 30 * time.Minute, loc: loc, staff: []string{"a"},
		hours: []Hours{{Day: 0, From: "01:30", To: "04:00"}}, earliest: day, latest: day.Add(24 * time.Hour)}
	if got := clockTimes(o.starts(day)); got != "01:30 03:00 03:30 " {
		t.Fatalf("starts = %q", got)
	}
}

func TestCheckHours(t *testing.T) {
	for _, bad := range [][]Hours{
		{{Day: 7, From: "09:00", To: "10:00"}},
		{{Day: 1, From: "10:00", To: "09:00"}},
		{{Day: 1, From: "9am", To: "10:00"}},
		{{Day: 1, From: "09:00", To: "12:00"}, {Day: 1, From: "11:00", To: "13:00"}},
	} {
		if _, err := checkHours(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
	got, err := checkHours([]Hours{{Day: 2, From: "09:00", To: "24:00"}, {Day: 1, From: "13:00", To: "17:00"}, {Day: 1, From: "09:00", To: "12:00"}})
	if err != nil || got[0].From != "09:00" || got[2].Day != 2 {
		t.Fatalf("hours = %v, %v", got, err)
	}
}
