package service

import (
	"context"
	"encoding/json"
	"log/slog"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func registerPosSessionFunctions(registry *functions.Registry, svc Service, authz plugincaps.AuthorizationPort) {
	posSessionHandler := func(ctx context.Context, raw json.RawMessage) (any, error) {
		var data map[string]any
		if err := json.Unmarshal(raw, &data); err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "pos.session.invalid_payload",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "function.pos_session"),
				slog.String(logging.FieldFailureStep, "decode_payload"),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			)
			return nil, apperr.BadRequest("invalid JSON payload")
		}
		operation, _ := data["action"].(string)
		if operation == "" {
			operation = "unknown"
		}
		logging.SetRequestLogTarget(ctx, "pos.session", operation)

		// Per-operation permission check: the outer sessionOperations registration only
		// requires pos:view (needed for read-only ops), so mutating operations must be
		// re-checked here; force-close authorizes a manager or a session-bound
		// approval in the domain service.
		switch operation {
		case "close_session", "update_session":
			if err := authz.CheckPermission(ctx, "cashiersession", plugincaps.ActionEdit); err != nil {
				return nil, apperr.Forbidden("insufficient permissions for " + operation)
			}
		}

		sessionID, _ := data["session_id"].(string)
		var result any
		var err error

		switch operation {
		case "close_session":
			result, err = svc.CloseSession(ctx, sessionID, data)
		case "force_close_session":
			result, err = svc.ForceCloseSessionFromPayload(ctx, sessionID, data)
		case "heartbeat":
			if sessionID == "" {
				err = apperr.BadRequest("session_id is required")
			} else {
				result, err = svc.HeartbeatSessionFromPayload(ctx, sessionID)
			}
		case "get_open_sessions":
			result, err = svc.ListOpenSessionsFromPayload(ctx, data)
		case "get_session":
			result, err = svc.GetSessionFromPayload(ctx, sessionID)
		case "get_session_summary":
			result, err = svc.GetSessionSummaryFromPayload(ctx, sessionID)
		case "update_session":
			result, err = svc.UpdateSessionFromPayload(ctx, sessionID, data)
		case "get_register":
			result, err = svc.GetRegisterFromPayload(ctx, data)
		default:
			logging.InfraEvent(
				ctx, slog.LevelWarn, "pos.session.operation.unknown",
				slog.String("operation", operation),
				slog.String(logging.FieldFailureLocation, "function.pos_session"),
				slog.String(logging.FieldFailureStep, "route_operation"),
				slog.String(logging.FieldFailureReason, "unsupported_operation"),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			)
			err = apperr.BadRequest("invalid action")
		}

		if err != nil {
			mappedErr := apperr.ToHTTPError(err)
			status := apperr.HTTPStatus(mappedErr)
			level := slog.LevelError
			if status < 500 {
				level = slog.LevelWarn
			}
			logging.InfraEvent(
				ctx, level, "pos.session.operation.failed",
				slog.String("operation", operation),
				slog.String("session_id", sessionID),
				slog.Int("http_status", status),
				logging.ErrorAttr(err),
			)
			return nil, mappedErr
		}
		return result, nil
	}

	functions.RegisterTyped(
		registry,
		"sessionOperations",
		posSessionHandler,
		functions.WithPermission("pos", plugincaps.ActionView),
		// The other operations read the session or need the counted cash.
		functions.WithLifecycle(functions.Lifecycle{
			Entity: "CashierSession", IDKey: "session_id",
			ActionKey: "action", Actions: []string{"force_close_session"},
		}),
	)
}
