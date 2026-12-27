package online

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestWhatACustomerMayDoWithTheirBooking(t *testing.T) {
	now := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	s := New(depstest.Complete(pluginkit.ServiceDeps{Clock: pluginkit.FixedClock{Fixed: now}}), nil)
	page := &Page{Open: true, ServiceIDs: []string{"cut"}, NoticeHours: 2}
	for _, tc := range []struct {
		name, status string
		start        time.Duration
		change       bool
		why          string
	}{
		{"booked", "scheduled", 5 * time.Hour, true, ""},
		{"booked, too close", "confirmed", time.Hour, false, "It is too late to change this booking here. Please contact us directly."},
		{"set back to a draft", "draft", 5 * time.Hour, false, "We still have to confirm this booking. Please contact us directly to change it."},
		{"never confirmed", "draft", -time.Hour, false, ""},
		{"cancelled", "cancelled", 5 * time.Hour, false, ""},
	} {
		v := visitRow{service: "cut", status: tc.status, start: now.Add(tc.start)}
		cancel, move, why := s.allowed(context.Background(), v, page)
		if cancel != tc.change || move != tc.change || why != tc.why {
			t.Errorf("%s: cancel %v, move %v, %q", tc.name, cancel, move, why)
		}
	}
}
