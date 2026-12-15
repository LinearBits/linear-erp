package postgres

import (
	"testing"
	"time"
)

func TestTextOptional(t *testing.T) {
	if TextOptional("").Valid {
		t.Fatal("empty should be invalid")
	}
	got := TextOptional("  hello ")
	if !got.Valid || got.String != "hello" {
		t.Fatalf("%#v", got)
	}
}

func TestUUIDOptional(t *testing.T) {
	if UUIDOptional("").Valid {
		t.Fatal("empty invalid")
	}
	id := "550e8400-e29b-41d4-a716-446655440000"
	got := UUIDOptional(id)
	if !got.Valid {
		t.Fatal("expected valid uuid")
	}
}

func TestNumericFromFloat64(t *testing.T) {
	n := NumericFromFloat64(12.5)
	if !n.Valid {
		t.Fatal("expected valid numeric")
	}
}

func TestValidateOrderBy(t *testing.T) {
	if err := validateOrderBy("created_at DESC NULLS LAST, id"); err != nil {
		t.Fatal(err)
	}
	if err := validateOrderBy("drop; table"); err == nil {
		t.Fatal("expected error")
	}
}

func TestTimestamptzFromTime(t *testing.T) {
	if TimestamptzFromTime(time.Time{}).Valid {
		t.Fatal("zero should be invalid")
	}
	got := TimestamptzFromTime(time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC))
	if !got.Valid {
		t.Fatal("expected valid timestamptz")
	}
}

func TestTimestamptzFromPtr(t *testing.T) {
	if TimestamptzFromPtr(nil).Valid {
		t.Fatal("nil should be invalid")
	}
	ts := time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)
	got := TimestamptzFromPtr(&ts)
	if !got.Valid {
		t.Fatal("expected valid timestamptz")
	}
}
