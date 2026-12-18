package erp

import (
	"context"
	"testing"
)

func TestExtractSubdomainLabel(t *testing.T) {
	cases := []struct {
		name       string
		host       string
		baseDomain string
		want       string
	}{
		{name: "custom subdomain on prod base", host: "shop-alpha.linearbits.com", baseDomain: "linearbits.com", want: "shop-alpha"},
		{name: "localhost subdomain", host: "shop-beta.localhost", baseDomain: "linearbits.com", want: "shop-beta"},
		{name: "localhost subdomain with empty base", host: "cairo-cafe.localhost", baseDomain: "", want: "cairo-cafe"},
		{name: "multi-part fallback without base", host: "bakery.example.org", baseDomain: "", want: "bakery"},
		{name: "bare slug", host: "roasters", baseDomain: "linearbits.com", want: "roasters"},
		{name: "empty host", host: "", baseDomain: "linearbits.com", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := extractSubdomainLabel(tc.host, tc.baseDomain); got != tc.want {
				t.Fatalf("extractSubdomainLabel(%q, %q) = %q, want %q", tc.host, tc.baseDomain, got, tc.want)
			}
		})
	}
}

func TestResolveWorkspaceHost_NonTenantHostsReturnUnmatched(t *testing.T) {
	rt := &Runtime{appBaseDomain: "linearbits.com"}
	for _, rawHost := range []string{
		"",
		"linearbits.com",
		"https://linearbits.com:443/erp",
		"localhost",
		"localhost:5173",
		"127.0.0.1:8080",
		"www.linearbits.com",
		"api.linearbits.com",
		"app.localhost:5173",
	} {
		info, err := rt.ResolveWorkspaceHost(context.Background(), rawHost)
		if err != nil {
			t.Fatalf("ResolveWorkspaceHost(%q) unexpected error: %v", rawHost, err)
		}
		if info == nil || info.Matched {
			t.Fatalf("ResolveWorkspaceHost(%q) = %+v, want Matched=false", rawHost, info)
		}
		if info.BaseDomain != "linearbits.com" {
			t.Fatalf("ResolveWorkspaceHost(%q).BaseDomain = %q, want linearbits.com", rawHost, info.BaseDomain)
		}
	}
}
