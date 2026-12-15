package http

import (
	"testing"
)

func TestDeriveTenantSubdomain(t *testing.T) {
	tests := []struct {
		name       string
		host       string
		baseDomain string
		want       string
	}{
		// Standard tenant subdomain
		{
			name:       "standard tenant on apex",
			host:       "acme.linearbits.com",
			baseDomain: "linearbits.com",
			want:       "acme",
		},
		{
			name:       "standard tenant on localhost",
			host:       "acme.localhost",
			baseDomain: "",
			want:       "acme",
		},
		// Edge cases
		{
			name:       "empty host",
			host:       "",
			baseDomain: "linearbits.com",
			want:       "",
		},
		{
			name:       "bare localhost",
			host:       "localhost",
			baseDomain: "",
			want:       "",
		},
		{
			name:       "pos.localhost treated as ordinary two-label host",
			host:       "pos.localhost",
			baseDomain: "",
			want:       "pos",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := deriveTenantSubdomain(tt.host, tt.baseDomain)
			if got != tt.want {
				t.Errorf("deriveTenantSubdomain(%q, %q) = %q; want %q", tt.host, tt.baseDomain, got, tt.want)
			}
		})
	}
}
