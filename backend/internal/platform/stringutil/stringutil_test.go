package stringutil

import "testing"

func TestFirstNonEmpty(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want string
	}{
		{"first wins", []string{"  a ", "b"}, "a"},
		{"skips empty", []string{"", "  x ", ""}, "x"},
		{"all empty", []string{"", "   "}, ""},
		{"nil", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FirstNonEmpty(tt.in...); got != tt.want {
				t.Fatalf("FirstNonEmpty() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSplitName(t *testing.T) {
	tests := []struct {
		name      string
		in        string
		wantFirst string
		wantLast  string
	}{
		{"empty", "   ", "", ""},
		{"single", "Alice", "Alice", ""},
		{"first and last", "Alice Smith", "Alice", "Smith"},
		{"multiple last parts", " Alice Beth Carter ", "Alice", "Beth Carter"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			first, last := SplitName(tt.in)
			if first != tt.wantFirst || last != tt.wantLast {
				t.Fatalf("SplitName() = %q, %q; want %q, %q", first, last, tt.wantFirst, tt.wantLast)
			}
		})
	}
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		name   string
		in     string
		maxLen int
		want   string
	}{
		{"ascii shortens", "abcdef", 3, "abc"},
		{"utf8 boundary", "éclair", 1, "é"},
		{"utf8 exact rune count", "éé", 2, "éé"},
		{"non-positive preserves existing behavior", "abc", 0, "abc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Truncate(tt.in, tt.maxLen); got != tt.want {
				t.Fatalf("Truncate() = %q, want %q", got, tt.want)
			}
		})
	}
}
