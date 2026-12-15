package workflow

import (
	"context"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ResolveWorkflowsByTrigger returns the ids of the enabled workflows of the
// current tenant/company bound to triggerKey (trigger column or ERP-event
// node). A trigger finds the workflows bound to it whoever fired it: the
// "private" visibility of the signed-in user does not apply.
func (s *Service) ResolveWorkflowsByTrigger(ctx context.Context, triggerKey string) ([]string, error) {
	triggerKey = strings.TrimSpace(triggerKey)
	if triggerKey == "" {
		return nil, nil
	}
	return s.enabledWorkflowIDsForTrigger(ctx, triggerKey)
}

// ResolveVisibleWorkflowsByTrigger is ResolveWorkflowsByTrigger for a signed-in
// user who names the trigger key: it keeps only the workflows that user may see.
func (s *Service) ResolveVisibleWorkflowsByTrigger(ctx context.Context, triggerKey string) ([]string, error) {
	ids, err := s.ResolveWorkflowsByTrigger(ctx, triggerKey)
	if err != nil {
		return nil, err
	}
	visible := ids[:0:0]
	for _, id := range ids {
		if _, err := s.workflowSvc().GetWorkflow(ctx, id); err != nil {
			if apperr.IsNotFound(err) {
				continue
			}
			return nil, err
		}
		visible = append(visible, id)
	}
	return visible, nil
}

func scopeContextFromRequest(ctx context.Context, tenantID, companyID string) context.Context {
	if tenantID == "" {
		return ctx
	}
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" {
		scope.TenantID = tenantID
	}
	if companyID != "" && scope.CompanyID == "" {
		scope.CompanyID = companyID
	}
	return tenant.WithScope(ctx, scope)
}
