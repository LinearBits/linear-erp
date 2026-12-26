package core

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	authclaims "github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

const workflowResource = "workflow"

// JWTValidator validates browser WebSocket upgrade tokens.
type JWTValidator interface {
	ValidateToken(ctx context.Context, tokenString string) (*authclaims.Claims, error)
}

// Service is the workflow core API surface used by HTTP handlers.
type Service interface {
	CountWorkflows(ctx context.Context) (int, error)
	ListWorkflows(ctx context.Context, page, size int) ([]wftypes.Workflow, error)
	GetWorkflow(ctx context.Context, id string) (*wftypes.Workflow, error)
	CreateWorkflow(ctx context.Context, req wftypes.CreateWorkflowRequest) (*wftypes.Workflow, error)
	UpdateWorkflow(ctx context.Context, id string, req wftypes.UpdateWorkflowRequest) (*wftypes.Workflow, error)
	DeleteWorkflow(ctx context.Context, id string) error
	SetEnabled(ctx context.Context, id string, enabled bool, expected *time.Time) (time.Time, error)
	ExecuteTestAsync(ctx context.Context, workflowID string, params map[string]any) (*wftypes.WorkflowExecution, error)
	ExecuteAsync(ctx context.Context, workflowID string, params map[string]any) (*wftypes.WorkflowExecution, error)
	ExecuteTrigger(ctx context.Context, workflowID string, env nodes.Env) (*wftypes.WorkflowExecution, error)
	ExecuteTriggerAsync(ctx context.Context, workflowID string, env nodes.Env) (*wftypes.WorkflowExecution, error)
	EnvForContext(ctx context.Context) nodes.Env
	// WebhookSecret returns the signing secret of one workflow's HTTP
	// webhook, or ErrTriggerSecretMissing when none has been issued.
	WebhookSecret(ctx context.Context, workflowID string) (string, error)
	// RotateWebhookSecret issues a new signing secret for the workflow,
	// replacing the previous one. The returned value is the only time the
	// secret can be read.
	RotateWebhookSecret(ctx context.Context, workflowID string) (string, error)
	// ResolveWorkflowCompanyID resolves the company_id owning a workflow from
	// (workflowID, the caller's already-scoped tenant_id). Public trigger
	// handlers call this right after ScopeTriggerRequest to backfill
	// scope.CompanyID before any company-scoped read.
	ResolveWorkflowCompanyID(ctx context.Context, workflowID string) (string, error)
	ListExecutions(ctx context.Context, filter wftypes.ExecutionListFilter) (wftypes.ExecutionPage, error)
	GetExecution(ctx context.Context, id string) (*wftypes.WorkflowExecution, error)
	CancelExecution(ctx context.Context, execID string) (bool, error)
	RetryExecution(ctx context.Context, originalExecID string, req wftypes.RetryExecutionRequest) (*wftypes.WorkflowExecution, error)
	PreviewSchedule(ctx context.Context, req wftypes.SchedulePreviewRequest) (*wftypes.SchedulePreview, error)
	GetWorkflowSchedule(ctx context.Context, workflowID string) (*wftypes.WorkflowSchedule, error)
	PreviewExpression(ctx context.Context, req wftypes.ExpressionPreviewRequest) (*wftypes.ExpressionPreviewResponse, error)
	ExecuteNode(ctx context.Context, req wftypes.ExecuteNodeRequest) (*wftypes.NodeExecution, error)
	RunNode(ctx context.Context, workflowID string, req wftypes.RunNodeRequest) (*wftypes.NodeExecution, error)
	ExecuteNodeByType(ctx context.Context, nodeType string, inputs map[string]any) (*wftypes.NodeExecution, error)
	GetEndpointTrigger(ctx context.Context, workflowID string) (*WorkflowTriggerRow, error)
}

