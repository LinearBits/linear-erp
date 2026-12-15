package repository

import (
	"context"
	"testing"
	"time"
)

// BWC-104: list/get paths apply a bounded query timeout when none is set on context.
func TestWithListQueryTimeout_AppliesDefaultWhenNoDeadline(t *testing.T) {
	ctx, cancel := withListQueryTimeout(context.Background())
	defer cancel()

	deadline, ok := ctx.Deadline()
	if !ok {
		t.Fatal("expected deadline on list/get query context")
	}
	remaining := time.Until(deadline)
	if remaining <= 0 || remaining > listQueryTimeout+time.Second {
		t.Fatalf("remaining=%v want ~%v", remaining, listQueryTimeout)
	}
}

func TestWithListQueryTimeout_PreservesExistingDeadline(t *testing.T) {
	outer, outerCancel := context.WithTimeout(context.Background(), time.Minute)
	defer outerCancel()
	outerDeadline, _ := outer.Deadline()

	ctx, cancel := withListQueryTimeout(outer)
	defer cancel()

	deadline, ok := ctx.Deadline()
	if !ok {
		t.Fatal("expected deadline")
	}
	if !deadline.Equal(outerDeadline) {
		t.Fatalf("expected parent deadline preserved, got %v want %v", deadline, outerDeadline)
	}
}
