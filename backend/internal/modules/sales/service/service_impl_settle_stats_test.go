package service

import "testing"

func TestLoyaltyCoverageValue(t *testing.T) {
	// Without an active program that values points they are worth nothing.
	if got := loyaltyCoverageValue(100, 0); got != 0 {
		t.Fatalf("no program = %v", got)
	}
	if got := loyaltyCoverageValue(10, 0.05); got != 0.5 {
		t.Fatalf("program rate = %v", got)
	}
}
