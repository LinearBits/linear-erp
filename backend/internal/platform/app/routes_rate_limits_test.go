package app

import "testing"

func TestMergeFunctionRateLimits(t *testing.T) {
	base := map[string]int{"login": 10, "health": 100}
	overrides := map[string]int{"login": 5, "signup": 3, "ignored": 0}
	out := mergeFunctionRateLimits(base, overrides)
	if out["login"] != 5 || out["health"] != 100 || out["signup"] != 3 {
		t.Fatalf("got %#v", out)
	}
	if _, ok := out["ignored"]; ok {
		t.Fatal("zero override should be skipped")
	}
}
