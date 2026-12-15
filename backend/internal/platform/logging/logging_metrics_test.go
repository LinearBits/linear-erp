package logging

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"
)

func TestBucketBytes(t *testing.T) {
	cases := map[int]string{
		512:     "0-1kb",
		2048:    "1-10kb",
		50_000:  "10-100kb",
		200_000: "100kb+",
	}
	for size, want := range cases {
		if got := BucketBytes(size); got != want {
			t.Errorf("BucketBytes(%d) = %q, want %q", size, got, want)
		}
	}
}

func TestStatusFamily(t *testing.T) {
	if StatusFamily(404) != "4xx" {
		t.Fatal()
	}
	if StatusFamily(0) != "unknown" {
		t.Fatal()
	}
}

func TestLatencyBucketMS(t *testing.T) {
	cases := map[int64]string{
		5:    "lt_10ms",
		25:   "10_50ms",
		100:  "50_200ms",
		500:  "200_1s",
		5000: "gt_1s",
	}
	for ms, want := range cases {
		if got := LatencyBucketMS(ms); got != want {
			t.Errorf("LatencyBucketMS(%d) = %q, want %q", ms, got, want)
		}
	}
}

func TestCallerLocation(t *testing.T) {
	loc := callerLocationFromTest()
	if loc == "" {
		t.Fatal("expected non-empty location")
	}
}

func callerLocationFromTest() string {
	return CallerLocation(1)
}

func TestClassifyDBError_Deadlock(t *testing.T) {
	err := errors.New("ERROR: deadlock detected")
	if got := ClassifyDBError(err); got != ErrorKindTransient {
		t.Fatalf("got %q", got)
	}
}

func TestRecover_SwallowsPanic(t *testing.T) {
	done := make(chan struct{})
	go func() {
		defer Recover(context.Background(), "test.recover")
		defer close(done)
		panic("boom")
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Recover did not complete")
	}
}

func TestLogPanic_DoesNotPanic(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("LogPanic panicked: %v", r)
		}
	}()
	LogPanic(context.Background(), "test", "value")
}

func TestErrorWithStackAttr(t *testing.T) {
	attrs := ErrorWithStackAttr(errors.New("db down"), "stack line 1")
	if len(attrs) != 2 {
		t.Fatalf("got %d attrs", len(attrs))
	}
}

func init() {
	// Ensure CallerLocation has a real stack frame when tests run under -race.
	runtime.GOMAXPROCS(2)
}
