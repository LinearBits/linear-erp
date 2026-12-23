package service

import (
	"testing"
	"time"
)

func TestLayawayDay(t *testing.T) {
	today := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		asked, want string
		refused     bool
	}{
		{asked: " ", want: ""},
		{asked: "2026-03-10", want: "2026-03-10"},
		{asked: "2026-04-01", want: "2026-04-01"},
		{asked: "2026-03-09", refused: true},
		{asked: "10/03/2026", refused: true},
	} {
		got, err := layawayDay(c.asked, today)
		if (err != nil) != c.refused || got != c.want {
			t.Errorf("layawayDay(%q) = %q, %v", c.asked, got, err)
		}
	}
}
