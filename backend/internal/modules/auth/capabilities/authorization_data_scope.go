package capabilities

import (
	"context"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func (p *authorizationPort) DataScopeType(ctx context.Context) string {
	return platformauth.DataScopeType(ctx)
}

var _ plugincaps.DataScopeTypeResolver = (*authorizationPort)(nil)
