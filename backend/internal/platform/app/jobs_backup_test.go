package app

import (
	"testing"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
)

func TestDatabaseBackupRegistrationRespectsHostOwnership(t *testing.T) {
	for _, tc := range []struct {
		name     string
		env      platformcfg.Env
		embedded bool
		want     int
	}{
		{"standalone production", platformcfg.EnvProduction, false, 1},
		{"standalone staging", platformcfg.EnvStaging, false, 1},
		{"standalone development", platformcfg.EnvDevelopment, false, 0},
		{"embedded production", platformcfg.EnvProduction, true, 0},
		{"embedded staging", platformcfg.EnvStaging, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner := jobs.NewRunner()
			registerDatabaseBackup(runner, platformcfg.Config{AppEnv: tc.env, EmbeddedMode: tc.embedded}, nil, nil)
			registered := runner.Status()
			if len(registered) != tc.want {
				t.Fatalf("registered %d jobs, want %d", len(registered), tc.want)
			}
			if tc.want == 1 && registered[0].Name != "backup" {
				t.Fatalf("registered %q, want backup", registered[0].Name)
			}
		})
	}
}
