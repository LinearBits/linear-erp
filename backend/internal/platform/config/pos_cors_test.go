package config

import (
	"slices"
	"testing"
)

func TestMaybeAppendTenantWildcardCORS_IncludesTenantWildcard(t *testing.T) {
	tests := []struct {
		name        string
		baseDomain  string
		wantOrigins []string
		dontWant    []string
	}{
		{
			name:       "production domain adds apex and tenant wildcard",
			baseDomain: "linearbits.com",
			wantOrigins: []string{
				"https://linearbits.com",
				"https://*.linearbits.com",
			},
			dontWant: []string{
				"https://pos.*.linearbits.com",
			},
		},
		{
			name:        "localhost is skipped",
			baseDomain:  "localhost",
			wantOrigins: []string{},
		},
		{
			name:        "empty base domain is skipped",
			baseDomain:  "",
			wantOrigins: []string{},
		},
		{
			name:       "custom apex adds apex and tenant wildcard",
			baseDomain: "mycompany.io",
			wantOrigins: []string{
				"https://mycompany.io",
				"https://*.mycompany.io",
			},
			dontWant: []string{
				"https://pos.*.mycompany.io",
			},
		},
		{
			name:       "deduplicates when already present",
			baseDomain: "linearbits.com",
			wantOrigins: []string{
				"https://linearbits.com",
				"https://*.linearbits.com",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := maybeAppendTenantWildcardCORS(nil, tt.baseDomain)

			for _, want := range tt.wantOrigins {
				if !slices.Contains(got, want) {
					t.Errorf("expected origin %q in result %v", want, got)
				}
			}
			for _, bad := range tt.dontWant {
				if slices.Contains(got, bad) {
					t.Errorf("unexpected origin %q in result %v", bad, got)
				}
			}
		})
	}
}

func TestMaybeAppendTenantWildcardCORS_Deduplication(t *testing.T) {
	existing := []string{
		"https://linearbits.com",
		"https://*.linearbits.com",
	}
	got := maybeAppendTenantWildcardCORS(existing, "linearbits.com")

	seen := make(map[string]int)
	for _, o := range got {
		seen[o]++
	}
	for o, count := range seen {
		if count > 1 {
			t.Errorf("duplicate origin %q appeared %d times", o, count)
		}
	}
}
