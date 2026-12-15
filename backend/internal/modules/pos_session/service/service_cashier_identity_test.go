package service

import "testing"

func TestMatchResolvedBadgeUser(t *testing.T) {
	got, err := matchResolvedBadgeUser("", "user-1", "missing", "mismatch")
	if err != nil || got != "user-1" {
		t.Fatalf("adopt = %q %v", got, err)
	}
	got, err = matchResolvedBadgeUser("USER-1", "user-1", "missing", "mismatch")
	if err != nil || got != "USER-1" {
		t.Fatalf("match = %q %v", got, err)
	}
	if _, err := matchResolvedBadgeUser("other", "user-1", "missing", "mismatch"); err == nil {
		t.Fatal("expected mismatch")
	}
	if _, err := matchResolvedBadgeUser("", "", "missing", "mismatch"); err == nil {
		t.Fatal("expected missing badge")
	}
}
