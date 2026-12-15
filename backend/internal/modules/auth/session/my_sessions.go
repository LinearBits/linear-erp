package session

import (
	"context"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const maxListedSessions = 200

// MySessions lists the caller's signed-in sessions in the current company,
// latest activity first, and marks the one the request comes from as current.
// A session whose sign-in ended without a logout (its refresh tokens expired
// or were revoked) is closed as expired on the way, so it is never listed as
// active.
func (s *Service) MySessions(ctx context.Context) (types.AuthActionResponse, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return types.AuthActionResponse{}, err
	}
	items := []map[string]any{}
	if strings.TrimSpace(resolved.UserID) == "" || strings.TrimSpace(resolved.TenantID) == "" {
		return types.AuthActionResponse{Success: true, Data: map[string]any{"items": items}}, nil
	}
	ctx = tenant.WithScope(ctx, resolved.Scope)
	rows, _, err := s.crud.List(ctx, "UserSession", map[string]any{
		"raw_payload->>'auth_user_id'": resolved.UserID,
		"is_active":                    true,
		"__skip_total":                 true,
	}, maxListedSessions, 0)
	if err != nil {
		return types.AuthActionResponse{}, s.logInfraError(ctx, "list.UserSession", err)
	}
	current := requestSessionID(ctx)
	for _, row := range rows {
		sid := sessionSignInID(ctx, row)
		if sid == "" || userSessionEnded(row) {
			continue
		}
		alive, err := s.refreshStore.FamilyActive(ctx, sid)
		if err != nil {
			// Unknown is listed: only a sign-in known to be over is closed.
			logging.InfraEvent(ctx, slog.LevelWarn, "auth.session.family_lookup_failed",
				slog.String("session_id", sid), logging.ErrorAttr(err))
			alive = true
		}
		if !alive {
			s.endTrackedSession(tenant.WithRowScope(ctx, row), sid, "expired")
			continue
		}
		item := sessionMutationResponse(row)
		item["current"] = sid == current
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool {
		return lastSeen(items[i]).After(lastSeen(items[j]))
	})
	return types.AuthActionResponse{Success: true, Data: map[string]any{"items": items}}, nil
}

func lastSeen(item map[string]any) time.Time {
	for _, key := range []string{"last_activity", "updated_at", "started_at"} {
		if t := conv.ToTime(item[key]); !t.IsZero() {
			return t
		}
	}
	return time.Time{}
}
