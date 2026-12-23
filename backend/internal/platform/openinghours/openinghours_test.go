package openinghours

import (
	"testing"
	"time"
)

func TestCheck(t *testing.T) {
	for _, bad := range [][]Hours{
		{{Day: 7, From: "09:00", To: "10:00"}},
		{{Day: 1, From: "10:00", To: "09:00"}},
		{{Day: 1, From: "9am", To: "10:00"}},
		{{Day: 1, From: "09:00", To: "12:00"}, {Day: 1, From: "11:00", To: "13:00"}},
	} {
		if _, err := Check(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
	got, err := Check([]Hours{{Day: 2, From: "09:00", To: "24:00"}, {Day: 1, From: "13:00", To: "17:00"}, {Day: 1, From: "09:00", To: "12:00"}})
	if err != nil || got[0].From != "09:00" || got[2].Day != 2 {
		t.Fatalf("hours = %v, %v", got, err)
	}
}

func TestWithinAndTimes(t *testing.T) {
	loc, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Fatal(err)
	}
	// 2027-03-01 is a Monday. Open Monday evening until midnight and on into Tuesday.
	hours := []Hours{{Day: 1, From: "18:00", To: "24:00"}, {Day: 2, From: "00:00", To: "01:00"}, {Day: 6, From: "10:00", To: "24:00"}}
	at := func(day, h, m int) time.Time { return time.Date(2027, 3, day, h, m, 0, 0, loc) }
	for _, tc := range []struct {
		at   time.Time
		want bool
	}{
		{at(1, 17, 59), false}, {at(1, 18, 0), true}, {at(1, 23, 59), true}, {at(2, 0, 0), true}, {at(2, 1, 0), true}, {at(2, 1, 1), false},
		// Saturday's last minute is Sunday's midnight, and only that.
		{at(7, 0, 0), true}, {at(7, 0, 1), false},
	} {
		if got := Within(hours, tc.at.UTC(), loc); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.at, got, tc.want)
		}
	}
	times := Times(hours, at(1, 23, 20), at(2, 23, 20), 30*time.Minute, loc)
	got := ""
	for _, v := range times {
		got += v.In(loc).Format("15:04 ")
	}
	if got != "23:30 00:00 00:30 01:00 " {
		t.Fatalf("times = %q", got)
	}
}
