package service

import "testing"

func TestPosSessionPayloadString(t *testing.T) {
	t.Parallel()
	payload := map[string]any{"register_id": "  reg-1  ", "other": 42.0}
	if got := posSessionPayloadString(payload, "missing", "register_id"); got != "reg-1" {
		t.Fatalf("got %q", got)
	}
	if posSessionPayloadString(nil, "x") != "" {
		t.Fatal("nil payload should return empty")
	}
	if got := posSessionPayloadString(map[string]any{"n": float64(7)}, "n"); got != "7" {
		t.Fatalf("float formatting: got %q", got)
	}
}

func TestInt32ClampedFunc(t *testing.T) {
	t.Parallel()
	if int32ClampedFunc(-1) != 0 {
		t.Fatal("negative should clamp to 0")
	}
	if int32ClampedFunc(100) != 100 {
		t.Fatal("normal value should pass through")
	}
}
