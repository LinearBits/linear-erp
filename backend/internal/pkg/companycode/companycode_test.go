package companycode

import "testing"

func TestFromName(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{"Noor Shop", "NOOR-SHOP"},
		{"Totsy Joy", "TOTSY-JOY"},
		{"متجر نور", "متجر-نور"},
		{"Café №1 (Cairo)", "CAFÉ-1-CAIRO"},
		{"", "COMP"},
		{"  ", "COMP"},
	}
	for _, tt := range tests {
		if got := FromName(tt.name); got != tt.want {
			t.Errorf("FromName(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestResolve(t *testing.T) {
	if got := Resolve(map[string]any{"code": "NOOR-SHOP", "name": "Noor Shop"}); got != "NOOR-SHOP" {
		t.Fatalf("expected stored code, got %q", got)
	}
	if got := Resolve(map[string]any{"name": "Noor Shop"}); got != "NOOR-SHOP" {
		t.Fatalf("expected derived code, got %q", got)
	}
}
