package session

import "testing"

func TestNormalizeTenantWorkspaceInput(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"  HTTPS://Acme.Example.COM/path ", "acme.example.com"},
		{"http://tenant.io?q=1", "tenant.io"},
		{"", ""},
		{" plain ", "plain"},
	}
	for _, tc := range tests {
		if got := NormalizeTenantWorkspaceInput(tc.in); got != tc.want {
			t.Fatalf("NormalizeTenantWorkspaceInput(%q)=%q want %q", tc.in, got, tc.want)
		}
	}
}
