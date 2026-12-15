package setupadmin

import "testing"

func TestEnabled(t *testing.T) {
	cases := []struct {
		appEnv, allow string
		want          bool
	}{
		{"development", "true", true},
		{"test", "true", true},
		{"development", "", false},
		{"staging", "true", false},
		{"production", "true", false},
		{"", "true", false},
		{"prod", "true", false},
	}
	for _, c := range cases {
		t.Setenv("APP_ENV", c.appEnv)
		t.Setenv("ALLOW_SETUP_ADMIN", c.allow)
		if got := Enabled(); got != c.want {
			t.Errorf("APP_ENV=%q ALLOW_SETUP_ADMIN=%q: Enabled()=%v, want %v", c.appEnv, c.allow, got, c.want)
		}
	}
}
