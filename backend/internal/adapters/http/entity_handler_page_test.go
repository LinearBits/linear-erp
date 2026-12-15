package http

import "testing"

func TestResolveRequestedPage(t *testing.T) {
	size, page, err := resolveRequestedPage(0, 25, 0)
	if err != nil || size != 25 || page != 1 {
		t.Fatalf("defaults = %d %d %v", size, page, err)
	}
	size, page, err = resolveRequestedPage(10, 25, 3)
	if err != nil || size != 10 || page != 3 {
		t.Fatalf("kept = %d %d %v", size, page, err)
	}
	if _, _, err = resolveRequestedPage(10, 25, maxPage+1); err == nil {
		t.Fatal("expected page cap error")
	}
}
