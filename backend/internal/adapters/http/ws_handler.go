package http

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/websocket"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/dbgen"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func logWSRemoteWarn(ctx context.Context, event, remoteAddr string) {
	logging.InfraEvent(ctx, slog.LevelWarn, event, slog.String("remote_addr", remoteAddr))
}

// wsOriginChecker admits an upgrade from the page's own origin or one that
// passes the server's origin rule (platformhttp.NewOriginMatcher).
func wsOriginChecker(corsOrigins []string) func(*http.Request) bool {
	matchOrigin := platformhttp.NewOriginMatcher(corsOrigins)
	return func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			ctx := logging.RootContext("http", "websocket")
			logWSRemoteWarn(ctx, "ws.origin.empty", r.RemoteAddr)
			return false
		}
		if platformhttp.SameHostOrigin(origin, r) {
			return true
		}
		return matchOrigin(origin)
	}
}

const (
	writeWait                    = 10 * time.Second
	pongWait                     = 60 * time.Second
	pingPeriod                   = (pongWait * 9) / 10
	wsAccountStatusCheckInterval = 30 * time.Second
	maxMessageSize               = 4096

	// WsAppSubprotocol is negotiated with the browser; the JWT is sent as a second
	// Sec-WebSocket-Protocol value so it is not exposed in URLs or Referer.
	WsAppSubprotocol = "linearbits.realtime.v1"
)

// resolveWSTenantID picks the tenant the socket joins. The token's tenant is
// authoritative: /ws authenticates in this handler, after TenantScopeMiddleware
// ran without claims, so the host tenant on the request scope has not been
// checked against the token. A host that names another tenant is refused, as on
// every other route. A tenant-less token (platform operator, or a setup_admin
// bootstrapping its workspace) names the tenant by host, X-Tenant-ID or the
// tenant_id query (a browser WebSocket cannot send headers) and joins it only
// after the lookupInjectedTenant access check.
func resolveWSTenantID(
	ctx context.Context,
	claims *platformauth.Claims,
	r *http.Request,
	scope WSScopeResolver,
) (string, error) {
	hostTenantID := tenant.SanitizeID(strings.TrimSpace(tenant.FromContext(ctx).TenantID))
	if claims == nil {
		return hostTenantID, nil
	}
	if claimsTenantID := tenant.SanitizeID(strings.TrimSpace(claims.TenantID)); claimsTenantID != "" {
		if hostTenantID == "" || hostTenantID == claimsTenantID {
			return claimsTenantID, nil
		}
		if tenant.IsPlatformAdminRole(claims.Role) {
			return hostTenantID, nil
		}
		logging.InfraEvent(
			ctx, slog.LevelWarn, "ws.auth.tenant_mismatch",
			slog.String("host_tenant_id", hostTenantID),
			slog.String("claims_tenant_id", claimsTenantID),
			slog.String("user_id", claims.UserID),
		)
		return "", apperr.Forbidden("tenant context mismatch")
	}
	if !canInjectWSTenantScope(claims.Role) {
		return "", nil
	}

	candidate := hostTenantID
	if candidate == "" {
		candidate = tenant.SanitizeID(strings.TrimSpace(r.Header.Get("X-Tenant-ID")))
	}
	if candidate == "" {
		candidate = tenant.SanitizeID(strings.TrimSpace(r.URL.Query().Get("tenant_id")))
	}
	return lookupInjectedTenant(ctx, scope, candidate, claims.UserID, claims.Role), nil
}

// resolveWSCompanyID picks the socket's company. A token bound to a company
// keeps the socket to it, as HTTP requests are kept; otherwise the request
// context, then the company_id query (a browser WebSocket cannot send
// X-Company-ID), names it.
func resolveWSCompanyID(scope tenant.Scope, claims *platformauth.Claims, r *http.Request) string {
	if claims != nil {
		if id := tenant.SanitizeID(strings.TrimSpace(claims.CompanyID)); id != "" {
			return id
		}
	}
	if id := tenant.SanitizeID(strings.TrimSpace(scope.CompanyID)); id != "" {
		return id
	}
	return tenant.SanitizeID(strings.TrimSpace(r.URL.Query().Get("company_id")))
}

// extractWSToken prefers JWT embedded in Sec-WebSocket-Protocol (with [WsAppSubprotocol, jwt]),
// then Authorization: Bearer.
func extractWSToken(r *http.Request, _ *slog.Logger) string {
	if h := r.Header.Get("Sec-WebSocket-Protocol"); h != "" {
		if tok := extractTokenFromWSProtocols(h); tok != "" {
			return tok
		}
	}
	header := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if len(header) > len(prefix) && strings.EqualFold(header[:len(prefix)], prefix) {
		return header[len(prefix):]
	}
	return ""
}

