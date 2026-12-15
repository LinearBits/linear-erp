package core

import "testing"

func TestWorkflowListWindow(t *testing.T) {
	page, size := workflowListWindow("0", "bad")
	if page != 1 || size != 20 {
		t.Fatalf("defaults = %d %d", page, size)
	}
	page, size = workflowListWindow("2", "500")
	if page != 2 || size != 200 {
		t.Fatalf("capped = %d %d", page, size)
	}
	page, size = workflowListWindow("3", "15")
	if page != 3 || size != 15 {
		t.Fatalf("kept = %d %d", page, size)
	}
}
