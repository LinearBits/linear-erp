package commands

import (
	"context"
	"fmt"
	"log/slog"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// AuthorizationMiddleware returns a command bus Middleware that enforces
// permission checks before any command handler runs. Commands that embed
// RequiredPermission (resource + action) are checked against the
// AuthorizationPort; commands that do not implement the interface are passed
// through unchanged (opt-in enforcement).
//
// Wired via UseStandardMiddleware during boot.
func AuthorizationMiddleware(reg pluginkit.ServiceRegistry) Middleware {
	return func(next func(context.Context, Command) (any, error)) func(context.Context, Command) (any, error) {
		return func(ctx context.Context, cmd Command) (any, error) {
			// Opt-in: only enforce when the command declares required permissions.
			type permissioned interface {
				RequiredPermission() (resource string, action platformauth.Action)
			}
			p, ok := cmd.(permissioned)
			if !ok {
				return next(ctx, cmd)
			}

			resource, action := p.RequiredPermission()
			if resource == "" {
				return next(ctx, cmd)
			}

			if reg == nil {
				logging.InfraEvent(ctx, slog.LevelError, "command_auth.no_auth_port",
					slog.String("command", cmd.Name()),
					slog.String("resource", resource),
					slog.String("reason", "service registry is nil"),
				)
				return nil, apperr.Forbidden(fmt.Sprintf("command %q requires authorization but no auth provider is registered", cmd.Name()))
			}

			authPort, err := pluginkit.ResolveCapability(ctx, reg, pluginkit.AuthorizationCapability)
			if err != nil {
				// No auth port registered — fail closed, not open.
				logging.InfraEvent(ctx, slog.LevelError, "command_auth.no_auth_port",
					slog.String("command", cmd.Name()),
					slog.String("resource", resource),
					logging.ErrorAttr(err),
				)
				return nil, apperr.Forbidden(fmt.Sprintf("command %q requires authorization but no auth provider is registered", cmd.Name()))
			}

			actorID := logging.UserIDFromContext(ctx)
			tenantID := logging.TenantIDFromContext(ctx)
			companyID := logging.CompanyIDFromContext(ctx)

			result := authPort.Authorize(ctx, plugincaps.AuthorizeRequest{
				UserID:    actorID,
				TenantID:  tenantID,
				CompanyID: companyID,
				Resource:  resource,
				Action:    string(action),
			})

			if !result.Allowed {
				reason := result.Reason
				if reason == "" {
					reason = fmt.Sprintf("actor %q is not permitted to perform %q on %q", actorID, action, resource)
				}
				logging.InfraEvent(ctx, slog.LevelWarn, "command_auth.denied",
					slog.String("command", cmd.Name()),
					slog.String("actor", actorID),
					slog.String("resource", resource),
					slog.String("action", string(action)),
					slog.String("reason", reason),
				)
				return nil, apperr.Forbidden(reason)
			}

			logging.InfraEvent(ctx, slog.LevelDebug, "command_auth.allowed",
				slog.String("command", cmd.Name()),
				slog.String("actor", actorID),
				slog.String("resource", resource),
				slog.String("action", string(action)),
			)
			return next(ctx, cmd)
		}
	}
}
