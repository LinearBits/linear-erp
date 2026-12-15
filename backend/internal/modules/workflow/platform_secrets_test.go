package workflow

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// platformSecretService is a service whose server holds two platform
// credentials that only the tenant "platform-t" may use.
func platformSecretService(t *testing.T) *Service {
	t.Helper()
	t.Setenv("WORKFLOW_PLATFORM_SECRET_TENANTS", " platform-t ,other-platform")
	svc := newUnitService()
	svc.crypto = NewSecretCrypto(testAppKey)
	svc.exec = NewExecutor(nil, nodes.Env{})
	svc.platformSecrets = map[string]string{"DISCORD_BOT_TOKEN": "platform-bot", "TAVILY_API_KEY": "platform-tavily"}
	svc.platformSecretTenants = platformSecretTenantsFromEnv()
	return svc
}

func TestPlatformSecretsOnlyForPlatformTenants(t *testing.T) {
	svc := platformSecretService(t)

	customer := svc.EnvForContext(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "customer-t", CompanyID: "c"}))
	if len(customer.PlatformSecrets) != 0 || customer.IntegrationSecret("DISCORD_BOT_TOKEN") != "" || customer.IntegrationSecret("TAVILY_API_KEY") != "" {
		t.Fatalf("tenant workflow received platform credentials: %v", customer.PlatformSecrets)
	}

	platform := svc.EnvForContext(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "platform-t", CompanyID: "c"}))
	if platform.IntegrationSecret("DISCORD_BOT_TOKEN") != "platform-bot" || platform.IntegrationSecret("TAVILY_API_KEY") != "platform-tavily" {
		t.Fatalf("platform tenant lost platform credentials: %v", platform.PlatformSecrets)
	}
	platform.PlatformSecrets["DISCORD_BOT_TOKEN"] = "changed by a node"
	if svc.platformSecrets["DISCORD_BOT_TOKEN"] != "platform-bot" {
		t.Fatal("a run environment shares the server's credential map")
	}
}

// A platform credential authenticates the built-in integrations and nothing
// else. It must not be among the secrets a workflow can read.
func TestPlatformSecretsAreOutOfReachOfWorkflowSecrets(t *testing.T) {
	svc := platformSecretService(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "platform-t", CompanyID: "c"})
	env := svc.EnvForContext(ctx)

	for name := range svc.platformSecrets {
		if _, readable := env.Secrets[name]; readable {
			t.Fatalf("%s is among the secrets every node reads", name)
		}
		if env.IntegrationSecret(name) == "" {
			t.Fatalf("%s is not offered to the built-in integrations", name)
		}
	}
}
