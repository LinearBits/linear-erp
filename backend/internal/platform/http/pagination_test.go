package http

import "testing"

func TestPageRequest_Normalize(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		p          PageRequest
		wantLimit  int32
		wantOffset int32
	}{
		{"defaults", PageRequest{Page: 0, Size: 0}, DefaultPageSize, 0},
		{"page2", PageRequest{Page: 2, Size: 10}, 10, 10},
		{"caps_size", PageRequest{Page: 1, Size: 9999}, MaxPageSize, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			lim, off := tt.p.Normalize()
			if lim != tt.wantLimit || off != tt.wantOffset {
				t.Fatalf("Normalize() = (%d,%d) want (%d,%d)", lim, off, tt.wantLimit, tt.wantOffset)
			}
		})
	}
}

func TestPageRequest_NormalizedSize(t *testing.T) {
	t.Parallel()
	if got := (PageRequest{Size: -1}).NormalizedSize(); got != DefaultPageSize {
		t.Fatalf("got %d", got)
	}
	if got := (PageRequest{Size: MaxPageSize + 10}).NormalizedSize(); got != MaxPageSize {
		t.Fatalf("got %d", got)
	}
}

func TestPageRequest_NormalizedPage(t *testing.T) {
	t.Parallel()
	if got := (PageRequest{Page: 0}).NormalizedPage(); got != 1 {
		t.Fatalf("got %d", got)
	}
}
