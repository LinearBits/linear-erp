package workflow

import (
	"context"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
)

// workflowExecutorAdapter exposes the service executor as a
// workflowsvc.GraphExecutor.
type workflowExecutorAdapter struct {
	svc *Service
}

func (a *workflowExecutorAdapter) ExecuteWithEnv(ctx context.Context, wf *wftypes.Workflow, env nodes.Env) (*wftypes.WorkflowExecution, error) {
	return a.svc.exec.ExecuteWithEnv(ctx, wf, env)
}

func (a *workflowExecutorAdapter) ExecuteNodeInWorkflow(ctx context.Context, wf *wftypes.Workflow, req wfexec.ExecuteNodeRequest) (*wftypes.NodeExecution, error) {
	return a.svc.exec.ExecuteNodeInWorkflow(ctx, wf, req)
}

func (a *workflowExecutorAdapter) BaseEnv() nodes.Env {
	env, _ := a.svc.exec.Env().(nodes.Env)
	return env
}

func (s *Service) workflowSvc() *workflowsvc.Service {
	s.workflowSvcOnce.Do(func() {
		s.workflowSvcCache = workflowsvc.New(s.workflowSvcConfig())
	})
	return s.workflowSvcCache
}

func (s *Service) workflowSvcConfig() workflowsvc.Config {
	return workflowsvc.Config{
		Repo:             newWorkflowRepoAdapter(s.repo, s.crypto),
		Exec:             &workflowExecutorAdapter{svc: s},
		Crypto:           s.crypto,
		TriggerVault:     s.triggerVault(),
		Revs:             s.revs,
		AsyncSem:         s.asyncSem,
		AsyncWg:          &s.asyncWg,
		Cancels:          &s.cancels,
		OnScheduleChange: s.workflowScheduleChangeHook(),
		SyncTriggers:     s.SyncTriggersFromWorkflow,
		RunInTx:          s.runInTx,
		EnvForContext:    s.EnvForContext,
		RunFeed:          s.runFeed,
		Waits:            s.repo,
		Approvals:        s.runApprovals,
		NotFound:         errNotFound,
		MayChange:        s.mayChangeWorkflow,
		NeedsApproval:    s.logicApprovalGateEnabled,
		ActorNames: func(ctx context.Context, userID string) (string, string, error) {
			names, err := s.TriggerNames(ctx, userID)
			return names.ActorEmail, names.ActorName, err
		},
	}
}

func (s *Service) workflowScheduleChangeHook() func(workflowID, tenantID, companyID, cronExpr string, remove bool) {
	return func(workflowID, tenantID, companyID, cronExpr string, remove bool) {
		if s.onScheduleChange == nil {
			return
		}
		s.onScheduleChange(workflowID, tenantID, companyID, cronExpr, remove)
	}
}
