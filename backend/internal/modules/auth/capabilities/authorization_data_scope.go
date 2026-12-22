package capabilities

import (
	"context"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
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

var (
	_ plugincaps.DataScopeTypeResolver = (*authorizationPort)(nil)
	_ plugincaps.RoleRecordScope       = (*authorizationPort)(nil)
)
