package pagination

import "testing"

func TestWantsTotal(t *testing.T) {
	if WantsTotal(nil) {
		t.Fatal("nil filters should not want total")
	}
	if WantsTotal(map[string]any{"__skip_total": true}) {
		t.Fatal("skip_total should win")
	}
	if !WantsTotal(map[string]any{"include_total": true}) {
		t.Fatal("include_total should request total")
	}
}
