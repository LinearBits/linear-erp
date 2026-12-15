package config

import "testing"

func TestParseEnv(t *testing.T) {
	for _, name := range []string{"development", "test", "staging", "production"} {
		if e, err := ParseEnv(name); err != nil || string(e) != name {
			t.Fatalf("ParseEnv(%q) = %q, %v", name, e, err)
		}
	}
	for _, bad := range []string{"", "dev", "prod", "local", "stage", "Production", " production "} {
		if _, err := ParseEnv(bad); err == nil {
			t.Fatalf("ParseEnv(%q) should fail", bad)
		}
	}
}

func TestProcessEnvFailsClosed(t *testing.T) {
	for _, raw := range []string{"", "prod", "qa"} {
		t.Setenv("APP_ENV", raw)
		if got := ProcessEnv(); got != EnvProduction {
			t.Fatalf("APP_ENV=%q: ProcessEnv() = %q, want production", raw, got)
		}
	}
	t.Setenv("APP_ENV", "test")
	if got := ProcessEnv(); got != EnvTest {
		t.Fatalf("ProcessEnv() = %q, want test", got)
	}
}

func TestEnvClassification(t *testing.T) {
	cases := []struct {
		env                                            Env
		development, local, productionLike, production bool
	}{
		{EnvDevelopment, true, true, false, false},
		{EnvTest, false, true, false, false},
		{EnvStaging, false, false, true, false},
		{EnvProduction, false, false, true, true},
	}
	for _, c := range cases {
		if c.env.IsDevelopment() != c.development || c.env.IsLocal() != c.local ||
			c.env.IsProductionLike() != c.productionLike || c.env.IsProduction() != c.production {
			t.Fatalf("classification of %q is wrong", c.env)
		}
	}
}
