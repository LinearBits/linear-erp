package session

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) TrackSession(
	ctx context.Context,
	req types.TrackSessionRequest,
) (types.AuthActionResponse, error) {
	ctx = logging.WithOperation(ctx, "auth", "TrackSession")
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return types.AuthActionResponse{}, err
	}
	ctx = tenant.WithScope(ctx, resolved.Scope)
	// An API key is a company integration, not a person at a device: it has
	// no session to list or end.
	if strings.HasPrefix(strings.TrimSpace(resolved.UserID), "apikey:") {
		return types.AuthActionResponse{}, apperr.Forbidden("API keys have no user session; sign in with an account")
	}

	sessionID := strings.TrimSpace(req.SessionID)
	if sessionID == "" {
		sessionID = "sess-" + uuid.NewString()
	}

	// A session is reported by the signed-in account it belongs to: a row
	// written for someone else would list a device and role they never used.
	authUserID := strings.TrimSpace(resolved.UserID)
	if requested := strings.TrimSpace(req.UserID); requested != "" && requested != authUserID {
		return types.AuthActionResponse{}, apperr.Forbidden("forbidden: a session can only be reported by its own account")
	}
	// The caller's own sign-in is one row, whichever tab reports it; Logout
	// and RevokeUserSessions end it by the same id.
	signIn := ""
	if authUserID == strings.TrimSpace(resolved.UserID) {
		signIn = requestSessionID(ctx)
	}
	if signIn != "" {
		sessionID = trackedSessionRowID(signIn)
	}
	// Logout closes the row itself; a report sent on the way out must not
	// reopen it.
	if strings.EqualFold(strings.TrimSpace(req.Action), "logout") {
		return types.AuthActionResponse{Success: true, Data: map[string]any{"session_id": sessionID}}, nil
	}

	employeeID, err := s.resolveTrackSessionEmployeeID(
		ctx,
		resolved.Scope,
		authUserID,
		strings.TrimSpace(req.EmployeeID),
		sessionID,
		resolved.TenantID,
		resolved.CompanyID,
	)
	if err != nil {
		return types.AuthActionResponse{}, err
	}

	now := time.Now().UTC()
	isHeartbeat := isTrackSessionHeartbeatAction(req.Action)
	if s.shouldThrottleTrackSessionWrite(sessionID, req.Action, now) {
		return types.AuthActionResponse{Success: true, Data: map[string]any{"session_id": sessionID}}, nil
	}

	rawPayload := map[string]any{
		"auth_user_id": authUserID,
		"employee_id":  strings.TrimSpace(req.EmployeeID),
		"action":       req.Action,
		"tenant_id":    resolved.TenantID,
		"company_id":   resolved.CompanyID,
		"role_type":    strings.TrimSpace(req.RoleType),
		"role_id":      strings.TrimSpace(req.RoleID),
		"location":     strings.TrimSpace(req.Location),
		"user_agent":   strings.TrimSpace(req.UserAgent),
	}
	if signIn != "" {
		rawPayload["sid"] = signIn
	}
	rawPayloadJSON, _ := json.Marshal(rawPayload)

	updateData := map[string]any{
		"status":        "active",
		"is_active":     true,
		"last_activity": now,
		"raw_payload":   json.RawMessage(rawPayloadJSON),
	}
	if employeeID != "" {
		updateData["user_id"] = employeeID
	} else if resolved.CompanyID != "" {
		// The session moved to a company the user is not an employee of: the
		// previous company's employee no longer fits (user_sessions_employee_scope_fkey).
		updateData["user_id"] = nil
	}
	if resolved.TenantID != "" {
		updateData["tenant_id"] = resolved.TenantID
	}
	if resolved.CompanyID != "" {
		updateData["company_id"] = resolved.CompanyID
	}
	if userAgent := strings.TrimSpace(req.UserAgent); userAgent != "" {
		updateData["user_agent"] = userAgent
	}
	// The address the request came from, as the server saw it: the browser
	// does not know its own, and one it sent could not be trusted.
	clientIP := ""
	if authUserID == strings.TrimSpace(resolved.UserID) {
		clientIP = strings.TrimSpace(audit.IPFromContext(ctx))
	}
	if clientIP != "" {
		updateData["ip_address"] = clientIP
	}

	if _, err := s.crud.Update(ctx, "UserSession", sessionID, updateData); err != nil {
		if !apperr.IsNotFound(err) && !errors.Is(err, pgx.ErrNoRows) {
			if isHeartbeat {
				s.logBestEffortTrackSessionWriteFailure(ctx, "update.UserSession", sessionID, err)
				return types.AuthActionResponse{Success: true, Data: map[string]any{"session_id": sessionID}}, nil
			}
			return types.AuthActionResponse{}, s.logInfraError(ctx, "update.UserSession", err)
		}
		createData := map[string]any{
			"id":            sessionID,
			"status":        "active",
			"is_active":     true,
			"started_at":    now,
			"last_activity": now,
			"raw_payload":   json.RawMessage(rawPayloadJSON),
		}
		// The create is an upsert that sets the columns it is given: without
		// user_id a row that moved to this company would keep the previous
		// company's employee (user_sessions_employee_scope_fkey).
		createData["user_id"] = nil
		if employeeID != "" {
			createData["user_id"] = employeeID
		}
		if clientIP != "" {
			createData["ip_address"] = clientIP
		}
		if resolved.TenantID != "" {
			createData["tenant_id"] = resolved.TenantID
		}
		if resolved.CompanyID != "" {
			createData["company_id"] = resolved.CompanyID
		}
		if userAgent := strings.TrimSpace(req.UserAgent); userAgent != "" {
			createData["user_agent"] = userAgent
		}
		if _, err := s.crud.Create(ctx, "UserSession", createData); err != nil {
			if !pgerr.IsUniqueViolationOf(err, "user_sessions_pkey") {
				if isHeartbeat {
					s.logBestEffortTrackSessionWriteFailure(ctx, "create.UserSession", sessionID, err)
					return types.AuthActionResponse{Success: true, Data: map[string]any{"session_id": sessionID}}, nil
				}
				return types.AuthActionResponse{}, s.logInfraError(ctx, "create.UserSession", err)
			}
			if _, updErr := s.crud.Update(ctx, "UserSession", sessionID, updateData); updErr != nil {
				// Row exists (unique violation) but scoped Update may not see it — still idempotent success.
				if !apperr.IsNotFound(updErr) && !errors.Is(updErr, pgx.ErrNoRows) {
					return types.AuthActionResponse{}, s.logInfraError(ctx, "update.UserSession.fallback", updErr)
				}
			}
		} else {
			s.events.SessionOpened(ctx, resolved.TenantID, resolved.CompanyID, sessionID, authUserID, employeeID, map[string]any{
				"action":    req.Action,
				"role_type": strings.TrimSpace(req.RoleType),
				"role_id":   strings.TrimSpace(req.RoleID),
				"location":  strings.TrimSpace(req.Location),
			})
		}
	}
	s.markTrackSessionWrite(sessionID, now)
	return types.AuthActionResponse{Success: true, Data: map[string]any{"session_id": sessionID}}, nil
}

