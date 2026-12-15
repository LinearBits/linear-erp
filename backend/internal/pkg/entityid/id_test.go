package entityid

import (
	"strings"
	"testing"
)

func TestValidateParam_acceptsKnownFormats(t *testing.T) {
	t.Parallel()

	cases := []string{
		"3fe04af4-c111-55e1-950d-90b8d9fd3534",
		"sess-138e74fb-ed0a-436d-a36d-a3bf073cd68f",
		"cpn-noor-welcome10",
		"lp-noor-points-rewards",
		"ur-dev-noor-ahmed-manager",
		"AED",
		"plt-wf-approval-discount-approval",
		"ses-1773963638509-4038",
		strings.Repeat("a", 128),
	}
	for _, id := range cases {
		got, err := ValidateParam("id", id)
		if err != nil {
			t.Fatalf("ValidateParam(%q): %v", id, err)
		}
		if got != id {
			t.Fatalf("ValidateParam(%q) = %q, want unchanged", id, got)
		}
	}
	if got, err := ValidateParam("id", "  cc-noor-admin "); err != nil || got != "cc-noor-admin" {
		t.Fatalf("ValidateParam trims: got %q, %v", got, err)
	}
}

func TestValidateParam_rejectsMalformed(t *testing.T) {
	t.Parallel()

	cases := []string{
		"",
		"   ",
		"-leading-dash",
		"has space",
		"semi;colon",
		"quote'd",
		"slash/id",
		"percent%20",
		strings.Repeat("a", 129),
	}
	for _, id := range cases {
		if _, err := ValidateParam("id", id); err == nil {
			t.Fatalf("ValidateParam(%q): expected error", id)
		}
	}
}
