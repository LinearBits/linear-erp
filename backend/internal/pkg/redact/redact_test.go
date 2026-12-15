package redact

import "testing"

func TestEmail(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"", ""},
		{"a@b.co", "***@b.co"},
		{"ab@example.com", "***@example.com"},
		{"abc@example.com", "a***@example.com"},
		{"no-at", "***"},
		{"x@y", "***@y"},
	}
	for _, tt := range tests {
		if got := Email(tt.in); got != tt.want {
			t.Errorf("Email(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestPhone(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"", ""},
		{"  +15551234567  ", "+1***4567"},
		{"12345", "***"},
		{"1234567", "12***4567"},
	}
	for _, tt := range tests {
		if got := Phone(tt.in); got != tt.want {
			t.Errorf("Phone(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
