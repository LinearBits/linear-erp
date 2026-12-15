package jobs

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

func TestParseTimeUTC(t *testing.T) {
	t.Parallel()
	ts, err := parseTimeUTC("2024-06-01T12:30:00Z")
	if err != nil {
		t.Fatal(err)
	}
	if ts.UTC().Hour() != 12 {
		t.Fatalf("hour %d", ts.Hour())
	}
}

func TestParseTimeUTC_invalid(t *testing.T) {
	t.Parallel()
	_, err := parseTimeUTC("not-a-time")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestStringify(t *testing.T) {
	t.Parallel()
	if conv.AsString("x") != "x" || conv.AsString(1) != "" {
		t.Fatal()
	}
}
