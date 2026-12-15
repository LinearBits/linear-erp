package approval

import (
	"errors"
	"strings"
	"testing"
)

func TestRefusalMessage(t *testing.T) {
	if RefusalMessage(nil) != "" {
		t.Fatal("nil error must have no message")
	}
	for err, want := range map[error]string{
		ErrBinding:                      "different operation",
		ErrUsed:                         "already been used",
		ErrExpired:                      "expired",
		ErrScope:                        "another company",
		ErrNoKey:                        "not configured",
		ErrInvalid:                      "invalid",
		errors.New("redis unreachable"): "try again",
	} {
		if got := RefusalMessage(err); !strings.Contains(got, want) {
			t.Errorf("RefusalMessage(%v) = %q, want it to mention %q", err, got, want)
		}
	}
}
