package secretrekey

import "testing"

func TestAllPINsNamesEachOnce(t *testing.T) {
	seen, last := 0, ""
	for pin := range allPINs() {
		if len(pin) > 5 {
			break
		}
		if s := string(pin); len(s) == len(last) && s <= last {
			t.Fatalf("%q follows %q", s, last)
		}
		seen, last = seen+1, string(pin)
	}
	if seen != 110_000 || last != "99999" {
		t.Fatalf("saw %d PINs of 4 and 5 digits, the last %q", seen, last)
	}
}
