package repository

import "testing"

func TestValidateKeysetCursor(t *testing.T) {
	if err := validateKeysetCursor(""); err != nil {
		t.Fatalf("empty cursor should be valid: %v", err)
	}
	if err := validateKeysetCursor("3fe04af4-c111-55e1-950d-90b8d9fd3534"); err != nil {
		t.Fatalf("numeric id cursor should be valid: %v", err)
	}
	if err := validateKeysetCursor("bad cursor!"); err == nil {
		t.Fatal("expected invalid cursor error")
	}
}

func TestCursorHasMore(t *testing.T) {
	items := []map[string]any{{"id": "1"}, {"id": "2"}, {"id": "3"}}
	page, remaining := cursorHasMore(items, 2)
	if len(page) != 2 || remaining != 1 {
		t.Fatalf("page=%d remaining=%d, want 2 and 1", len(page), remaining)
	}
}

// TestListWithCursorFetchLimitContract documents ListWithCursor's limit+1 over-fetch
// (fetchLimit := limit + 1 in postgres_entity_list.go) used to compute has_more via remaining.
func TestListWithCursorFetchLimitContract(t *testing.T) {
	const limit int32 = 50
	fetchLimit := limit + 1
	rows := make([]map[string]any, fetchLimit)
	for i := range rows {
		rows[i] = map[string]any{"id": i + 1}
	}
	page, remaining := cursorHasMore(rows, limit)
	if int32(len(page)) != limit {
		t.Fatalf("page len=%d, want %d", len(page), limit)
	}
	if remaining != 1 {
		t.Fatalf("remaining=%d, want 1 when fetchLimit=limit+1", remaining)
	}
}