func (s *Service) shouldThrottleTrackSessionWrite(sessionID, action string, now time.Time) bool {
	if s.trackSessionMinUpdateInterval <= 0 {
		return false
	}
	if !isTrackSessionHeartbeatAction(action) {
		return false
	}
	if v, ok := s.trackSessionLastWrite.Load(sessionID); ok {
		if ts, ok := v.(time.Time); ok && now.Sub(ts) < s.trackSessionMinUpdateInterval {
			return true
		}
	}
	return false
}

func (s *Service) logBestEffortTrackSessionWriteFailure(
	ctx context.Context,
	operation string,
	sessionID string,
	err error,
) {
	logging.InfraEvent(
		ctx,
		slog.LevelWarn,
		"auth.track_session.write_skipped",
		slog.String("operation", operation),
		slog.String("session_id", sessionID),
		logging.ErrorAttr(err),
	)
}

// markTrackSessionWrite records the last write time for the given session.
// Bug 18: Evict entries older than 10× the throttle window to prevent
// the sync.Map from growing unbounded across thousands of daily sessions.
func (s *Service) markTrackSessionWrite(sessionID string, now time.Time) {
	if sessionID == "" || s.trackSessionMinUpdateInterval <= 0 {
		return
	}
	s.trackSessionLastWrite.Store(sessionID, now)
	// Periodic eviction: walk the map and delete stale entries.
	// The TTL is generous (10× window) so this is cheap in steady state.
	evictBefore := now.Add(-10 * s.trackSessionMinUpdateInterval)
	s.trackSessionLastWrite.Range(func(k, v any) bool {
		if ts, ok := v.(time.Time); ok && ts.Before(evictBefore) {
			s.trackSessionLastWrite.Delete(k)
		}
		return true
	})
}