// wsAccountActive refuses a handshake of an account that is deactivated,
// deleted, or whose workspace is suspended or deleted. API keys are checked by
// their own lookup.
func wsAccountActive(ctx context.Context, claims *platformauth.Claims) error {
	checker := platformauth.GetUserStatusChecker()
	if checker == nil || claims == nil || claims.UserID == "" || strings.HasPrefix(claims.UserID, "apikey:") {
		return nil
	}
	active, err := checker.IsUserActive(ctx, claims.UserID, claims.TenantID)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "ws.auth.user_status_check_failed",
			logging.ErrorAttr(err), slog.String("user_id", claims.UserID))
		return apperr.ServiceUnavailable("authentication service temporarily unavailable")
	}
	if !active {
		logging.LogSecurityEvent(ctx, slog.LevelWarn, "ws.auth.inactive_account", "inactive_or_deleted",
			slog.String("user_id", claims.UserID))
		return apperr.UnauthorizedWithCode(apperr.ErrCodeTokenExpired, "account is not active")
	}
	return nil
}

// HandleWebSocket upgrades the connection to WebSocket after verifying JWT
// authentication. corsOrigins is used to validate the Origin header (pass
// cfg.CORSOrigins from app config). If jwtMgr is non-nil the handler
// performs its own authentication (for routes not behind the auth middleware).
// When jwtMgr is nil it falls back to claims already present in the request context.
func HandleWebSocket(
	hub *WSHub,
	jwtMgr *platformauth.JWTManager,
	queries *dbgen.Queries,
	corsOrigins []string,
) http.HandlerFunc {
	return HandleWebSocketWithSession(hub, jwtMgr, queries, corsOrigins, nil, nil)
}

