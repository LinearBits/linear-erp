package companyday

import (
	"context"
	"errors"
	"testing"
	"time"
)

type companies map[string]map[string]any

func (c companies) Get(_ context.Context, _ string, id string) (map[string]any, error) {
	if row, ok := c[id]; ok {
		return row, nil
	}
	return nil, errors.New("not found")
}

func TestToday_FollowsTheCompanysTimezone(t *testing.T) {
	// 22:30 UTC on 2 March is already 3 March in Cairo.
	now := time.Date(2030, 3, 2, 22, 30, 0, 0, time.UTC)
	reader := companies{"cairo": {"timezone": "Africa/Cairo"}, "none": {}, "bad": {"timezone": "Mars/Base"}}
	for id, want := range map[string]string{"cairo": "2030-03-03", "none": "2030-03-02", "bad": "2030-03-02", "missing": "2030-03-02"} {
		if got := TodayString(context.Background(), reader, id, now); got != want {
			t.Errorf("%s: got %s, want %s", id, got, want)
		}
	}
	if got := Today(context.Background(), nil, "cairo", now); !got.Equal(time.Date(2030, 3, 2, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("nil reader: got %v", got)
	}
}
