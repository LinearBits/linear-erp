package workflow

import (
	"context"
	"log/slog"
	"os"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/pkg/maps"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/rulecache"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// EnvForContext returns the executor env with company-scoped secrets layered
// on top of the workflow base env.
func (s *Service) EnvForContext(ctx context.Context) nodes.Env {
	builder := serviceEnvBuilder{svc: s}
	return builder.Build(ctx)
}

type serviceEnvBuilder struct {
	svc *Service
}

func (b serviceEnvBuilder) Build(ctx context.Context) nodes.Env {
	ctx = normalizeWorkflowContext(ctx)
	env := b.svc.BaseEnv()
	env.Secrets = b.mergeSecrets(ctx, env.Secrets)
	env.PlatformSecrets = b.platformSecrets(ctx)
	env.Timezone, env.Currency = b.companyLocale(ctx)
	env.TenantID, env.TenantName = b.workspace(ctx)
	return env
}

// What Build remembers per business operation, tenant and company
// (rulecache): one operation that evaluates a rule per sale line reads the
// company's zone, the tenant's name and the stored secrets once.
const (
	cachedWorkspaceKind = "workflow.env.workspace"
	cachedLocaleKind    = "workflow.env.locale"
	//nolint:gosec // G101: cache kind identifier, not credentials.
	cachedSecretsKind = "workflow.env.secrets"
)

type companyLocale struct{ timezone, currency string }

// workspace is the tenant a run belongs to, for the {{tenant.*}} template
// variables of runs whose trigger does not name it (manual, scheduled,
// webhook). A failed lookup leaves the name blank rather than failing the run.
func (b serviceEnvBuilder) workspace(ctx context.Context) (id, name string) {
	id = tenant.FromContext(ctx).TenantID
	if id == "" {
		return "", ""
	}
	name, err := rulecache.Load(ctx, cachedWorkspaceKind, "", func() (string, error) {
		names, err := b.svc.TriggerNames(ctx, "")
		return names.TenantName, err
	})
	if err != nil {
		logging.LogInfraFailure(ctx, "workflow.env.tenant_name_failed", "workflow.serviceEnvBuilder.workspace", "query", err)
		return id, ""
	}
	return id, name
}

// companyLocale is the IANA zone the date nodes work in by default and the
// currency the report node writes money in. A company without them, or a
// lookup that fails, leaves them empty and the nodes use UTC and two decimals:
// a run must not fail because its defaults are unknown.
func (b serviceEnvBuilder) companyLocale(ctx context.Context) (timezone, currency string) {
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" {
		return "", ""
	}
	locale, err := rulecache.Load(ctx, cachedLocaleKind, "", func() (companyLocale, error) {
		timezone, currency, err := b.svc.repo.CompanyLocale(ctx, scope.TenantID, scope.CompanyID)
		return companyLocale{timezone: timezone, currency: currency}, err
	})
	if err != nil {
		logging.LogInfraFailure(ctx, "workflow.env.company_timezone_failed", "workflow.serviceEnvBuilder.companyLocale", "query", err)
		return "", ""
	}
	return locale.timezone, locale.currency
}

// platformSecrets returns the server's own credentials for a tenant allowed to
// use them, nil for every other tenant. They travel apart from the company's
// secrets (nodes.Env.PlatformSecrets): only the built-in integrations
// authenticate with them, and secret-input cannot read one into a workflow.
func (b serviceEnvBuilder) platformSecrets(ctx context.Context) map[string]string {
	if !b.svc.platformSecretTenants[tenant.FromContext(ctx).TenantID] {
		return nil
	}
	return maps.CloneString(b.svc.platformSecrets)
}

// mergeSecrets adds the company's stored workflow secrets to the base secrets.
func (b serviceEnvBuilder) mergeSecrets(ctx context.Context, base map[string]string) map[string]string {
	merged := maps.CloneString(base)
	// The remembered map is shared by the operation and only read here.
	dbSecrets, err := rulecache.Load(ctx, cachedSecretsKind, "", func() (map[string]string, error) {
		return b.svc.repo.SecretMap(ctx, b.svc.crypto)
	})
	if err != nil {
		// The run goes on without the company's secrets and its steps fail
		// naming the one they miss; say here why none was loaded.
		logging.InfraEvent(ctx, slog.LevelError, "workflow.env.load_secrets_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "workflow.serviceEnvBuilder.mergeSecrets"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
		return merged
	}
	if len(dbSecrets) == 0 {
		return merged
	}
	if merged == nil {
		merged = make(map[string]string, len(dbSecrets))
	}
	for k, v := range dbSecrets {
		merged[k] = v
	}
	return merged
}

func normalizeWorkflowContext(ctx context.Context) context.Context {
	if ctx == nil {
		return logging.RootContext("workflow", "env")
	}
	return ctx
}

// platformSecretTenantsFromEnv lists the tenants (comma-separated ids in
// WORKFLOW_PLATFORM_SECRET_TENANTS) whose workflows may use the platform's own
// Slack bot token. Empty = none.
func platformSecretTenantsFromEnv() map[string]bool {
	out := map[string]bool{}
	for _, id := range strings.Split(os.Getenv("WORKFLOW_PLATFORM_SECRET_TENANTS"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			out[id] = true
		}
	}
	return out
}