// HandleWebSocketWithSession upgrades the connection to WebSocket using either
// upstream context claims, a subprotocol/Bearer JWT/ticket, or the host Pad
// session resolver when running embedded inside Linear Pad.
func HandleWebSocketWithSession(
	hub *WSHub,
	jwtMgr *platformauth.JWTManager,
	queries *dbgen.Queries,
	corsOrigins []string,
	sessionResolver platformhttp.SessionClaimsResolver,
	security platformhttp.TenantSecuritySource,
) http.HandlerFunc {
	upgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin:     wsOriginChecker(corsOrigins),
	}
	scopeResolver := newQueryWSScope(queries)
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := logging.WithOperation(r.Context(), "ws", "upgrade")
		logger := logging.L(ctx)
		// Try claims already injected by upstream auth middleware.
		claims := platformhttp.UserFromContext(ctx)

		// If no claims in context, authenticate from Sec-WebSocket-Protocol JWT / Bearer
		// header, or fall back to the host Pad session cookie when embedded.
		offeredProtocol := r.Header.Get("Sec-WebSocket-Protocol")
		if claims == nil {
			raw := extractWSToken(r, logger)
			if raw != "" && jwtMgr != nil {
				if jwt, ok := platformhttp.ConsumeWSTicket(raw); ok {
					raw = jwt
				}
				platformhttp.RedactWSProtocol(r)
				var err error
				claims, err = jwtMgr.ValidateToken(ctx, raw)
				if err != nil {
					logging.InfraEvent(
						ctx, slog.LevelWarn, "ws.auth.invalid_token",
						slog.String("remote_addr", r.RemoteAddr),
						logging.ErrorAttr(err),
					)
					platformhttp.RespondError(w, r, apperr.Unauthorized("invalid or expired token"))
					return
				}
			} else if sessionResolver != nil {
				platformhttp.RedactWSProtocol(r)
				var err error
				claims, err = sessionResolver(r)
				if err != nil {
					platformhttp.RespondError(w, r, err)
					return
				}
				if claims == nil {
					logWSRemoteWarn(ctx, "ws.auth.missing_token", r.RemoteAddr)
					platformhttp.RespondError(w, r, apperr.Unauthorized("missing authorization token"))
					return
				}
			} else if jwtMgr != nil {
				platformhttp.RedactWSProtocol(r)
				logWSRemoteWarn(ctx, "ws.auth.missing_token", r.RemoteAddr)
				platformhttp.RespondError(w, r, apperr.Unauthorized("missing authorization token"))
				return
			} else {
				platformhttp.RedactWSProtocol(r)
			}
		} else {
			platformhttp.RedactWSProtocol(r)
		}

		if claims == nil {
			logWSRemoteWarn(ctx, "ws.auth.missing_claims", r.RemoteAddr)
			platformhttp.RespondError(w, r, apperr.Unauthorized("missing authorization token"))
			return
		}

		// The socket route sits outside the middleware that refuses a
		// deactivated account or a suspended workspace on every request: the
		// same check runs here, or an unexpired token would still open a socket.
		if statusErr := wsAccountActive(ctx, claims); statusErr != nil {
			platformhttp.RespondError(w, r, statusErr)
			return
		}

		scope := tenant.FromContext(ctx)
		tenantID, tenantErr := resolveWSTenantID(ctx, claims, r, scopeResolver)
		if tenantErr != nil {
			platformhttp.RespondError(w, r, tenantErr)
			return
		}
		if tenantID == "" {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "ws.auth.missing_tenant_scope",
				slog.String("user_id", claims.UserID),
			)
			platformhttp.RespondError(w, r, tenant.MissingTenantScopeError("websocket"))
			return
		}
		// So does the middleware that asks the workspace's own rules.
		endsAt, securityErr := platformhttp.AdmitSocket(ctx, security, r, claims, tenantID)
		if securityErr != nil {
			platformhttp.RespondError(w, r, securityErr)
			return
		}
		if !endsAt.IsZero() && (claims.ExpiresAt == nil || endsAt.Before(claims.ExpiresAt.Time)) {
			claims.ExpiresAt = jwt.NewNumericDate(endsAt)
		}
		companyID := resolveWSCompanyID(scope, claims, r)
		// A ticket handshake reaches here with no tenant in the request scope;
		// the access query reads companies and user_roles under RLS, which
		// show no row without one, and every company would be refused.
		accessCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: claims.UserID, Role: claims.Role})
		if accessErr := ensureWSCompanyAccess(accessCtx, scopeResolver, claims.UserID, tenantID, companyID); accessErr != nil {
			platformhttp.RespondError(w, r, accessErr)
			return
		}
		respHdr := http.Header{}
		if sp := negotiateWSSubprotocol(offeredProtocol); sp != "" {
			respHdr.Set("Sec-WebSocket-Protocol", sp)
		}
		conn, err := upgrader.Upgrade(platformhttp.UpgradeWriter(w), r, respHdr)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelError, "ws.upgrade.failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
				slog.Bool(logging.FieldRetryable, true),
			)
			return
		}
		ctx = tenant.WithScope(ctx, tenant.Scope{
			TenantID:     tenantID,
			CompanyID:    companyID,
			UserID:       claims.UserID,
			Role:         claims.Role,
			BaseRoleType: claims.BaseRoleType,
			RoleID:       claims.RoleID,
			Held:         tenant.Held(claims.WarehouseIDs, claims.OtherRoles),
		}.Behind(claims.Person))
		ctx = logging.WithTenantID(ctx, tenantID)
		ctx = logging.WithCompanyID(ctx, companyID)
		ctx = logging.WithUserID(ctx, claims.UserID)
		logging.InfraEvent(
			ctx, slog.LevelDebug, "ws.upgrade.succeeded",
			slog.String("tenant_id", tenantID),
			slog.String("company_id", companyID),
			slog.String("user_id", claims.UserID),
		)

		client := &WSClient{
			hub:       hub,
			ctx:       ctx,
			tenantID:  tenantID,
			companyID: companyID,
			userID:    claims.UserID,
			send:      make(chan []byte, 256),
			done:      make(chan struct{}),
		}

		select {
		case hub.register <- client:
		case <-ctx.Done():
			_ = conn.Close()
			return
		case <-hub.stoppedCh():
			_ = conn.Close()
			return
		}

		// Send the current presence snapshot to the new client so they immediately
		// see who else is online, equivalent to Supabase's initial 'sync' event.
		safe.GoFunc("erp.ws.presence_sync", func() { hub.SendPresenceSyncToClient(client) })

		safe.GoFunc("erp.ws.write_pump", func() { client.writePump(conn) })
		safe.GoFunc("erp.ws.read_pump", func() { client.readPump(conn) })
		safe.GoFunc("erp.ws.token_expiry", func() { closeWhenTokenExpires(client, conn, claims) })
		safe.GoFunc("erp.ws.account_status", func() { monitorWSAccountStatus(client, conn, claims, wsAccountStatusCheckInterval) })
	}
}

// monitorWSAccountStatus periodically re-checks whether the user and workspace
// behind a live WebSocket remain active, closing the connection when an account
// is deactivated/deleted or a workspace is suspended/deleted.
func monitorWSAccountStatus(client *WSClient, conn interface{ Close() error }, claims *platformauth.Claims, interval time.Duration) {
	if claims == nil || claims.UserID == "" || strings.HasPrefix(claims.UserID, "apikey:") || interval <= 0 {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			checkCtx, cancel := context.WithTimeout(logging.WithTenantID(context.Background(), client.tenantID), 5*time.Second)
			err := wsAccountActive(checkCtx, claims)
			cancel()
			if err != nil {
				_ = conn.Close()
				return
			}
		case <-client.done:
			return
		}
	}
}

// closeWhenTokenExpires ends the socket when the token that opened it
// expires. A socket used to outlive its token (and a revoked session) for as
// long as pongs arrived, still receiving the tenant's live events; the client
// reconnects with a fresh token.
func closeWhenTokenExpires(client *WSClient, conn interface{ Close() error }, claims *platformauth.Claims) {
	if claims == nil || claims.ExpiresAt == nil {
		return
	}
	wait := time.Until(claims.ExpiresAt.Time)
	if wait <= 0 {
		_ = conn.Close()
		return
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-timer.C:
		_ = conn.Close()
	case <-client.done:
	}
}
