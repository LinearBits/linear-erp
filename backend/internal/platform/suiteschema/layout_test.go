package suiteschema

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/suites"
)

func TestParseLayoutDefaultsToEverySuite(t *testing.T) {
	for _, raw := range []string{"", "  ", "all", "*", "ALL"} {
		layout, err := ParseLayout(raw)
		if err != nil {
			t.Fatalf("ParseLayout(%q): %v", raw, err)
		}
		if !layout.Full() || len(layout) != len(suites.Catalog()) {
			t.Fatalf("ParseLayout(%q) = %v, want every suite", raw, layout)
		}
	}
	none, err := ParseLayout("none")
	if err != nil || len(none) != 0 || none.Full() {
		t.Fatalf("ParseLayout(none) = %v, %v; want no suite", none, err)
	}
	some, err := ParseLayout("automation, crm-ops")
	if err != nil || len(some) != 2 || !some[suites.SuiteID("crmops")] || some.Full() {
		t.Fatalf("ParseLayout(automation, crm-ops) = %v, %v", some, err)
	}
	if _, err := ParseLayout("automation,warehouse"); err == nil {
		t.Fatal("an unknown suite must be refused")
	}
}

func TestDecoupleFollowsTheLayoutUnlessSet(t *testing.T) {
	full, _ := ParseLayout("all")
	partial, _ := ParseLayout("automation,analytics")
	cases := []struct {
		env    string
		layout Layout
		want   bool
	}{
		{"", full, true},
		{"", partial, false},
		{"", Layout{}, false},
		{"0", full, false},
		{"off", full, false},
		{"1", partial, true},
		{"true", Layout{}, true},
	}
	for _, c := range cases {
		t.Setenv(EnvDecoupleFKs, c.env)
		got, err := DecoupleFromEnv(c.layout)
		if err != nil || got != c.want {
			t.Fatalf("%s=%q with %v: got %v, %v; want %v", EnvDecoupleFKs, c.env, c.layout, got, err, c.want)
		}
	}
	t.Setenv(EnvDecoupleFKs, "maybe")
	if _, err := DecoupleFromEnv(full); err == nil {
		t.Fatal("an unreadable value must be refused, not guessed")
	}
}
