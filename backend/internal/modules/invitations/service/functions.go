package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
)

// RegisterFunctions registers public invitation server functions.
func RegisterFunctions(registry *functions.Registry, svc Service) {
	functions.RegisterTyped(registry, "validateInvitationToken", func(ctx context.Context, req struct {
		Token string `json:"token"`
	}) (any, error) {
		return svc.ValidateInvitationToken(ctx, req.Token)
	}, functions.WithAllowAll(), functions.WithReadOnly())
	functions.RegisterTyped(registry, "acceptInvitation", svc.AcceptInvitation, functions.WithAllowAll())
}
