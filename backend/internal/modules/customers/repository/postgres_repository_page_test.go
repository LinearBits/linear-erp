package repository

import "testing"

func TestPositivePageLimit(t *testing.T) {
	if positivePageLimit(0, 100) != 100 || positivePageLimit(-1, 50) != 50 {
		t.Fatal("non-positive limits should use the fallback")
	}
	if positivePageLimit(25, 100) != 25 {
		t.Fatal("positive limit should be kept")
	}
}