func (s *Service) resolveTrackSessionEmployeeID(
	ctx context.Context,
	scope tenant.Scope,
	authUserID string,
	requestedEmployeeID string,
	sessionID string,
	tenantID string,
	companyID string,
) (string, error) {
	employeeID := ""
	if strings.TrimSpace(scope.CompanyID) != "" && requestedEmployeeID != "" && s.employeeExistsInScope(ctx, requestedEmployeeID) {
		employeeID = requestedEmployeeID
	}
	if authUserID == "" {
		return employeeID, nil
	}
	user, err := s.userRepo.FindByIDForAuth(ctx, authUserID)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.track_session.auth_user_not_found",
			slog.String("auth_user_id", authUserID),
			slog.String("session_id", sessionID),
			logging.ErrorAttr(err),
		)
		return "", nil
	}
	if user == nil {
		return "", nil
	}
	if tenantID != "" && user.TenantID != "" && user.TenantID != tenantID {
		return "", apperr.Unauthorized("forbidden: cannot track session across tenants")
	}
	if strings.TrimSpace(scope.CompanyID) == "" {
		return "", nil
	}
	if employeeID != "" {
		return employeeID, nil
	}
	if user.EmployeeID != "" && s.employeeExistsInScope(ctx, user.EmployeeID) {
		employeeID = user.EmployeeID
	} else {
		if resolved := s.resolveEmployeeIDByAuthUserID(ctx, authUserID); resolved != "" {
			employeeID = resolved
		} else if emailResolved := s.resolveEmployeeIDByEmail(ctx, user.Email); emailResolved != "" {
			employeeID = emailResolved
		}
	}
	if employeeID != "" {
		if err := s.syncUserEmployeeMapping(ctx, user, employeeID); err != nil {
			if errors.Is(err, types.ErrEmployeeLinkConflict) {
				return "", err
			}
			logging.InfraEvent(
				ctx,
				slog.LevelWarn,
				"auth.track_session.employee_sync_skipped",
				slog.String("auth_user_id", authUserID),
				slog.String("employee_id", employeeID),
				slog.String("session_id", sessionID),
				logging.ErrorAttr(err),
			)
		}
		return employeeID, nil
	}
	return "", nil
}

func (s *Service) resolveEmployeeIDByAuthUserID(ctx context.Context, authUserID string) string {
	return s.findEmployeeIDWithTenantFallback(ctx, map[string]any{"user_id": authUserID})
}

// resolveEmployeeIDByEmail matches the email as HR stores it: trimmed and
// lower-case.
func (s *Service) resolveEmployeeIDByEmail(ctx context.Context, email string) string {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return ""
	}
	return s.findEmployeeIDWithTenantFallback(ctx, map[string]any{"email": email})
}

func (s *Service) findEmployeeIDWithTenantFallback(ctx context.Context, filters map[string]any) string {
	if len(filters) == 0 {
		return ""
	}
	res1 := pagination.Resolve(1, 1)
	scope := tenant.FromContext(ctx)
	if scope.CompanyID != "" {
		filters["company_id"] = scope.CompanyID
	}
	if scope.TenantID != "" {
		filters["tenant_id"] = scope.TenantID
	}
	items, _, err := s.hr.ListEmployees(ctx, filters, res1.Size, res1.Offset)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.track_session.employee_lookup_failed",
			slog.String(logging.FieldFailureLocation, "auth.session.findEmployeeIDWithTenantFallback"),
			logging.ErrorAttr(err),
		)
		return ""
	}
	if len(items) == 0 {
		return ""
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.track_session.scope_resolve_failed",
			slog.String(logging.FieldFailureLocation, "auth.session.findEmployeeIDWithTenantFallback"),
			logging.ErrorAttr(err),
		)
		return ""
	}
	if resolved.TenantID == "" {
		return ""
	}
	return employeeIDMatchingTenant(items[0], resolved.TenantID)
}

// employeeExistsInScope reports whether the employee belongs to the caller's
// company. The lookup is always company-scoped: TrackSession writes the id
// onto user_sessions, which has no company check of its own, so an employee
// of another company in the tenant must not count as in scope.
func (s *Service) employeeExistsInScope(ctx context.Context, employeeID string) bool {
	if strings.TrimSpace(employeeID) == "" {
		return false
	}
	scope := tenant.FromContext(ctx)
	_, err := s.hr.GetEmployee(ctx, scope.TenantID, scope.CompanyID, strings.TrimSpace(employeeID))
	return err == nil
}

func (s *Service) syncUserEmployeeMapping(ctx context.Context, user *types.User, employeeID string) error {
	if user == nil || strings.TrimSpace(employeeID) == "" {
		return nil
	}
	employeeID = strings.TrimSpace(employeeID)
	// Checked before anything is written: an employee record linked to
	// another login must not end up on this account as well.
	if err := authrepo.EnsureEmployeeLinkAvailable(ctx, s.hr, employeeID, user.ID); err != nil {
		return err
	}
	if strings.TrimSpace(user.EmployeeID) != employeeID {
		next := *user
		next.EmployeeID = employeeID
		if err := s.userRepo.Update(ctx, &next); err != nil {
			return apperr.Internal("sync user employee link", err)
		}
		user.EmployeeID = employeeID
	}
	patch := map[string]any{
		"user_id": user.ID,
	}
	if _, err := s.crud.Update(ctx, "Employee", employeeID, patch); err != nil {
		if apperr.IsNotFound(err) || apperr.IsForbidden(err) || errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return apperr.Internal("sync employee user link", err)
	}
	if err := crud.PublishUpdated(rulehooks.Settled(ctx), "Employee", employeeID, nil, patch); err != nil {
		return apperr.Internal("announce employee user link", err)
	}
	return nil
}
