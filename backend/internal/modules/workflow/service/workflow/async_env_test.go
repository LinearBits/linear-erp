package workflowsvc

import (
	"context"
	"sync"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type envCapturingExecutor struct {
	stubGraphExecutor
	mu      sync.Mutex
	secrets map[string]string
}

func (e *envCapturingExecutor) ExecuteWithEnv(_ context.Context, _ *wftypes.Workflow, env nodes.Env) (*wftypes.WorkflowExecution, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.secrets = env.Secrets
	return &wftypes.WorkflowExecution{Status: wftypes.StatusCompleted}, nil
}

// Async runs execute with the secrets EnvForContext resolved for the caller
// (company secrets, plus platform credentials for the platform's own
// tenants); they are not replaced by a second company-only lookup.
func TestAsyncRunsKeepTheEnvSecrets(t *testing.T) {
	repo := newMemoryRepo()
	repo.workflows["wf-1"] = &wftypes.Workflow{ID: "wf-1", Enabled: true, CreatedBy: "owner-1"}
	repo.secretMap["COMPANY_KEY"] = "company"
	executor := &envCapturingExecutor{}
	var wg sync.WaitGroup
	svc := New(Config{
		Repo: repo, Exec: executor, Crypto: stubCrypto{},
		AsyncSem: make(chan struct{}, 2), AsyncWg: &wg, Cancels: &sync.Map{},
		EnvForContext: func(context.Context) nodes.Env {
			return nodes.Env{Secrets: map[string]string{"COMPANY_KEY": "company", "PLATFORM_KEY": "platform"}}
		},
	})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "owner-1"})

	check := func(run string) {
		t.Helper()
		executor.mu.Lock()
		defer executor.mu.Unlock()
		if executor.secrets["PLATFORM_KEY"] != "platform" || executor.secrets["COMPANY_KEY"] != "company" {
			t.Fatalf("%s secrets = %v, want the env's company and platform secrets", run, executor.secrets)
		}
		executor.secrets = nil
	}

	if _, err := svc.ExecuteAsync(ctx, "wf-1", nil); err != nil {
		t.Fatalf("ExecuteAsync: %v", err)
	}
	wg.Wait()
	check("ExecuteAsync")

	if _, err := svc.ExecuteTriggerAsync(ctx, "wf-1", svc.cfg.EnvForContext(ctx)); err != nil {
		t.Fatalf("ExecuteTriggerAsync: %v", err)
	}
	wg.Wait()
	check("ExecuteTriggerAsync")
}
