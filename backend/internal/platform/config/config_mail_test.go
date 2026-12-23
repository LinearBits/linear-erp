package config

import (
	"slices"
	"testing"
)

func TestReservedSenderNames(t *testing.T) {
	for raw, want := range map[string][]string{
		"ERP Escape, LinearBits": {"ERP Escape", "LinearBits"},
		" None ":                 nil,
	} {
		if got := reservedSenderNames(raw); !slices.Equal(got, want) {
			t.Errorf("%q: got %q", raw, got)
		}
	}
}
