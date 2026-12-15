package app

import (
	"context"
	"strings"
	"testing"
	"time"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestCheckRoleEnforcesRLS(t *testing.T) {
	if testing.Short() {
		t.Skip("needs INTEGRATION_DATABASE_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	admin := testutil.OpenIntegrationPool(t, ctx) // a superuser in every test setup
	if err := checkRoleEnforcesRLS(ctx, admin, platformcfg.EnvProduction); err == nil {
		t.Fatal("a superuser server role must fail boot in production")
	}
	if err := checkRoleEnforcesRLS(ctx, admin, platformcfg.EnvDevelopment); err != nil {
		t.Fatalf("development only warns: %v", err)
	}

	app := testutil.OpenIntegrationRLSPool(t, ctx) // NOSUPERUSER NOBYPASSRLS
	if err := checkRoleEnforcesRLS(ctx, app, platformcfg.EnvProduction); err != nil {
		t.Fatalf("an RLS-bound role must pass: %v", err)
	}
}

func TestBuildDatabaseInfraRejectsPrivilegedReadRole(t *testing.T) {
	if testing.Short() {
		t.Skip("needs INTEGRATION_DATABASE_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	admin := testutil.OpenIntegrationPool(t, ctx)
	app := testutil.OpenIntegrationRLSPool(t, ctx)
	infra, err := buildDatabaseInfra(ctx, platformcfg.Config{
		AppEnv:            platformcfg.EnvProduction,
		DatabaseURL:       app.Config().ConnString(),
		DatabaseReadURL:   admin.Config().ConnString(),
		DBMaxConns:        2,
		DBMaxConnLifetime: time.Minute,
		DBMaxConnIdleTime: time.Minute,
		DBConnectTimeout:  5 * time.Second,
	})
	if infra != nil {
		infra.Jobs.Close()
		infra.Read.Close()
		infra.Primary.Close()
		t.Fatal("a privileged read role must not produce server pools")
	}
	if err == nil || !strings.Contains(err.Error(), "bypasses row-level security") {
		t.Fatalf("expected a privileged read role to fail boot, got %v", err)
	}
}
