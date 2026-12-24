package capabilities

import (
	"context"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func (p *authorizationPort) DataScopeType(ctx context.Context, resource string) string {
	return platformauth.DataScopeType(ctx, resource)
}

func (p *authorizationPort) BranchLimit(ctx context.Context, resource, action string) ([]string, bool) {
	return platformauth.BranchLimit(ctx, resource, platformauth.NormalizeAction(action))
}

func (p *authorizationPort) RoleRecordFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	return platformauth.RoleRecordFilters(ctx, entity, filters)
}

func (p *authorizationPort) AuthorityRole(ctx context.Context, resource string, actions ...string) string {
	typed := make([]platformauth.Action, len(actions))
	for i, a := range actions {
		typed[i] = platformauth.Action(a)
	}
	return platformauth.AuthorityRole(ctx, resource, typed...)
}

func (p *authorizationPort) VisibleCustomFields(ctx context.Context, fields customfields.Fields) customfields.Fields {
	return platformauth.VisibleCustomFields(ctx, fields)
}

func (p *authorizationPort) PublishRBACPolicyInvalidation(ctx context.Context, roleID string) {
	platformauth.PublishRBACPolicyInvalidation(ctx, roleID)
}

func (p *authorizationPort) AreaBeyondCreator(ctx context.Context, permissions [][2]string) string {
	return platformauth.AreaBeyondCreator(ctx, permissions)
}

var (
	_ plugincaps.DataScopeTypeResolver         = (*authorizationPort)(nil)
	_ plugincaps.RoleRecordScope               = (*authorizationPort)(nil)
	_ plugincaps.AuthorityRoleResolver         = (*authorizationPort)(nil)
	_ plugincaps.CustomFieldVisibilityResolver = (*authorizationPort)(nil)
	_ plugincaps.RBACPolicyInvalidator         = (*authorizationPort)(nil)
	_ plugincaps.APIKeyAreaChecker             = (*authorizationPort)(nil)
)
