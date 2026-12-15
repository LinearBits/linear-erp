package pluginkit

import "testing"

func TestEffectiveEnabledByDefault(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		m    Manifest
		want bool
	}{
		{name: "core_always", m: Manifest{Core: true, CatalogStatus: "promoted", EnabledByDefault: false}, want: true},
		{name: "production_flag_true", m: Manifest{CatalogStatus: "production", EnabledByDefault: true}, want: true},
		{name: "production_flag_false", m: Manifest{CatalogStatus: "production", EnabledByDefault: false}, want: false},
		{name: "empty_status_flag_true", m: Manifest{EnabledByDefault: true}, want: true},
		{name: "promoted_ignores_flag", m: Manifest{CatalogStatus: "promoted", EnabledByDefault: true}, want: false},
		{name: "scaffold_ignores_flag", m: Manifest{CatalogStatus: "scaffold", EnabledByDefault: true}, want: false},
		{name: "planned_ignores_flag", m: Manifest{CatalogStatus: "planned", EnabledByDefault: true}, want: false},
		{name: "beta_honours_flag", m: Manifest{CatalogStatus: "beta", EnabledByDefault: true}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := EffectiveEnabledByDefault(tc.m); got != tc.want {
				t.Fatalf("EffectiveEnabledByDefault()=%v want %v", got, tc.want)
			}
		})
	}
}