// HTTPDeps bundles callbacks from the workflow handler layer.
type HTTPDeps struct {
	Svc                 Service
	JWT                 JWTValidator
	CORSOrigins         []string
	VerifyTenant        func(*http.Request) error
	ScopeTriggerRequest func(*http.Request) (*http.Request, error)
	RespondErr          func(http.ResponseWriter, *http.Request, error)
	Guard               func(*http.Request, string) error
	AuthView            func(*http.Request) error
	AuthEdit            func(*http.Request) error
	DecodeJSON          func(*http.Request, any) error
	// CheckPluginEnabled returns an error if the workflow plugin is not enabled for
	// the tenant derived from the request context.
	// Optional: if nil, plugin-enablement check is skipped.
	CheckPluginEnabled func(ctx context.Context) error
	// TenantSecurity checks the workspace IP allowlist and sign-in rules on WS upgrade.
	TenantSecurity platformhttp.TenantSecuritySource
	// CompanyAccess checks user↔company membership on WS upgrade and periodic re-checks.
	CompanyAccess func(ctx context.Context, userID, companyID, tenantID string) (bool, error)
	// CheckViewByCtx performs an RBAC view-permission check from a plain context
	// (the WebSocket session has no *http.Request after the upgrade). It gates
	// the session: no state is sent and no room is joined without it.
	CheckViewByCtx func(context.Context) error
	// CheckEditByCtx performs an RBAC edit-permission check from a plain context
	// (WebSocket node editing locks).
	CheckEditByCtx func(context.Context) error
	// MapError turns a service or repository error into its platform AppError
	// (a missing record becomes not_found) without writing a response. The
	// public trigger routes use it to answer with their own stable codes.
	MapError func(error) error
	// ErrNotFound is the repository's bare not-found error; handlers answer it
	// with a 404 that names the resource.
	ErrNotFound error
}

// Validate checks that all required HTTPDeps fields are non-nil.
func (d HTTPDeps) Validate() error {
	if d.Svc == nil {
		return fmt.Errorf("HTTPDeps.Svc is required")
	}
	if d.JWT == nil {
		return fmt.Errorf("HTTPDeps.JWT is required")
	}
	if d.VerifyTenant == nil {
		return fmt.Errorf("HTTPDeps.VerifyTenant is required")
	}
	if d.ScopeTriggerRequest == nil {
		return fmt.Errorf("HTTPDeps.ScopeTriggerRequest is required")
	}
	if d.RespondErr == nil {
		return fmt.Errorf("HTTPDeps.RespondErr is required")
	}
	if d.Guard == nil {
		return fmt.Errorf("HTTPDeps.Guard is required")
	}
	if d.AuthView == nil {
		return fmt.Errorf("HTTPDeps.AuthView is required")
	}
	if d.AuthEdit == nil {
		return fmt.Errorf("HTTPDeps.AuthEdit is required")
	}
	if d.DecodeJSON == nil {
		return fmt.Errorf("HTTPDeps.DecodeJSON is required")
	}
	if d.CheckPluginEnabled == nil {
		return fmt.Errorf("HTTPDeps.CheckPluginEnabled is required")
	}
	if d.CheckViewByCtx == nil {
		return fmt.Errorf("HTTPDeps.CheckViewByCtx is required")
	}
	if d.CheckEditByCtx == nil {
		return fmt.Errorf("HTTPDeps.CheckEditByCtx is required")
	}
	if d.MapError == nil {
		return fmt.Errorf("HTTPDeps.MapError is required")
	}
	return nil
}

// HTTP serves core workflow, trigger and WebSocket endpoints.
type HTTP struct {
	deps HTTPDeps
}

// NewHTTP creates a core workflow HTTP handler bundle.
// It panics if any required HTTPDeps field is nil.
func NewHTTP(deps HTTPDeps) *HTTP {
	if err := deps.Validate(); err != nil {
		panic(fmt.Errorf("workflow/core: invalid HTTPDeps: %w", err))
	}
	return &HTTP{deps: deps}
}
