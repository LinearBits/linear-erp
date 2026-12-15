package constants

import "testing"

func TestListLimits(t *testing.T) {
	if DefaultListSize <= 0 || MaxListSize < DefaultListSize {
		t.Fatal()
	}
	if DefaultSearchLimit <= 0 || MaxSearchLimit < DefaultSearchLimit {
		t.Fatal()
	}
}
