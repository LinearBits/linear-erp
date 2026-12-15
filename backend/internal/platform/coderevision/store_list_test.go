package coderevision

import "testing"

func TestRevisionListHelpers(t *testing.T) {
	if revisionListLimit(0) != 50 || revisionListLimit(200) != 50 || revisionListLimit(10) != 10 {
		t.Fatalf("limit = %d", revisionListLimit(10))
	}
	query, args, next := appendRevisionStatusFilter("SELECT 1", nil, 5, ListOptions{Status: StatusPublished})
	if next != 6 || len(args) != 1 || query == "SELECT 1" {
		t.Fatalf("query=%s args=%v next=%d", query, args, next)
	}
	pending, pendingArgs, pendingNext := appendRevisionStatusFilter("SELECT 1", nil, 5, ListOptions{OnlyPending: true})
	if pendingNext != 5 || len(pendingArgs) != 0 || pending == "SELECT 1" {
		t.Fatalf("pending=%s", pending)
	}
}
