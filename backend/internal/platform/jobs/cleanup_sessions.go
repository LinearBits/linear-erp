package jobs

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func scopeLogAttrs(sc tenant.Scope) []slog.Attr {
	var attrs []slog.Attr
	if sc.TenantID != "" {
		attrs = append(attrs, slog.String("tenant_id", sc.TenantID))
	}
	if sc.CompanyID != "" {
		attrs = append(attrs, slog.String("company_id", sc.CompanyID))
	}
	return attrs
}

func cleanExpiredSessions(ctx context.Context, repo entitystore.EntityRepository, log *slog.Logger, pub *DomainEventPublisher) bool {
	const pageSize int32 = 500
	scope := tenant.FromContext(ctx)
	deleted := 0
	hadFailure := false

	// Deleted rows drop out of the "expired" result set, so re-query the same
	// offset after a page that deleted rows and only advance past rows that
	// could not be deleted.
	var offset int32
	for {
		sessions, _, err := repo.List(ctx, "UserSession", map[string]any{"status": "expired"}, pageSize, offset)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "job.session_cleanup.list_expired_sessions_failed",
				slog.String("job_key", "session-cleanup"),
				logging.ErrorAttr(err),
			)
			return true
		}

		pageDeleted := 0
		for _, s := range sessions {
			sessionID := conv.AsString(s["id"])
			if sessionID == "" {
				continue
			}
			ok, delErr := repo.Delete(ctx, "UserSession", sessionID)
			if delErr != nil {
				attrs := []slog.Attr{
					slog.String("job_key", "session-cleanup"),
					slog.String("session_id", sessionID),
					logging.ErrorAttr(delErr),
				}
				attrs = append(attrs, scopeLogAttrs(scope)...)
				logging.InfraEvent(ctx, slog.LevelWarn, "job.session_cleanup.delete_expired_session_failed", attrs...)
				hadFailure = true
				continue
			}
			if !ok {
				continue
			}
			deleted++
			pageDeleted++
			// Publish only once the row is gone, stamped with the session's own
			// tenant/company, so a failed delete is not re-announced every run.
			if pub != nil {
				userID := sessionOwnerUserID(s)
				tenantID := conv.AsString(s["tenant_id"])
				if tenantID == "" {
					tenantID = scope.TenantID
				}
				companyID := conv.AsString(s["company_id"])
				if companyID == "" {
					companyID = scope.CompanyID
				}
				if err := pub.publish(ctx, events.AuthSessionTimeout, tenantID, companyID, sessionID, "UserSession", "", map[string]any{
					"auth_user_id": userID,
				}); err != nil {
					logging.InfraEvent(ctx, slog.LevelWarn, "job.session_cleanup.publish_timeout_failed",
						slog.String("job_key", "session-cleanup"),
						slog.String("session_id", sessionID),
						logging.ErrorAttr(err))
				}
			}
		}

		if int32(len(sessions)) < pageSize {
			break
		}
		offset += int32(len(sessions) - pageDeleted)
	}

	if deleted > 0 {
		logging.InfraEvent(
			ctx, slog.LevelInfo, "job.session_cleanup.expired_sessions_removed",
			slog.String("job_key", "session-cleanup"),
			slog.Int("count", deleted),
		)
	}
	return hadFailure
}

// cleanLongRunningSessions logs open cashier sessions exceeding longRunningSessionWarn.
// It intentionally does not auto-close cashier sessions; sessions remain open
// until explicitly closed by a user/admin action. Uses info severity (not warn)
// because this is observational, not a service degradation.
func cleanLongRunningSessions(ctx context.Context, repo entitystore.EntityRepository, log *slog.Logger) bool {
	sc := tenant.FromContext(ctx)
	sessions, _, err := repo.List(ctx, "CashierSession", map[string]any{"status": "open"}, 500, 0)
	if err != nil {
		attrs := []slog.Attr{
			slog.String("job_key", "session-cleanup"),
			logging.ErrorAttr(err),
		}
		attrs = append(attrs, scopeLogAttrs(sc)...)
		logging.InfraEvent(ctx, slog.LevelWarn, "job.session_cleanup.list_cashier_sessions_failed", attrs...)
		return true
	}

	now := time.Now().UTC()
	warned := 0
	hadFailure := false

	for _, s := range sessions {
		openedAt := conv.AsString(s["opened_at"])
		if openedAt == "" {
			openedAt = conv.AsString(s["created_at"])
		}
		t, err := parseTimeUTC(openedAt)
		if err != nil {
			attrs := []slog.Attr{
				slog.String("job_key", "session-cleanup"),
				slog.String("session_id", conv.AsString(s["id"])),
				slog.String("opened_at", openedAt),
				logging.ErrorAttr(err),
			}
			attrs = append(attrs, scopeLogAttrs(sc)...)
			logging.InfraEvent(ctx, slog.LevelWarn, "job.session_cleanup.invalid_opened_at", attrs...)
			continue
		}

		age := now.Sub(t)

		if age >= longRunningSessionWarn {
			attrs := []slog.Attr{
				slog.String("job_key", "session-cleanup"),
				slog.String("session_id", conv.AsString(s["id"])),
				slog.String("opened_at", openedAt),
				slog.Float64("age_hours", age.Hours()),
			}
			attrs = append(attrs, scopeLogAttrs(sc)...)
			logging.InfraEvent(ctx, slog.LevelInfo, "job.session_cleanup.long_running_session", attrs...)
			warned++
		}
	}

	if warned > 0 {
		attrs := []slog.Attr{
			slog.String("job_key", "session-cleanup"),
			slog.Int("warned", warned),
		}
		attrs = append(attrs, scopeLogAttrs(sc)...)
		logging.InfraEvent(ctx, slog.LevelInfo, "job.session_cleanup.long_running_check_summary", attrs...)
	}
	return hadFailure
}

func sessionOwnerUserID(s map[string]any) string {
	if id := conv.AsString(s["user_id"]); id != "" {
		return id
	}
	switch raw := s["raw_payload"].(type) {
	case map[string]any:
		if id := conv.AsString(raw["auth_user_id"]); id != "" {
			return id
		}
	case string:
		var parsed map[string]any
		if json.Unmarshal([]byte(raw), &parsed) == nil {
			if id := conv.AsString(parsed["auth_user_id"]); id != "" {
				return id
			}
		}
	case []byte:
		var parsed map[string]any
		if json.Unmarshal(raw, &parsed) == nil {
			if id := conv.AsString(parsed["auth_user_id"]); id != "" {
				return id
			}
		}
	}
	return conv.AsString(s["auth_user_id"])
}
