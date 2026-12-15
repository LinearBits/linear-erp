package ipallowlist

import "testing"

func TestIsAllowed_EmptyCIDRsAllowsAll(t *testing.T) {
	if !IsAllowed("203.0.113.1", nil) {
		t.Fatal("expected allow when no CIDRs")
	}
}

func TestIsAllowed_MatchingCIDR(t *testing.T) {
	if !IsAllowed("10.0.0.5", []string{"10.0.0.0/8"}) {
		t.Fatal("expected allow inside CIDR")
	}
	if IsAllowed("203.0.113.1", []string{"10.0.0.0/8"}) {
		t.Fatal("expected deny outside CIDR")
	}
}

func TestNormalizeCIDRs_DropsInvalid(t *testing.T) {
	got := NormalizeCIDRs([]string{" 10.0.0.0/8 ", "not-a-cidr", ""})
	if len(got) != 1 || got[0] != "10.0.0.0/8" {
		t.Fatalf("unexpected: %#v", got)
	}
}
